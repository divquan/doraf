package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/acme/autocert"

	"github.com/divquan/doraf/apps/api/internal/agents"
	"github.com/divquan/doraf/apps/api/internal/catalog"
	"github.com/divquan/doraf/apps/api/internal/delivery"
	"github.com/divquan/doraf/apps/api/internal/identity"
	"github.com/divquan/doraf/apps/api/internal/inventory"
	"github.com/divquan/doraf/apps/api/internal/operations"
	"github.com/divquan/doraf/apps/api/internal/orders"
	"github.com/divquan/doraf/apps/api/internal/platform/config"
	"github.com/divquan/doraf/apps/api/internal/platform/db"
	"github.com/divquan/doraf/apps/api/internal/platform/httpx"
	"github.com/divquan/doraf/apps/api/internal/platform/hubtel"
	"github.com/divquan/doraf/apps/api/internal/platform/loops"
	"github.com/divquan/doraf/apps/api/internal/platform/migrate"
	"github.com/divquan/doraf/apps/api/internal/platform/paystack"
	"github.com/divquan/doraf/apps/api/internal/pricing"
	"github.com/divquan/doraf/apps/api/internal/recovery"
	"github.com/divquan/doraf/apps/api/internal/refunds"
	"github.com/divquan/doraf/apps/api/internal/reporting"
	"github.com/divquan/doraf/apps/api/internal/wallet"
	"github.com/divquan/doraf/apps/api/migrations"
)

// Docker waits ten seconds before it kills a container.
const shutdownTimeout = 8 * time.Second

func serve(ctx context.Context, settings config.Config, logger *slog.Logger) error {
	database, err := openDatabase(ctx, settings, logger)
	if err != nil {
		return err
	}
	defer database.Close()
	api := newApp(database, settings, logger)

	working, stop := context.WithCancel(ctx)
	defer stop()
	stopped := make(chan error, 1)
	go func() { stopped <- api.runBackground(working); stop() }()
	err = listen(working, settings, logger, api.router())
	stop()
	select {
	case failure := <-stopped:
		return errors.Join(err, failure)
	case <-time.After(shutdownTimeout):
		// Whatever is left runs again after its lease.
		return err
	}
}

// openDatabase connects, and updates a database that is older than this version.
// It changes nothing in one that is up to date, so that the service can run
// with a role that may not change tables. It refuses an empty one, because that
// is more often a wrong address than a new shop.
func openDatabase(ctx context.Context, settings config.Config, logger *slog.Logger) (*pgxpool.Pool, error) {
	database, err := db.Open(ctx, string(settings.DatabaseURL))
	if err != nil {
		return nil, err
	}
	err = migrate.Check(ctx, database, migrations.Files)
	if errors.Is(err, migrate.ErrPending) {
		logger.Info("updating the database")
		var applied []string
		err = connected(ctx, settings.MigrationURL, func(connection *pgx.Conn) (err error) {
			applied, err = migrate.Up(ctx, connection, migrations.Files)
			return err
		})
		for _, name := range applied {
			logger.Info("migration applied", "name", name)
		}
		if err == nil {
			// DIRECT_URL can name another database by mistake.
			err = migrate.Check(ctx, database, migrations.Files)
		}
	}
	if err != nil {
		database.Close()
		return nil, err
	}
	return database, nil
}

// app is every part of the API, connected.
type app struct {
	database  *pgxpool.Pool
	settings  config.Config
	logger    *slog.Logger
	people    *identity.Service
	pricing   *pricing.Service
	agents    *agents.Service
	inventory *inventory.Service
	orders    *orders.Service
	delivery  *delivery.Service
	recovery  *recovery.Service
	wallet    *wallet.Service
	refunds   *refunds.Service
	reporting *reporting.Service
	alerts    *operations.Alerts
}

func newApp(database *pgxpool.Pool, settings config.Config, logger *slog.Logger) *app {
	sms, email := hubtel.New(settings.Hubtel), loops.New(settings.Loops)
	payments := paystack.New(settings.Paystack)
	people := identity.New(database, settings.Keys, settings.Internal)
	prices := pricing.New(database)
	stock := inventory.New(database, settings.Keys)
	sellers := agents.New(database, people, prices, sms, logger, settings)
	payouts := wallet.New(database, sellers, payments, logger)
	return &app{
		database: database, settings: settings, logger: logger,
		people: people, pricing: prices, inventory: stock, agents: sellers, wallet: payouts,
		orders:    orders.New(database, stock, payouts, payments, logger, settings),
		delivery:  delivery.New(database, stock, sms, email, logger, settings),
		recovery:  recovery.New(database, stock, sms, logger, settings),
		refunds:   refunds.New(database, payments, logger),
		reporting: reporting.New(database, logger),
		alerts:    operations.NewAlerts(logger, email, settings.Alerts),
	}
}

func (a *app) router() *httpx.Router {
	router := httpx.NewRouter(a.logger, limits, string(a.settings.WebAppSecret))
	router.Handle("GET /health/live", func(w http.ResponseWriter, _ *http.Request) error {
		return httpx.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	router.Handle("GET /health/ready", func(w http.ResponseWriter, r *http.Request) error {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := a.database.Ping(ctx); err != nil {
			return err
		}
		return httpx.JSON(w, http.StatusOK, struct {
			Status       string   `json:"status"`
			Dependencies []string `json:"dependencies"`
		}{"ok", []string{"database"}})
	})
	a.people.Routes(router)
	catalog.Routes(router, a.database, a.people)
	a.pricing.Routes(router, a.people)
	a.agents.Routes(router)
	a.inventory.Routes(router, a.people)
	a.orders.Routes(router, a.people)
	a.recovery.Routes(router)
	a.wallet.Routes(router, a.people)
	a.refunds.Routes(router, a.people)
	a.reporting.Routes(router, a.people)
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
