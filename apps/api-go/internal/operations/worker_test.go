package operations_test

import (
	"context"
	"encoding/json/v2"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/divquan/doraf/apps/api-go/internal/operations"
	"github.com/divquan/doraf/apps/api-go/internal/platform/config"
	"github.com/divquan/doraf/apps/api-go/internal/platform/db"
	"github.com/divquan/doraf/apps/api-go/internal/platform/dbtest"
	"github.com/divquan/doraf/apps/api-go/internal/platform/loops"
)

const quietEvent = "AGENT_RETAIL_PRICE_SET"

func enqueue(t *testing.T, pool *pgxpool.Pool, event operations.OutboxEvent) {
	t.Helper()
	event.AggregateType, event.Version = "TEST", 1
	_, err := db.InTx(t.Context(), pool, func(tx pgx.Tx) (none struct{}, err error) {
		return none, operations.Enqueue(t.Context(), tx, event)
	})
	if err != nil {
		t.Fatal(err)
	}
}

// newWorker ignores every event except those in handlers.
func newWorker(t *testing.T, pool *pgxpool.Pool, handlers map[string]operations.Handler) *operations.Worker {
	t.Helper()
	all := map[string]operations.Handler{}
	for _, name := range operations.EventTypes {
		all[name] = operations.Ignore
	}
	for name, handler := range handlers {
		all[name] = handler
	}
	worker, err := operations.NewWorker(pool, slog.New(slog.DiscardHandler), all)
	if err != nil {
		t.Fatal(err)
	}
	return worker
}

func value[T any](t *testing.T, pool *pgxpool.Pool, query string, arguments ...any) (result T) {
	t.Helper()
	if err := pool.QueryRow(t.Context(), query, arguments...).Scan(&result); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return result
}

func execute(t *testing.T, pool *pgxpool.Pool, statement string, arguments ...any) {
	t.Helper()
	if _, err := pool.Exec(t.Context(), statement, arguments...); err != nil {
		t.Fatalf("%s: %v", statement, err)
	}
}

func TestACommitWakesTheWorkerAtOnce(t *testing.T) {
	pool := dbtest.Migrated(t)
	handled := make(chan string, 100)
	worker := newWorker(t, pool, map[string]operations.Handler{
		quietEvent: func(_ context.Context, event operations.Event) error {
			handled <- event.AggregateID
			return nil
		},
	})
	ctx, stop := context.WithCancel(t.Context())
	stopped := make(chan struct{})
	go func() { worker.Run(ctx); close(stopped) }()
	time.Sleep(100 * time.Millisecond) // It sleeps now, for 30 seconds.

	// Many arrive while others are being handled, which is when a signal could
	// get lost.
	var senders sync.WaitGroup
	for sender := range 4 {
		senders.Go(func() {
			for range 10 {
				enqueue(t, pool, operations.OutboxEvent{Type: quietEvent, AggregateID: time.Now().String() + string(rune('a'+sender))})
				time.Sleep(3 * time.Millisecond)
			}
		})
	}
	senders.Wait()
	for count := range 40 {
		select {
		case <-handled:
		case <-time.After(3 * time.Second):
			t.Fatalf("only %d of 40 were handled", count)
		}
	}
	stop()
	<-stopped
	if left := value[int](t, pool, "SELECT count(*) FROM outbox_event WHERE state <> 'DISPATCHED'"); left != 0 {
		t.Errorf("%d are not marked as done", left)
	}
}

func TestAWorkerFinishesWhatItStarted(t *testing.T) {
	pool := dbtest.Migrated(t)
	started, finish := make(chan struct{}), make(chan struct{})
	worker := newWorker(t, pool, map[string]operations.Handler{
		quietEvent: func(ctx context.Context, _ operations.Event) error {
			close(started)
			<-finish
			return ctx.Err()
		},
	})
	enqueue(t, pool, operations.OutboxEvent{Type: quietEvent, AggregateID: "1"})
	ctx, stop := context.WithCancel(t.Context())
	stopped := make(chan struct{})
	go func() { worker.Run(ctx); close(stopped) }()
	<-started
	stop()
	time.Sleep(20 * time.Millisecond)
	close(finish)
	<-stopped
	if state := value[string](t, pool, "SELECT state FROM outbox_event"); state != "DISPATCHED" {
		t.Errorf("the event is %s", state)
	}
}

func TestAnotherWorkerTakesOverAfterACrash(t *testing.T) {
	pool := dbtest.Migrated(t)
	var runs atomic.Int32
	worker := newWorker(t, pool, map[string]operations.Handler{
		quietEvent: func(context.Context, operations.Event) error { runs.Add(1); return nil },
	})
	enqueue(t, pool, operations.OutboxEvent{Type: quietEvent, AggregateID: "1"})
	execute(t, pool, `UPDATE outbox_event SET state = 'CLAIMED', claimed_at = now(),
		claim_token = gen_random_uuid(), lease_until = now() + interval '1 minute', attempt_count = 1`)
	if err := worker.RunDue(t.Context()); err != nil || runs.Load() != 0 {
		t.Errorf("took an event that another worker holds: %v", err)
	}
	execute(t, pool, "UPDATE outbox_event SET lease_until = now()")
	if err := worker.RunDue(t.Context()); err != nil || runs.Load() != 1 {
		t.Errorf("ran %d times, %v", runs.Load(), err)
	}
}

