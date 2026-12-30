// Package refunds pays buyers back: the second payment of an order, or an order
// that ran out of vouchers. An administrator approves each one first.
package refunds

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/divquan/doraf/apps/api-go/internal/identity"
	"github.com/divquan/doraf/apps/api-go/internal/operations"
	"github.com/divquan/doraf/apps/api-go/internal/platform/db"
	"github.com/divquan/doraf/apps/api-go/internal/platform/httpx"
	"github.com/divquan/doraf/apps/api-go/internal/platform/paystack"
	"github.com/divquan/doraf/apps/api-go/internal/refunds/refundsdb"
)

const (
	// Nobody else touches a refund this long after it is sent. It is longer
	// than a call to Paystack can take.
	submitLease  = 2 * time.Minute
	maxInOneTurn = 200

	unfulfillable = "UNFULFILLABLE_PAID_ORDER"
)

type Service struct {
	pool     *pgxpool.Pool
	queries  *refundsdb.Queries
	paystack *paystack.Client
	logger   *slog.Logger
}

func New(pool *pgxpool.Pool, payments *paystack.Client, logger *slog.Logger) *Service {
	return &Service{pool, refundsdb.New(pool), payments, logger}
}

func (s *Service) Routes(router *httpx.Router, people *identity.Service) {
	administrator := func(pattern string, handler func(http.ResponseWriter, *http.Request, identity.Staff) error) {
		router.Handle(pattern, people.Staff(handler, identity.Administrator))
	}
	administrator("GET /v1/admin/refunds", s.list)
	administrator("POST /v1/admin/refunds/{refundId}/approve", s.approve)
	administrator("GET /v1/admin/orders/fulfillment-exceptions", s.listExceptions)
	administrator("POST /v1/admin/orders/fulfillment-exceptions/{orderId}/refund-request", s.refundException)
}

type order struct {
	PublicReference string `json:"publicReference"`
}

type listed struct {
	ID               string         `json:"id"`
	OrderID          string         `json:"orderId"`
	PaymentAttemptID string         `json:"paymentAttemptId"`
	Amount           string         `json:"amountMinor"`
	Currency         string         `json:"currency"`
	Reason           string         `json:"reason"`
	State            string         `json:"state"`
	RequestedAt      time.Time      `json:"requestedAt"`
	UpdatedAt        time.Time      `json:"updatedAt"`
	LastError        *string        `json:"lastError"`
	SafeMetadata     jsontext.Value `json:"safeMetadata"`
	Order            order          `json:"order"`
	PaymentReference string         `json:"paymentReference"`
}

func (s *Service) list(w http.ResponseWriter, r *http.Request, _ identity.Staff) error {
	rows, err := s.queries.ListRefunds(r.Context(), r.URL.Query().Get("all") == "true")
	if err != nil {
		return err
	}
	refunds := make([]listed, len(rows))
	for index, row := range rows {
		refunds[index] = listed{
			row.ID, row.OrderID, row.PaymentAttemptID, row.AmountMinor, row.Currency, row.Reason, row.State,
			row.RequestedAt, row.UpdatedAt, row.LastError, row.SafeMetadata, order{row.PublicReference},
			row.PaymentReference,
		}
	}
	return httpx.JSON(w, http.StatusOK, refunds)
}

func readReason(f *httpx.Fields) string {
	return strings.TrimSpace(f.Text("reason", httpx.MaxLength(500), httpx.MinLength(3)))
}

// approve lets a refund go to Paystack. A failed one can be approved again.
func (s *Service) approve(w http.ResponseWriter, r *http.Request, staff identity.Staff) error {
	id, err := httpx.PathID(r, "refundId")
	if err != nil {
		return err
	}
	reason, err := httpx.Body(r, readReason)
	if err != nil {
		return err
	}
	ctx := r.Context()
	approved, err := db.InTx(ctx, s.pool, func(tx pgx.Tx) (none refundsdb.ApproveRefundRow, err error) {
		queries := s.queries.WithTx(tx)
		refund, err := queries.LockRefund(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return none, httpx.NotFound("Refund not found")
		} else if err != nil {
			return none, err
		}
		if refund.State != "REQUESTED" && refund.State != "FAILED" {
			return none, httpx.Conflict("Refund is no longer awaiting approval")
		}
		approved, err := queries.ApproveRefund(ctx, refundsdb.ApproveRefundParams{
			ID: id, StaffID: staff.ID, Reason: reason,
		})
		if err != nil {
			return none, err
		}
		return approved, errors.Join(
			operations.Audit(ctx, tx, staff.Actor, operations.AuditEvent{
				Action: "REFUND_APPROVED", EntityType: "REFUND", EntityID: id, Reason: reason,
				Metadata: map[string]string{
					"orderId": refund.OrderID, "paymentAttemptId": refund.PaymentAttemptID,
					"amountMinor": strconv.FormatInt(refund.AmountMinor, 10), "currency": refund.Currency,
				},
			}),
			operations.Enqueue(ctx, tx, operations.OutboxEvent{
				Type: operations.RefundApproved, AggregateType: "REFUND", AggregateID: id,
				Version: 2 + refund.AttemptCount, Payload: map[string]string{"refundId": id},
			}),
		)
	})
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, approved)
}

