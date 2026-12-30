package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/acme/autocert"

	"github.com/divquan/doraf/apps/api-go/internal/agents"
	"github.com/divquan/doraf/apps/api-go/internal/catalog"
	"github.com/divquan/doraf/apps/api-go/internal/identity"
	"github.com/divquan/doraf/apps/api-go/internal/inventory"
	"github.com/divquan/doraf/apps/api-go/internal/orders"
	"github.com/divquan/doraf/apps/api-go/internal/platform/config"
	"github.com/divquan/doraf/apps/api-go/internal/platform/db"
	"github.com/divquan/doraf/apps/api-go/internal/platform/httpx"
	"github.com/divquan/doraf/apps/api-go/internal/platform/hubtel"
	"github.com/divquan/doraf/apps/api-go/internal/platform/migrate"
	"github.com/divquan/doraf/apps/api-go/internal/pricing"
	"github.com/divquan/doraf/apps/api-go/migrations"
)

// Docker waits ten seconds before it kills a container.
const shutdownTimeout = 8 * time.Second

func serve(ctx context.Context, settings config.Config, logger *slog.Logger) error {
	database, err := db.Open(ctx, string(settings.DatabaseURL))
	if err != nil {
		return err
	}
	defer database.Close()
	if err := migrate.Check(ctx, database, migrations.Files); err != nil {
		return err
	}
	return listen(ctx, settings, logger, newRouter(database, settings, logger))
}

func newRouter(database *pgxpool.Pool, settings config.Config, logger *slog.Logger) *httpx.Router {
	router := httpx.NewRouter(logger, limits, string(settings.WebAppSecret))
	router.Handle("GET /health/live", func(w http.ResponseWriter, _ *http.Request) error {
		return httpx.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	router.Handle("GET /health/ready", func(w http.ResponseWriter, r *http.Request) error {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := database.Ping(ctx); err != nil {
			return err
		}
		return httpx.JSON(w, http.StatusOK, struct {
			Status       string   `json:"status"`
			Dependencies []string `json:"dependencies"`
		}{"ok", []string{"database"}})
	})
	people := identity.New(database, settings.Keys, settings.Internal)
	people.Routes(router)
	catalog.Routes(router, database, people)
	prices := pricing.New(database)
	prices.Routes(router, people)
	agents.New(database, people, prices, hubtel.New(settings.Hubtel), logger, settings).Routes(router)
	inventory.New(database, settings.Keys).Routes(router, people)
	orders.New(database).Routes(router, people)
	return router
}

// listen runs until ctx ends, then lets requests in progress finish.
func listen(ctx context.Context, settings config.Config, logger *slog.Logger, api http.Handler) error {
	plain := newServer(settings.Port, api, logger)
	servers := []*http.Server{plain}
	start := map[*http.Server]func(net.Listener) error{plain: plain.Serve}

	if len(settings.TLS.Domains) > 0 {
		certificates := &autocert.Manager{
			Prompt:     autocert.AcceptTOS,
			Cache:      autocert.DirCache(settings.TLS.CacheDir),
			HostPolicy: autocert.HostWhitelist(settings.TLS.Domains...),
		}
		secure := newServer(settings.TLS.Port, api, logger)
		secure.TLSConfig = certificates.TLSConfig()
		servers = append(servers, secure)
		start[secure] = func(l net.Listener) error { return secure.ServeTLS(l, "", "") }

		// Plain HTTP now only proves domain ownership, redirects, and answers
		// the container's own health check.
		redirect := certificates.HTTPHandler(nil)
		plain.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/health/live" {
				api.ServeHTTP(w, r)
				return
			}
			redirect.ServeHTTP(w, r)
		})
	}

	// Take every port before serving on any, so a clash stops the whole start.
	listeners := make([]net.Listener, len(servers))
	for index, server := range servers {
		listener, err := net.Listen("tcp", server.Addr)
		if err != nil {
			return err
		}
		defer listener.Close()
		listeners[index] = listener
	}
	failed := make(chan error, len(servers))
	for index, server := range servers {
		go func() { failed <- start[server](listeners[index]) }()
	}
	logger.Info("serving", "port", settings.Port, "domains", settings.TLS.Domains)

	var err error
	select {
	case <-ctx.Done():
	case err = <-failed:
	}
	logger.Info("stopping")
	ending, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()
	for _, server := range servers {
		err = errors.Join(err, server.Shutdown(ending))
	}
	return err
}

func newServer(port int, handler http.Handler, logger *slog.Logger) *http.Server {
	return &http.Server{
		Addr:              fmt.Sprintf(":%d", port),
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    16 << 10,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelWarn),
	}
}
