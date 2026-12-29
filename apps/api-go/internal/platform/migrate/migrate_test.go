package migrate

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	"github.com/jackc/pgx/v5"

	"github.com/divquan/doraf/apps/api-go/migrations"
)

// connect returns connections to a new, empty database.
func connect(t *testing.T) func() *pgx.Conn {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	const name = "migrate_test"
	server, err := pgx.Connect(t.Context(), url)
	if err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		"DROP DATABASE IF EXISTS " + name + " WITH (FORCE)", "CREATE DATABASE " + name,
	} {
		if _, err := server.Exec(t.Context(), statement); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		ctx := context.Background()
		if _, err := server.Exec(ctx, "DROP DATABASE "+name+" WITH (FORCE)"); err != nil {
			t.Error(err)
		}
		_ = server.Close(ctx)
	})
	return func() *pgx.Conn {
		config := server.Config().Copy()
		config.Database = name
		connection, err := pgx.ConnectConfig(t.Context(), config)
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
	if err := Check(t.Context(), open(), migrations.Files); !errors.Is(err, ErrPending) {
		t.Errorf("an empty database passed the check: %v", err)
	}
	connections := []*pgx.Conn{open(), open(), open()}
	counts := make([]int, len(connections))
	var group sync.WaitGroup
	for index, connection := range connections {
		group.Go(func() {
			applied, err := Up(t.Context(), connection, migrations.Files)
			if err != nil {
				t.Error(err)
			}
			counts[index] = len(applied)
		})
	}
	group.Wait()
	if total := counts[0] + counts[1] + counts[2]; total != 1 {
		t.Errorf("applied %v times", counts)
	}
	if err := Check(t.Context(), connections[0], migrations.Files); err != nil {
		t.Error(err)
	}
}

func TestLeavesNothingBehindWhenAMigrationFails(t *testing.T) {
	connection := connect(t)()
	broken := files("CREATE TABLE first ()", "CREATE TABLE second (); SELECT 1/0")
	applied, err := Up(t.Context(), connection, broken)
	if err == nil || len(applied) != 1 || !strings.Contains(err.Error(), "0002_second.sql") {
		t.Fatalf("got %v, %v", applied, err)
	}
	if err := Check(t.Context(), connection, broken); !errors.Is(err, ErrPending) {
		t.Errorf("the failed migration was recorded: %v", err)
	}
	fixed := files("CREATE TABLE first ()", "CREATE TABLE second ()")
	if applied, err := Up(t.Context(), connection, fixed); err != nil || len(applied) != 1 {
		t.Errorf("got %v, %v", applied, err)
	}
}

func TestNoticesAnEditedMigration(t *testing.T) {
	connection := connect(t)()
	if _, err := Up(t.Context(), connection, files("CREATE TABLE first ()")); err != nil {
		t.Fatal(err)
	}
	edited := files("CREATE TABLE first (id int)")
	if _, err := Up(t.Context(), connection, edited); err == nil {
		t.Error("migrate accepted an edited migration")
	}
	if err := Check(t.Context(), connection, edited); err == nil || errors.Is(err, ErrPending) {
		t.Errorf("the check missed an edited migration: %v", err)
	}
}
