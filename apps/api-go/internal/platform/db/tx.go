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

const attempts = 4

// InTx runs work in one read-committed transaction, so work must lock the rows
// it depends on. It may run more than once: PostgreSQL ends one side of a
// deadlock, and trying again is the answer. Never call a provider inside it.
func InTx[T any](ctx context.Context, pool *pgxpool.Pool, work func(pgx.Tx) (T, error)) (T, error) {
	for attempt := 1; ; attempt++ {
		var result T
		err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) (err error) {
			result, err = work(tx)
			return err
		})
		if err == nil || attempt == attempts || !retryable(err) {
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
	return ok && (failure.Code == "40001" || failure.Code == "40P01")
}

// Violates reports whether err comes from this constraint or unique index.
func Violates(err error, constraint string) bool {
	failure, ok := errors.AsType[*pgconn.PgError](err)
	return ok && failure.ConstraintName == constraint
}
