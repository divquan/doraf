package db

import (
	"context"
	"errors"
	"math/rand/v2"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const attempts = 8

// ErrBusy asks InTx to try again, because another transaction holds something
// that it may be about to give back.
var ErrBusy = errors.New("another transaction is using what this one needs")

// InTx runs work in one read-committed transaction, so work must lock the rows
// it depends on. It may run more than once: PostgreSQL ends one side of a
// deadlock, and trying again is the answer. Never call a provider inside it.
//
// Every transaction locks rows in this order, and skips what it does not need:
//  1. idempotency record
//  2. product
//  3. payment attempt, refund, or withdrawal
//  4. order
//  5. reservation
//  6. inventory batch
//  7. vouchers, which checkout never waits for
//  8. wallet
func InTx[T any](ctx context.Context, pool *pgxpool.Pool, work func(pgx.Tx) (T, error)) (T, error) {
	for attempt := 1; ; attempt++ {
		var result T
		var committed *transaction
		err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) (err error) {
			committed = &transaction{Tx: tx}
			result, err = work(committed)
			return err
		})
		if err == nil {
			for _, call := range committed.after {
				call()
			}
			return result, nil
		}
		if attempt == attempts || !retryable(err) {
			return result, err
		}
		select {
		case <-ctx.Done():
			return result, ctx.Err()
		case <-time.After(rand.N(time.Duration(attempt) * 20 * time.Millisecond)):
		}
	}
}

func retryable(err error) bool {
	failure, ok := errors.AsType[*pgconn.PgError](err)
	return ok && (failure.Code == "40001" || failure.Code == "40P01") || errors.Is(err, ErrBusy)
}

type transaction struct {
	pgx.Tx
	after []func()
}

// AfterCommit calls the function once a transaction from InTx, or the one a
// Batch belongs to, has committed. A crash in between loses the call, so it may
// only hurry something along.
func AfterCommit(q Querier, call func()) {
	if batch, ok := q.(*Batch); ok {
		q = batch.tx
	}
	current := q.(*transaction)
	current.after = append(current.after, call)
}

// Violates reports whether err comes from this constraint or unique index.
func Violates(err error, constraint string) bool {
	failure, ok := errors.AsType[*pgconn.PgError](err)
	return ok && failure.ConstraintName == constraint
}

// Querier is a transaction, the pool, or a Batch.
type Querier interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
	CopyFrom(context.Context, pgx.Identifier, []string, pgx.CopyFromSource) (int64, error)
}

// Batch collects statements of one transaction, to send them in one round
// trip. They run in order and stop at the first that fails. They cannot return
// anything.
type Batch struct {
	tx         pgx.Tx
	statements pgx.Batch
}

func NewBatch(tx pgx.Tx) *Batch { return &Batch{tx: tx} }

func (b *Batch) Exec(_ context.Context, sql string, arguments ...any) (pgconn.CommandTag, error) {
	b.statements.Queue(sql, arguments...)
	return pgconn.CommandTag{}, nil
}

// Send runs the statements.
func (b *Batch) Send(ctx context.Context) error {
	return b.tx.SendBatch(ctx, &b.statements).Close()
}

var errBatch = errors.New("a batch cannot return anything")

func (b *Batch) Query(context.Context, string, ...any) (pgx.Rows, error) { return nil, errBatch }

func (b *Batch) QueryRow(context.Context, string, ...any) pgx.Row { return noRow{} }

func (b *Batch) CopyFrom(context.Context, pgx.Identifier, []string, pgx.CopyFromSource) (int64, error) {
	return 0, errBatch
}

type noRow struct{}

func (noRow) Scan(...any) error { return errBatch }
