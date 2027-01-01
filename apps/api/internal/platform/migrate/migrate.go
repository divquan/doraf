// Package migrate applies the embedded SQL migrations.
package migrate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"slices"

	"github.com/jackc/pgx/v5"
)

// Any constant works, as long as every copy of the service uses the same one.
const lockID = 5005

const createTable = `CREATE TABLE IF NOT EXISTS schema_migration (
	name text PRIMARY KEY,
	checksum text NOT NULL,
	applied_at timestamptz NOT NULL DEFAULT now()
)`

type migration struct{ name, sql, checksum string }

// Up applies what is missing and returns the names. Each migration and its
// record commit together, so a failed one leaves nothing behind.
func Up(ctx context.Context, connection *pgx.Conn, files fs.FS) ([]string, error) {
	migrations, err := read(files)
	if err != nil {
		return nil, err
	}
	var applied []string
	for _, next := range migrations {
		err := pgx.BeginFunc(ctx, connection, func(tx pgx.Tx) error {
			// Held until commit, so two deployments cannot apply it twice.
			if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", lockID); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, createTable); err != nil {
				return err
			}
			// The previous version is still selling. Everyone who needs a table
			// queues behind a migration that waits for it, so do not wait long.
			if _, err := tx.Exec(ctx, "SET LOCAL lock_timeout = '5s'"); err != nil {
				return err
			}
			done, err := recorded(ctx, tx)
			if err != nil {
				return err
			}
			if missing, err := next.missing(done); err != nil || !missing {
				return err
			}
			if _, err := tx.Exec(ctx, next.sql); err != nil {
				return err
			}
			_, err = tx.Exec(ctx,
				"INSERT INTO schema_migration (name, checksum) VALUES ($1, $2)",
				next.name, next.checksum)
			if err == nil {
				applied = append(applied, next.name)
			}
			return err
		})
		if err != nil {
			return applied, fmt.Errorf("migration %s: %w", next.name, err)
		}
	}
	return applied, nil
}

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

var (
	// ErrEmpty means the database was never set up, or the address is wrong.
	ErrEmpty = errors.New("the database has no tables; check its address, and run \"dashchecker migrate\" and \"dashchecker seed\" if it is new")
	// ErrPending means the database is older than this binary.
	ErrPending = errors.New("the database is missing migrations; run \"dashchecker migrate\"")
)

// Check returns an error unless every migration has been applied unchanged.
func Check(ctx context.Context, database querier, files fs.FS) error {
	migrations, err := read(files)
	if err != nil {
		return err
	}
	rows, err := database.Query(ctx, "SELECT to_regclass('schema_migration') IS NOT NULL")
	if err != nil {
		return err
	}
	exists, err := pgx.CollectExactlyOneRow(rows, pgx.RowTo[bool])
	if err != nil {
		return err
	}
	if !exists {
		return ErrEmpty
	}
	done, err := recorded(ctx, database)
	if err != nil {
		return err
	}
	for _, next := range migrations {
		if missing, err := next.missing(done); err != nil {
			return err
		} else if missing {
			return ErrPending
		}
	}
	return nil
}

func (m migration) missing(done map[string]string) (bool, error) {
	checksum, found := done[m.name]
	if found && checksum != m.checksum {
		return false, fmt.Errorf("%s changed after it was applied", m.name)
	}
	return !found, nil
}

func recorded(ctx context.Context, database querier) (map[string]string, error) {
	rows, err := database.Query(ctx, "SELECT name, checksum FROM schema_migration")
	if err != nil {
		return nil, err
	}
	done := map[string]string{}
	var name, checksum string
	_, err = pgx.ForEachRow(rows, []any{&name, &checksum}, func() error {
		done[name] = checksum
		return nil
	})
	return done, err
}

func read(files fs.FS) ([]migration, error) {
	names, err := fs.Glob(files, "*.sql")
	if err != nil {
		return nil, err
	}
	slices.Sort(names)
	migrations := make([]migration, 0, len(names))
	for _, name := range names {
		content, err := fs.ReadFile(files, name)
		if err != nil {
			return nil, err
		}
		sum := sha256.Sum256(content)
		migrations = append(migrations,
			migration{name, string(content), hex.EncodeToString(sum[:])})
	}
	return migrations, nil
}
