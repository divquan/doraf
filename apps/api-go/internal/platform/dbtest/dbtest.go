// Package dbtest gives a test its own database.
package dbtest

import (
	"context"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/divquan/doraf/apps/api-go/internal/platform/db"
	"github.com/divquan/doraf/apps/api-go/internal/platform/migrate"
	"github.com/divquan/doraf/apps/api-go/migrations"
)

// Create makes an empty database and returns its URL. It skips the test when
// TEST_DATABASE_URL is not set.
func Create(t *testing.T) string {
	t.Helper()
	address := os.Getenv("TEST_DATABASE_URL")
	if address == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	name := "go_" + strings.ToLower(strings.ReplaceAll(t.Name(), "/", "_"))
	server, err := pgx.Connect(t.Context(), address)
	if err != nil {
		t.Fatal(err)
	}
	quoted := pgx.Identifier{name}.Sanitize()
	for _, statement := range []string{
		"DROP DATABASE IF EXISTS " + quoted + " WITH (FORCE)", "CREATE DATABASE " + quoted,
	} {
		if _, err := server.Exec(t.Context(), statement); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		ctx := context.Background()
		if _, err := server.Exec(ctx, "DROP DATABASE "+quoted+" WITH (FORCE)"); err != nil {
			t.Error(err)
		}
		_ = server.Close(ctx)
	})
	parsed, err := url.Parse(address)
	if err != nil {
		t.Fatal(err)
	}
	parsed.Path = "/" + name
	return parsed.String()
}

// Migrated returns connections to a new database with the current schema.
func Migrated(t *testing.T) *pgxpool.Pool {
	t.Helper()
	address := Create(t)
	connection, err := pgx.Connect(t.Context(), address)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := migrate.Up(t.Context(), connection, migrations.Files); err != nil {
		t.Fatal(err)
	}
	_ = connection.Close(t.Context())
	pool, err := db.Open(t.Context(), address)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}
