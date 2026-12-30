// Package reporting shows staff the totals of the business, and checks that the
// records agree with each other.
package reporting

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/divquan/doraf/apps/api-go/internal/identity"
	"github.com/divquan/doraf/apps/api-go/internal/operations"
	"github.com/divquan/doraf/apps/api-go/internal/platform/db"
	"github.com/divquan/doraf/apps/api-go/internal/platform/httpx"
	"github.com/divquan/doraf/apps/api-go/internal/reporting/reportingdb"
)

type Service struct {
	pool    *pgxpool.Pool
	queries *reportingdb.Queries
	logger  *slog.Logger
}

func New(pool *pgxpool.Pool, logger *slog.Logger) *Service {
	return &Service{pool, reportingdb.New(pool), logger}
}

func (s *Service) Routes(router *httpx.Router, people *identity.Service) {
	const path = "/v1/admin/reporting/"
	router.Handle("GET "+path+"overview", people.Staff(s.overview, identity.Administrator, identity.Support))
	router.Handle("GET "+path+"invariants", people.Staff(s.invariants, identity.Administrator, identity.Support))
	router.Handle("POST "+path+"requeue-outbox", people.Staff(s.requeue, identity.Administrator, identity.Support))
}

type check struct {
	Code        string       `json:"code"`
	Name        string       `json:"name"`
	Status      string       `json:"status"`
	Details     string       `json:"details"`
	Anomalies   int64        `json:"anomalyCount"`
	StuckEvents []stuckEvent `json:"stuckEvents,omitzero"`
}

type stuckEvent struct {
	ID            string     `json:"id"`
	EventType     string     `json:"eventType"`
	AggregateType string     `json:"aggregateType"`
	AggregateID   string     `json:"aggregateId"`
	State         string     `json:"state"`
	AvailableAt   time.Time  `json:"availableAt"`
	ClaimedAt     *time.Time `json:"claimedAt"`
	LeaseUntil    *time.Time `json:"leaseUntil"`
	LastError     *string    `json:"lastError"`
	CreatedAt     time.Time  `json:"createdAt"`
}

type audit struct {
	Status    string    `json:"status"`
	AuditedAt time.Time `json:"auditedAt"`
	Checks    []check   `json:"checks"`
}

func (a audit) healthy() bool { return a.Status == "HEALTHY" }

// newCheck words the outcome of a check that found some anomalies.
func newCheck(code, name string, anomalies int64, good, bad string) check {
	if anomalies > 0 {
		return check{Code: code, Name: name, Status: "FAIL", Details: bad, Anomalies: anomalies}
	}
	return check{Code: code, Name: name, Status: "PASS", Details: good}
}

// run does every check. Each is one query, so it sees one moment.
func (s *Service) run(ctx context.Context) (result audit, err error) {
	wallets, err := s.queries.CheckWallets(ctx)
	if err != nil {
		return result, err
	}
	stock, err := s.queries.CheckStock(ctx)
	if err != nil {
		return result, err
	}
	orders, err := s.queries.CountUnallocatedOrders(ctx)
	if err != nil {
		return result, err
	}
	stuck, err := s.queries.ListStuckEvents(ctx)
	if err != nil {
		return result, err
	}
	stuckTotal, events := int64(0), make([]stuckEvent, len(stuck))
	for index, row := range stuck {
		stuckTotal = row.Total
		events[index] = stuckEvent{
			row.ID, row.EventType, row.AggregateType, row.AggregateID, row.State, row.AvailableAt,
			row.ClaimedAt, row.LeaseUntil, row.LastError, row.CreatedAt,
		}
	}
	work := newCheck("OUTBOX_QUEUE_STUCK_WORK", "Outbox Event Processing Latency", stuckTotal,
		"Outbox processing queue is clear",
		fmt.Sprintf("%d outbox event(s) have been stuck pending > 10 minutes", stuckTotal))
	work.StuckEvents = events
	result = audit{"HEALTHY", time.Now(), []check{
		newCheck("WALLET_LEDGER_INTEGRITY", "Wallet Ledger & Hold Balance Consistency", wallets.Wrong,
			fmt.Sprintf("All %d wallets have valid withdrawable balances", wallets.Total),
			fmt.Sprintf("%d wallet(s) exhibit overspent or negative available balances", wallets.Wrong)),
		newCheck("INVENTORY_STOCK_CONSISTENCY", "Inventory Stock & Availability Grouping", stock.Wrong,
			fmt.Sprintf("All %d product catalogs match total imported voucher counts", stock.Total),
			fmt.Sprintf("%d product(s) have voucher status count mismatches", stock.Wrong)),
		newCheck("ORDER_FULFILLMENT_ALLOCATIONS", "Paid Order Voucher Allocations", orders,
			"All paid orders have complete voucher allocations",
			fmt.Sprintf("%d paid order(s) are missing voucher allocations", orders)),
		work,
	}}
	for _, check := range result.Checks {
		if check.Anomalies > 0 {
			result.Status = "DISCREPANCY_DETECTED"
		}
	}
	return result, nil
}

