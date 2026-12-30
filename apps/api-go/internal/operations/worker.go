package operations

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/divquan/doraf/apps/api-go/internal/operations/operationsdb"
	"github.com/divquan/doraf/apps/api-go/internal/platform/db"
)

const (
	// Another worker takes over an event after the lease, so work must end
	// well before it.
	lease     = time.Minute
	timeLimit = 40 * time.Second

	maxAttempts = 10
	atOnce      = 4
	maxSleep    = 30 * time.Second
)

// Event is work that a transaction asked for.
type Event struct {
	ID            string
	Type          string
	AggregateType string
	AggregateID   string
	Payload       []byte
	Attempt       int // from 1

	claim string
}

// Handler does the work. It can run again for the same event after an error or
// a crash, so it must recognize what it already did.
type Handler func(context.Context, Event) error

// Later is returned by a handler that wants the event back after a while. It
// is not a failure.
type Later time.Duration

func (l Later) Error() string { return "again in " + time.Duration(l).String() }

// Worker does the work in the outbox.
type Worker struct {
	pool     *pgxpool.Pool
	queries  *operationsdb.Queries
	logger   *slog.Logger
	handlers map[string]Handler
	wake     chan struct{}
}

func NewWorker(pool *pgxpool.Pool, logger *slog.Logger, handlers map[string]Handler) (*Worker, error) {
	for _, name := range EventTypes {
		if handlers[name] == nil {
			return nil, fmt.Errorf("no handler for %s", name)
		}
	}
	return &Worker{pool, operationsdb.New(pool), logger, handlers, make(chan struct{}, 1)}, nil
}

// workers are the ones running in this process. There is one, outside tests.
var workers struct {
	sync.Mutex
	running map[*Worker]bool
}

// wakeWorkers never blocks. A signal that arrives while the worker is busy
// waits in the channel, so no event is forgotten.
func wakeWorkers() {
	workers.Lock()
	defer workers.Unlock()
	for worker := range workers.running {
		select {
		case worker.wake <- struct{}{}:
		default:
		}
	}
}

func (w *Worker) register() (unregister func()) {
	workers.Lock()
	defer workers.Unlock()
	if workers.running == nil {
		workers.running = map[*Worker]bool{}
	}
	workers.running[w] = true
	return func() {
		workers.Lock()
		defer workers.Unlock()
		delete(workers.running, w)
	}
}

// Run works until ctx ends, and then finishes what it started. It sleeps until
// a commit in this process adds an event or the next one is due.
func (w *Worker) Run(ctx context.Context) {
	defer w.register()()
	var working sync.WaitGroup
	defer working.Wait()
	places := make(chan struct{}, atOnce)
	for {
		select {
		case places <- struct{}{}:
		case <-ctx.Done():
			return
		}
		event, sleep, err := w.claim(ctx)
		if event != nil {
			working.Go(func() {
				defer func() { <-places }()
				w.handle(ctx, *event)
			})
			continue
		}
		<-places
		if err != nil && ctx.Err() == nil {
			w.logger.Error("outbox", "error", err.Error())
		}
		select {
		case <-w.wake:
		case <-time.After(sleep):
		case <-ctx.Done():
			return
		}
	}
}

// RunDue does the work that is due now, one event at a time.
func (w *Worker) RunDue(ctx context.Context) error {
	for ctx.Err() == nil {
		event, _, err := w.claim(ctx)
		if event == nil {
			return err
		}
		w.handle(ctx, *event)
	}
	return ctx.Err()
}

// claim returns an event, or how long to sleep when none is due.
func (w *Worker) claim(ctx context.Context) (*Event, time.Duration, error) {
	const afterError = 5 * time.Second
	row, err := w.queries.ClaimOutboxEvent(ctx, lease.Seconds())
	if err == nil {
		return &Event{
			row.ID, row.EventType, row.AggregateType, row.AggregateID, row.Payload,
			int(row.AttemptCount), row.ClaimToken,
		}, 0, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, afterError, err
	}
	seconds, err := w.queries.SecondsUntilNextEvent(ctx)
	if err != nil {
		return nil, afterError, err
	}
	next := time.Duration(max(seconds, 0) * float64(time.Second))
	return nil, min(next, maxSleep), nil
}