func TestFailuresAreRepeatedAndThenReported(t *testing.T) {
	pool := dbtest.Migrated(t)
	var runs int
	var alerts []string
	worker := newWorker(t, pool, map[string]operations.Handler{
		quietEvent: func(context.Context, operations.Event) error {
			if runs++; runs%2 == 0 {
				panic("no")
			}
			return errors.New("no")
		},
		operations.WorkFailed: func(_ context.Context, event operations.Event) error {
			alerts = append(alerts, string(event.Payload))
			return errors.New("no email either")
		},
	})
	enqueue(t, pool, operations.OutboxEvent{Type: quietEvent, AggregateID: "1"})
	var waits []float64
	for range 25 {
		if err := worker.RunDue(t.Context()); err != nil {
			t.Fatal(err)
		}
		if runs < 10 {
			waits = append(waits, value[float64](t, pool,
				"SELECT round(extract(epoch FROM available_at - now()))::float8 FROM outbox_event"))
		}
		execute(t, pool, "UPDATE outbox_event SET available_at = now() WHERE state = 'PENDING'")
	}
	if runs != 10 || len(waits) != 9 || waits[0] != 5 || waits[8] != 1280 {
		t.Errorf("ran %d times after %v seconds", runs, waits)
	}
	if len(alerts) != 10 || !strings.Contains(alerts[0], quietEvent) {
		t.Errorf("alerts: %v", alerts)
	}
	if count := value[int](t, pool, "SELECT count(*) FROM outbox_event WHERE state = 'FAILED'"); count != 2 {
		t.Errorf("%d events failed", count)
	}
}

func TestLaterIsNotAFailure(t *testing.T) {
	pool := dbtest.Migrated(t)
	worker := newWorker(t, pool, map[string]operations.Handler{
		quietEvent: func(_ context.Context, event operations.Event) error {
			return operations.Later(time.Minute)
		},
	})
	enqueue(t, pool, operations.OutboxEvent{Type: quietEvent, AggregateID: "1"})
	if err := worker.RunDue(t.Context()); err != nil {
		t.Fatal(err)
	}
	wait := value[float64](t, pool, `SELECT extract(epoch FROM available_at - now())::float8
		FROM outbox_event WHERE state = 'PENDING'`)
	if wait < 55 || wait > 60 {
		t.Errorf("comes back in %v seconds", wait)
	}
}

func TestEveryEventNeedsAHandler(t *testing.T) {
	handlers := map[string]operations.Handler{}
	for _, name := range operations.EventTypes[1:] {
		handlers[name] = operations.Ignore
	}
	if _, err := operations.NewWorker(nil, nil, handlers); err == nil {
		t.Error("accepted a missing handler")
	}
	pool := dbtest.Migrated(t)
	_, err := db.InTx(t.Context(), pool, func(tx pgx.Tx) (none struct{}, err error) {
		return none, operations.Enqueue(t.Context(), tx, operations.OutboxEvent{Type: "SURPRISE"})
	})
	if err == nil {
		t.Error("accepted an unknown event")
	}
}

func TestAlertsDoNotFloodTheOwner(t *testing.T) {
	var emails []string
	status := 200
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		emails = append(emails, string(body))
		w.WriteHeader(status)
	}))
	defer server.Close()
	var logs strings.Builder
	alerts := operations.NewAlerts(slog.New(slog.NewTextHandler(&logs, nil)),
		loops.New(&config.Loops{APIKey: "key", URL: server.URL}),
		&config.Alerts{Email: "owner@example.com", TransactionalID: "template"})
	payload, _ := json.Marshal(operations.AlertDetails{Reference: "DRF-1"})
	send := func(kind string) error {
		return alerts.Handle(t.Context(), operations.Event{ID: kind, Type: kind, Payload: payload, Attempt: 1})
	}
	status = 500
	if send(operations.PaidWithoutStock) == nil {
		t.Error("an email that failed counts as sent")
	}
	status = 200
	for range 5 {
		if err := send(operations.PaidWithoutStock); err != nil {
			t.Error(err)
		}
	}
	if err := send(operations.PaymentMismatch); err != nil {
		t.Error(err)
	}
	if len(emails) != 3 || !strings.Contains(emails[1], "DRF-1") || !strings.Contains(emails[1], "owner@example.com") {
		t.Errorf("sent %v", emails)
	}
	if count := strings.Count(logs.String(), "msg=alert"); count != 7 {
		t.Errorf("logged %d of 7 alerts", count)
	}
	for _, kind := range operations.EventTypes {
		if strings.HasSuffix(kind, "_FAILED") && operations.Problems[kind] == "" {
			t.Errorf("%s says nothing", kind)
		}
	}
}
