package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"sync"
	"time"

	"github.com/divquan/doraf/apps/api-go/internal/operations"
	"github.com/divquan/doraf/apps/api-go/internal/platform/config"
	"github.com/divquan/doraf/apps/api-go/internal/platform/db"
)

// newWorker says who does each kind of work. It fails when a kind has nobody.
func (a *app) newWorker() (*operations.Worker, error) {
	handlers := map[string]operations.Handler{
		operations.DeliveryRequested:  a.delivery.Handle,
		operations.WithdrawalApproved: a.wallet.Submit,
		operations.RefundApproved:     a.refunds.Submit,
		operations.PolicyDue:          a.pricing.PolicyStarted,
		operations.OverrideDue:        a.pricing.OverrideStarted,
	}
	for kind := range operations.Problems {
		handlers[kind] = a.alerts.Handle
	}
	for _, kind := range operations.Recorded {
		handlers[kind] = operations.Ignore
	}
	return operations.NewWorker(a.database, a.logger, handlers)
}

// jobs catch what a crash, or a webhook that never came, left behind.
func (a *app) jobs() []operations.Job {
	return []operations.Job{
		{Name: "payment-initialization", Every: 2 * time.Minute, Run: a.orders.StartWaiting},
		{Name: "payment-reconciliation", Every: 5 * time.Minute, Run: a.orders.VerifyWaiting},
		{Name: "withdrawal-reconciliation", Every: 5 * time.Minute, Run: a.wallet.CheckTransfers},
		{Name: "refund-reconciliation", Every: 5 * time.Minute, Run: a.refunds.CheckRefunds},
		{Name: "invariant-audit", Every: 24 * time.Hour, Run: a.reporting.Audit},
	}
}

// runBackground works until ctx ends, and then finishes what it started.
func (a *app) runBackground(ctx context.Context) error {
	worker, err := a.newWorker()
	if err != nil {
		return err
	}
	var running sync.WaitGroup
	running.Go(func() { worker.Run(ctx) })
	running.Go(func() { operations.RunJobs(ctx, a.logger, a.jobs()) })
	running.Wait()
	return nil
}

// runJob runs one job now. "outbox-repair" does the work that is due in the
// outbox. The API does all of this by itself; the command is for tests and for
// finding out why something is stuck.
func runJob(ctx context.Context, name string) error {
	settings, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}
	// The result goes to standard output, so the logs go elsewhere.
	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	database, err := db.Open(ctx, string(settings.DatabaseURL))
	if err != nil {
		return err
	}
	defer database.Close()
	api := newApp(database, settings, logger)
	if name == "outbox-repair" {
		worker, err := api.newWorker()
		if err != nil {
			return err
		}
		return worker.RunDue(ctx)
	}
	names := []string{"outbox-repair"}
	for _, job := range api.jobs() {
		if job.Name == name {
			return job.Run(ctx)
		}
		names = append(names, job.Name)
	}
	return errors.New(fmt.Sprint("unknown job; choose one of ", names))
}
