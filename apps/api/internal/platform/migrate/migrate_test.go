package migrate_test

import (
	"context"
	"errors"
	"io/fs"
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	"github.com/jackc/pgx/v5"

	"github.com/divquan/doraf/apps/api/internal/platform/dbtest"
	"github.com/divquan/doraf/apps/api/internal/platform/migrate"
	"github.com/divquan/doraf/apps/api/migrations"
)

// connect returns connections to a new, empty database.
func connect(t *testing.T) func() *pgx.Conn {
	t.Helper()
	address := dbtest.Create(t)
	return func() *pgx.Conn {
		connection, err := pgx.Connect(t.Context(), address)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = connection.Close(context.Background()) })
		return connection
	}
}

func files(contents ...string) fstest.MapFS {
	names := []string{"0001_first.sql", "0002_second.sql"}
	result := fstest.MapFS{}
	for index, content := range contents {
		result[names[index]] = &fstest.MapFile{Data: []byte(content)}
	}
	return result
}

func TestAppliesTheRealMigrationsOnceUnderCompetition(t *testing.T) {
	open := connect(t)
	if err := migrate.Check(t.Context(), open(), migrations.Files); !errors.Is(err, migrate.ErrEmpty) {
		t.Errorf("an empty database passed the check: %v", err)
	}
	connections := []*pgx.Conn{open(), open(), open()}
	counts := make([]int, len(connections))
	var group sync.WaitGroup
	for index, connection := range connections {
		group.Go(func() {
			applied, err := migrate.Up(t.Context(), connection, migrations.Files)
			if err != nil {
				t.Error(err)
			}
			counts[index] = len(applied)
		})
	}
	group.Wait()
	all, _ := fs.Glob(migrations.Files, "*.sql")
	if total := counts[0] + counts[1] + counts[2]; total != len(all) {
		t.Errorf("applied %v times", counts)
	}
	if err := migrate.Check(t.Context(), connections[0], migrations.Files); err != nil {
		t.Error(err)
	}
}

func TestLeavesNothingBehindWhenAMigrationFails(t *testing.T) {
	connection := connect(t)()
	broken := files("CREATE TABLE first ()", "CREATE TABLE second (); SELECT 1/0")
	applied, err := migrate.Up(t.Context(), connection, broken)
	if err == nil || len(applied) != 1 || !strings.Contains(err.Error(), "0002_second.sql") {
		t.Fatalf("got %v, %v", applied, err)
	}
	if err := migrate.Check(t.Context(), connection, broken); !errors.Is(err, migrate.ErrPending) {
		t.Errorf("the failed migration was recorded: %v", err)
	}
	fixed := files("CREATE TABLE first ()", "CREATE TABLE second ()")
	if applied, err := migrate.Up(t.Context(), connection, fixed); err != nil || len(applied) != 1 {
		t.Errorf("got %v, %v", applied, err)
	}
}

func TestNoticesAnEditedMigration(t *testing.T) {
	connection := connect(t)()
	if _, err := migrate.Up(t.Context(), connection, files("CREATE TABLE first ()")); err != nil {
		t.Fatal(err)
	}
	edited := files("CREATE TABLE first (id int)")
	if _, err := migrate.Up(t.Context(), connection, edited); err == nil {
		t.Error("migrate accepted an edited migration")
	}
	if err := migrate.Check(t.Context(), connection, edited); err == nil || errors.Is(err, migrate.ErrPending) {
		t.Errorf("the check missed an edited migration: %v", err)
	}
}

func TestGivesUpWhenTheTableStaysBusy(t *testing.T) {
	t.Parallel()
	open := connect(t)
	connection := open()
	if _, err := migrate.Up(t.Context(), connection, files("CREATE TABLE first ()")); err != nil {
		t.Fatal(err)
	}
	busy, err := open().Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := busy.Exec(t.Context(), "LOCK TABLE first IN ACCESS SHARE MODE"); err != nil {
		t.Fatal(err)
	}
	both := files("CREATE TABLE first ()", "ALTER TABLE first ADD name text")
	if applied, err := migrate.Up(t.Context(), connection, both); err == nil || len(applied) != 0 {
		t.Errorf("got %v, %v", applied, err)
	}
	if err := busy.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}
	if applied, err := migrate.Up(t.Context(), connection, both); err != nil || len(applied) != 1 {
		t.Errorf("got %v, %v", applied, err)
	}
}
