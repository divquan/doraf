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
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/divquan/doraf/apps/api-go/internal/catalog"
	"github.com/divquan/doraf/apps/api-go/internal/platform/config"
	"github.com/divquan/doraf/apps/api-go/internal/platform/migrate"
	"github.com/divquan/doraf/apps/api-go/migrations"
)

const usage = `Usage: dashchecker <command>

  serve        run the API
  migrate      bring the database schema up to date
  seed         create the products
  healthcheck  ask the running API whether it is alive
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if len(os.Args) != 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err := run(ctx, os.Args[1]); err != nil {
		slog.New(slog.NewJSONHandler(os.Stderr, nil)).Error("failed",
			"command", os.Args[1], "error", err.Error())
		os.Exit(1)
	}
}

func run(ctx context.Context, command string) error {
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
	case "healthcheck":
		return healthcheck(ctx)
	default:
		return errors.New("unknown command\n" + usage)
	}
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
