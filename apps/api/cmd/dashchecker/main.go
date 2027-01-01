// Command dashchecker is the whole API: one binary, one process.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/divquan/doraf/apps/api/internal/catalog"
	"github.com/divquan/doraf/apps/api/internal/identity"
	"github.com/divquan/doraf/apps/api/internal/platform/config"
	"github.com/divquan/doraf/apps/api/internal/platform/httpx"
	"github.com/divquan/doraf/apps/api/internal/platform/migrate"
	"github.com/divquan/doraf/apps/api/migrations"
)

const usage = `Usage: dashchecker <command>

  serve                   update the database if needed, and run the API
  migrate                 bring the database schema up to date
  seed                    create the products
  bootstrap-admin <name>  invite the first administrator
  job <name>              run one background job now, such as outbox-repair
  healthcheck             ask the running API whether it is alive
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	arguments := map[string]int{"bootstrap-admin": 1, "job": 1}
	if len(os.Args) < 2 || len(os.Args) != 2+arguments[os.Args[1]] {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err := run(ctx, os.Args[1], os.Args[2:]); err != nil {
		slog.New(slog.NewJSONHandler(os.Stderr, nil)).Error("failed",
			"command", os.Args[1], "error", err.Error())
		os.Exit(1)
	}
}

func run(ctx context.Context, command string, arguments []string) error {
	switch command {
	case "serve":
		settings, err := config.Load(os.Getenv)
		if err != nil {
			return err
		}
		return serve(ctx, settings, newLogger(settings.Production))
	case "migrate":
		return withConnection(ctx, func(connection *pgx.Conn) error {
			applied, err := migrate.Up(ctx, connection, migrations.Files)
			for _, name := range applied {
				fmt.Println("applied", name)
			}
			return err
		})
	case "seed":
		return withConnection(ctx, func(connection *pgx.Conn) error {
			return catalog.Seed(ctx, connection)
		})
	case "bootstrap-admin":
		return bootstrap(ctx, arguments[0])
	case "job":
		return runJob(ctx, arguments[0])
	case "healthcheck":
		return healthcheck(ctx)
	default:
		return errors.New("unknown command\n" + usage)
	}
}

// bootstrap prints a token that lets the first administrator register a passkey.
// Like migrate and seed, it needs only the database.
func bootstrap(ctx context.Context, name string) error {
	if name = strings.TrimSpace(name); name == "" || utf8.RuneCountInString(name) > 120 {
		return errors.New("the name must have 1 to 120 characters")
	}
	validFor, err := config.LoadEnrollmentTTL(os.Getenv)
	if err != nil {
		return err
	}
	return withConnection(ctx, func(connection *pgx.Conn) error {
		enrollment, err := identity.Bootstrap(ctx, connection, name, validFor)
		if err != nil {
			return err
		}
		encoded, err := httpx.Encode(enrollment)
		if err != nil {
			return err
		}
		_, err = fmt.Println(string(encoded))
		return err
	})
}

func newLogger(production bool) *slog.Logger {
	if production {
		return slog.New(slog.NewJSONHandler(os.Stdout, nil))
	}
	return slog.New(slog.NewTextHandler(os.Stdout, nil))
}

func withConnection(ctx context.Context, work func(*pgx.Conn) error) error {
	url, err := config.LoadMigrationURL(os.Getenv)
	if err != nil {
		return err
	}
	return connected(ctx, url, work)
}

func connected(ctx context.Context, url config.Secret, work func(*pgx.Conn) error) error {
	connection, err := pgx.Connect(ctx, string(url))
	if err != nil {
		return err
	}
	defer connection.Close(context.WithoutCancel(ctx))
	return work(connection)
}

// healthcheck exists because the image has no shell or curl.
func healthcheck(ctx context.Context) error {
	port, err := config.LoadPort(os.Getenv)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet,
		fmt.Sprintf("http://127.0.0.1:%d/health/live", port), nil)
	if err != nil {
		return err
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return errors.New(response.Status)
	}
	return nil
}