// Submit sends an approved refund to Paystack. It is the handler of
// operations.RefundApproved.
func (s *Service) Submit(ctx context.Context, event operations.Event) error {
	id := event.AggregateID
	refund, err := s.queries.LockRefund(ctx, id)
	if err != nil || refund.State != "APPROVED" {
		return err
	}
	// Paystack cannot tell two calls for one refund apart. So look first
	// whether an earlier try, or a person, already paid the buyer back.
	found, err := s.find(ctx, refund)
	if err != nil {
		return err
	}
	key := "dashchecker-refund-" + id
	began, err := s.queries.BeginRefund(ctx, refundsdb.BeginRefundParams{
		ID: id, SubmissionKey: key, LeaseSeconds: submitLease.Seconds(),
	})
	if err != nil || began != 1 {
		return err
	}
	if found.ID == "" || found.Status == "failed" {
		found, err = s.paystack.Refund(ctx, refund.PaymentReference, refund.Currency, key, refund.AmountMinor)
	}
	switch {
	case err == nil:
		return s.settle(ctx, id, found, "")
	case paystack.Refused(err):
		s.logger.Warn("refund refused", "refund", id, "error", err.Error())
		return s.settle(ctx, id, paystack.Refund{Status: "failed"}, err.Error())
	}
	// Never sent again by itself. CheckRefunds finds out what happened.
	s.logger.Warn("refund not confirmed", "refund", id, "error", err.Error())
	return s.settle(ctx, id, paystack.Refund{Status: "pending"}, err.Error())
}

// find returns the refund of a payment at Paystack, if there is one. A failed
// one counts only when there is no other.
func (s *Service) find(ctx context.Context, refund refundsdb.LockRefundRow) (found paystack.Refund, err error) {
	names := []string{refund.TransactionID, refund.PaymentReference}
	about := names[0]
	if about == "" {
		about = names[1]
	}
	refunds, err := s.paystack.Refunds(ctx, about)
	if err != nil && !paystack.Unknown(err) {
		return found, err
	}
	for _, other := range refunds {
		same := other.Of(names...) && other.ID != "" &&
			other.Amount != nil && *other.Amount == refund.AmountMinor && other.Currency == refund.Currency
		if same && (found.ID == "" || found.Status == "failed") {
			found = other
		}
	}
	return found, nil
}

// settle brings a refund up to date with what Paystack says.
func (s *Service) settle(ctx context.Context, id string, found paystack.Refund, problem string) error {
	_, err := db.InTx(ctx, s.pool, func(tx pgx.Tx) (none struct{}, err error) {
		queries := s.queries.WithTx(tx)
		refund, err := queries.LockRefund(ctx, id)
		if err != nil || !slices.Contains([]string{"SUBMITTING", "SUBMITTED", "PENDING"}, refund.State) {
			return none, err // Old news.
		}
		change := refundsdb.SetRefundParams{ID: id, State: "PENDING"}
		if found.ID != "" {
			change.ProviderReference = &found.ID
		}
		if problem != "" {
			problem = strings.ToValidUTF8(problem[:min(len(problem), 1000)], "")
			change.LastError = &problem
		}
		switch found.Status {
		case "processed", "success":
			change.State = "SUCCESS"
			if refund.Reason == unfulfillable {
				err = queries.CloseOrder(ctx, refund.OrderID)
			}
		case "failed":
			change.State = "FAILED"
		}
		if found.Status == "failed" || found.Status == "needs-attention" {
			err = operations.Enqueue(ctx, tx, operations.OutboxEvent{
				Type: operations.RefundNeedsAttention, AggregateType: "REFUND", AggregateID: id,
				Version: refund.AttemptCount, Payload: operations.AlertDetails{Reference: refund.PublicReference},
			})
		}
		return none, errors.Join(err, queries.SetRefund(ctx, change))
	})
	return err
}

// CheckRefunds asks Paystack about refunds that are not finished.
func (s *Service) CheckRefunds(ctx context.Context) error {
	var failed error
	for range maxInOneTurn {
		claimed, err := s.queries.ClaimRefundToCheck(ctx)
		if errors.Is(err, pgx.ErrNoRows) {
			return failed
		} else if err != nil {
			return errors.Join(failed, err)
		}
		// One refund that keeps failing must not stop the others.
		if err := s.check(context.WithoutCancel(ctx), claimed.ID, claimed.IsOld); err != nil {
			failed = errors.Join(failed, fmt.Errorf("refund %s: %w", claimed.ID, err))
		}
	}
	return failed
}

func (s *Service) check(ctx context.Context, id string, isOld bool) error {
	refund, err := s.queries.LockRefund(ctx, id)
	if err != nil {
		return err
	}
	var found paystack.Refund
	if refund.ProviderReference != nil {
		found, err = s.paystack.GetRefund(ctx, *refund.ProviderReference)
	} else {
		found, err = s.find(ctx, refund)
	}
	switch {
	case err != nil:
		return err
	case found.ID != "":
		return s.settle(ctx, id, found, "")
	case isOld:
		// It never arrived. An administrator can approve it again.
		return s.settle(ctx, id, paystack.Refund{Status: "failed"}, "Paystack has no record of this refund")
	}
	return nil
}
