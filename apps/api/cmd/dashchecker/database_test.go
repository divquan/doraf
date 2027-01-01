package main

import (
	"errors"
	"io/fs"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	"github.com/jackc/pgx/v5"

	"github.com/divquan/doraf/apps/api/internal/platform/config"
	"github.com/divquan/doraf/apps/api/internal/platform/dbtest"
	"github.com/divquan/doraf/apps/api/internal/platform/migrate"
	"github.com/divquan/doraf/apps/api/migrations"
)

// older makes a database that lacks the newest migration, whose name it returns.
func older(t *testing.T) (address, newest string) {
	t.Helper()
	address = dbtest.Create(t)
	names, err := fs.Glob(migrations.Files, "*.sql")
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(names)
	newest = names[len(names)-1]
	previous := fstest.MapFS{}
	for _, name := range names[:len(names)-1] {
		content, err := fs.ReadFile(migrations.Files, name)
		if err != nil {
			t.Fatal(err)
		}
		previous[name] = &fstest.MapFile{Data: content}
	}
	err = connected(t.Context(), config.Secret(address), func(connection *pgx.Conn) error {
		_, err := migrate.Up(t.Context(), connection, previous)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return address, newest
}

// open starts on a database the way serve does, and returns what it logged.
func open(t *testing.T, service, migrator string) (string, error) {
	t.Helper()
	logs := &lockedBuffer{}
	database, err := openDatabase(t.Context(), config.Config{
		DatabaseURL: config.Secret(service), MigrationURL: config.Secret(migrator),
	}, slog.New(slog.NewTextHandler(logs, nil)))
	if err == nil {
		database.Close()
	}
	return logs.String(), err
}

func readOnly(address string) string {
	return address + "?options=-c%20default_transaction_read_only%3Don"
}

func TestANewVersionUpdatesTheDatabase(t *testing.T) {
	t.Parallel()
	address, newest := older(t)
	// Every copy that starts at the same time must come up.
	logs := make([]string, 3)
	var group sync.WaitGroup
	for index := range logs {
		group.Go(func() {
			var err error
			if logs[index], err = open(t, address, address); err != nil {
				t.Error(err)
			}
		})
	}
	group.Wait()
	if count := strings.Count(strings.Join(logs, ""), "name="+newest); count != 1 {
		t.Errorf("applied %d times: %q", count, logs)
	}
	// Nothing is left to do, so a role that may not change anything is enough.
	if log, err := open(t, readOnly(address), readOnly(address)); err != nil || log != "" {
		t.Errorf("got %q, %v", log, err)
	}
}

func TestTheServiceCanHaveAWeakerRoleThanMigrations(t *testing.T) {
	t.Parallel()
	address, newest := older(t)
	if _, err := open(t, readOnly(address), readOnly(address)); err == nil {
		t.Error("updated the database with a role that may not")
	}
	if log, err := open(t, readOnly(address), address); err != nil || !strings.Contains(log, newest) {
		t.Errorf("got %q, %v", log, err)
	}
}

func TestDoesNotStartOnTheWrongDatabase(t *testing.T) {
	t.Parallel()
	empty := dbtest.Create(t)
	if _, err := open(t, empty, empty); !errors.Is(err, migrate.ErrEmpty) {
		t.Errorf("got %v", err)
	}
	err := connected(t.Context(), config.Secret(empty), func(connection *pgx.Conn) error {
		var tables int
		err := connection.QueryRow(t.Context(),
			"SELECT count(*) FROM pg_tables WHERE schemaname = 'public'").Scan(&tables)
		if tables != 0 {
			t.Errorf("created %d tables", tables)
		}
		return err
	})
	if err != nil {
		t.Error(err)
	}
}

func TestNoticesThatAnotherDatabaseWasUpdated(t *testing.T) {
	t.Parallel()
	address, _ := older(t)
	t.Run("other", func(t *testing.T) {
		other, _ := older(t)
		if _, err := open(t, address, other); !errors.Is(err, migrate.ErrPending) {
			t.Errorf("got %v", err)
		}
	})
}