// handle finishes even when ctx ends, because half-done work costs more.
func (w *Worker) handle(ctx context.Context, event Event) {
	ctx = context.WithoutCancel(ctx)
	logger := w.logger.With("event", event.Type, "eventId", event.ID, "attempt", event.Attempt)
	failure := w.call(ctx, event)
	later, isLater := errors.AsType[Later](failure)
	claimed, err := db.InTx(ctx, w.pool, func(tx pgx.Tx) (int64, error) {
		queries := w.queries.WithTx(tx)
		switch {
		case failure == nil:
			return queries.FinishOutboxEvent(ctx, operationsdb.FinishOutboxEventParams{
				ID: event.ID, ClaimToken: event.claim,
			})
		case isLater, event.Attempt < maxAttempts:
			delay := time.Duration(later)
			if !isLater {
				delay = 5 * time.Second << (event.Attempt - 1) // 42 minutes in all
			}
			db.AfterCommit(tx, wakeWorkers)
			return queries.RepeatOutboxEvent(ctx, operationsdb.RepeatOutboxEventParams{
				ID: event.ID, ClaimToken: event.claim, LastError: short(failure), DelaySeconds: delay.Seconds(),
			})
		}
		failed, err := queries.FailOutboxEvent(ctx, operationsdb.FailOutboxEventParams{
			ID: event.ID, ClaimToken: event.claim, LastError: short(failure),
		})
		if err != nil || failed == 0 || event.Type == WorkFailed {
			return failed, err
		}
		return failed, Enqueue(ctx, tx, OutboxEvent{
			Type: WorkFailed, AggregateType: "OUTBOX_EVENT", AggregateID: event.ID, Version: 1,
			Payload: AlertDetails{Reference: event.Type},
		})
	})
	switch {
	case err != nil:
		logger.Error("work was done but not recorded, so it will run again", "error", err.Error())
	case claimed == 0:
		logger.Warn("work took longer than its lease")
	case failure == nil:
		logger.Info("work done")
	case isLater:
		logger.Info("work postponed", "delay", time.Duration(later).String())
	case event.Attempt < maxAttempts:
		logger.Warn("work failed", "error", failure.Error())
	default:
		logger.Error("work failed for the last time", "error", failure.Error())
	}
}

func (w *Worker) call(ctx context.Context, event Event) (err error) {
	ctx, cancel := context.WithTimeout(ctx, timeLimit)
	defer cancel()
	defer recovered(&err)
	handler := w.handlers[event.Type]
	if handler == nil {
		return errors.New("no handler")
	}
	return handler(ctx, event)
}

func recovered(err *error) {
	if cause := recover(); cause != nil {
		*err = fmt.Errorf("panic: %v\n%s", cause, debug.Stack())
	}
}

func short(err error) *string {
	characters := []rune(err.Error())
	text := string(characters[:min(len(characters), 1000)])
	return &text
}

// Job finds its own work at set times. It catches what a crash or a provider
// that never answered left behind.
type Job struct {
	Name  string
	Every time.Duration
	Run   func(context.Context) error
}

// RunJobs runs each job now, and then at its times until ctx ends.
func RunJobs(ctx context.Context, logger *slog.Logger, jobs []Job) {
	var running sync.WaitGroup
	defer running.Wait()
	for _, job := range jobs {
		running.Go(func() {
			ticker := time.NewTicker(job.Every)
			defer ticker.Stop()
			for {
				if err := job.run(ctx); err != nil && ctx.Err() == nil {
					logger.Error("job failed", "job", job.Name, "error", err.Error())
				}
				select {
				case <-ticker.C:
				case <-ctx.Done():
					return
				}
			}
		})
	}
}

func (j Job) run(ctx context.Context) (err error) {
	defer recovered(&err)
	return j.Run(ctx)
}