func (s *Service) invariants(w http.ResponseWriter, r *http.Request, _ identity.Staff) error {
	result, err := s.run(r.Context())
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusOK, result)
}

// Audit runs the checks when nobody is looking, and alerts the owner at most
// once a day.
func (s *Service) Audit(ctx context.Context) error {
	result, err := s.run(ctx)
	if err != nil || result.healthy() {
		return err
	}
	var failed []string
	for _, check := range result.Checks {
		if check.Anomalies > 0 {
			failed = append(failed, check.Details)
		}
	}
	problems := strings.Join(failed, "; ")
	s.logger.Error("records do not add up", "problems", problems)
	_, err = db.InTx(ctx, s.pool, func(tx pgx.Tx) (none struct{}, err error) {
		return none, operations.Enqueue(ctx, tx, operations.OutboxEvent{
			Type: operations.RecordsWrong, AggregateType: "REPORT", Version: 1,
			AggregateID: result.AuditedAt.UTC().Format(time.DateOnly),
			Payload:     operations.AlertDetails{Reference: problems},
		})
	})
	return err
}

type financial struct {
	Sales            int64 `json:"totalGrossSalesMinor,string"`
	Commissions      int64 `json:"totalAgentCommissionsMinor,string"`
	Net              int64 `json:"totalPlatformNetMinor,string"`
	Wallets          int64 `json:"totalActiveWalletBalancesMinor,string"`
	Holds            int64 `json:"totalActiveHoldsMinor,string"`
	Withdrawals      int64 `json:"pendingWithdrawalCount"`
	WithdrawalAmount int64 `json:"pendingWithdrawalAmountMinor,string"`
}

type deliveries struct {
	Pending   int64 `json:"pending"`
	Submitted int64 `json:"submitted"`
	Delivered int64 `json:"delivered"`
	Failed    int64 `json:"failed"`
}

type fulfillment struct {
	Total      int64                             `json:"totalOrders"`
	Paid       int64                             `json:"paidOrders"`
	Unpaid     int64                             `json:"pendingOrders"`
	Deliveries deliveries                        `json:"deliveriesCount"`
	Products   []reportingdb.ListProductSalesRow `json:"productSales"`
}

type people struct {
	Active    int64 `json:"activeAgentCount"`
	Suspended int64 `json:"suspendedAgentCount"`
	Outbox    int64 `json:"pendingOutboxCount"`
}

func (s *Service) overview(w http.ResponseWriter, r *http.Request, _ identity.Staff) error {
	ctx := r.Context()
	result, err := s.run(ctx)
	if err != nil {
		return err
	}
	money, err := s.queries.GetFinances(ctx)
	if err != nil {
		return err
	}
	counts, err := s.queries.GetCounts(ctx)
	if err != nil {
		return err
	}
	products, err := s.queries.ListProductSales(ctx)
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusOK, struct {
		Invariants  audit       `json:"invariants"`
		Financial   financial   `json:"financial"`
		Fulfillment fulfillment `json:"fulfillment"`
		Operations  people      `json:"operations"`
	}{
		result,
		financial{
			money.Sales, money.Commissions, max(0, money.Sales-money.Commissions), money.Wallets, money.Holds,
			money.Withdrawals, money.WithdrawalAmount,
		},
		fulfillment{
			counts.Orders, counts.Paid, counts.Unpaid,
			deliveries{counts.Pending, counts.Submitted, counts.Delivered, counts.Failed}, products,
		},
		people{counts.Active, counts.Suspended, counts.Outbox},
	})
}

// requeue gives stuck background work another chance.
func (s *Service) requeue(w http.ResponseWriter, r *http.Request, staff identity.Staff) error {
	ctx := r.Context()
	count, err := db.InTx(ctx, s.pool, func(tx pgx.Tx) (int, error) {
		events, err := s.queries.WithTx(tx).RequeueStuckEvents(ctx)
		for _, event := range events {
			err = errors.Join(err, operations.Audit(ctx, tx, staff.Actor, operations.AuditEvent{
				Action: "OUTBOX_CLAIM_REQUEUED", EntityType: "OUTBOX_EVENT", EntityID: event.ID,
				Reason: "Manual recovery of expired outbox claim",
				Metadata: map[string]any{
					"eventType": event.EventType, "aggregateType": event.AggregateType,
					"aggregateId": event.AggregateID, "attemptCount": event.AttemptCount,
				},
			}))
		}
		return len(events), err
	})
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, map[string]int{"requeuedCount": count})
}
