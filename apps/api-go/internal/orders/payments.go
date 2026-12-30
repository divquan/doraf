package orders

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/divquan/doraf/apps/api-go/internal/contacts"
	"github.com/divquan/doraf/apps/api-go/internal/delivery"
	"github.com/divquan/doraf/apps/api-go/internal/inventory"
	"github.com/divquan/doraf/apps/api-go/internal/operations"
	"github.com/divquan/doraf/apps/api-go/internal/orders/ordersdb"
	"github.com/divquan/doraf/apps/api-go/internal/platform/db"
	"github.com/divquan/doraf/apps/api-go/internal/platform/httpx"
	"github.com/divquan/doraf/apps/api-go/internal/platform/paystack"
	"github.com/divquan/doraf/apps/api-go/internal/platform/provider"
	"github.com/divquan/doraf/apps/api-go/internal/wallet"
)

const (
	// Another process may take over a payment after these. They are longer than
	// a call to Paystack can take.
	startLease  = 30 * time.Second
	verifyLease = time.Minute

	askAgain = time.Minute
	// A payment can still arrive this long after its time was up, so the
	// vouchers stay reserved.
	grace = 5 * time.Minute
	// After that Paystack is asked less often.
	askLater     = 15 * time.Minute
	askMismatch  = time.Hour
	maxInOneTurn = 200
)

// startable is a payment that this process alone may open at Paystack.
type startable struct {
	reference string
	email     string
	currency  string
	amount    int64
}

// start opens a payment at Paystack and saves the outcome. It returns an error
// only when the outcome could not be saved.
func (s *Service) start(ctx context.Context, payment startable) error {
	code, err := s.paystack.Initialize(ctx, payment.reference, payment.email, payment.currency, payment.amount)
	if err == nil {
		text := "Continue securely in the Paystack checkout window."
		return s.queries.OpenAttempt(ctx, ordersdb.OpenAttemptParams{
			ProviderReference: payment.reference, ProviderAccessCode: &code, AuthorizationDisplayText: &text,
		})
	}
	s.logger.Warn("payment not opened", "payment", payment.reference, "error", err.Error())
	if failure, ok := errors.AsType[*provider.Error](err); ok && failure.Refused {
		return s.inPayment(ctx, payment.reference, func(tx pgx.Tx, attempt ordersdb.LockAttemptRow) error {
			if attempt.State != "CREATED" {
				return nil
			}
			return s.close(ctx, tx, attempt, "FAILED", "INITIATION_REJECTED",
				"PAYMENT_INITIALIZATION_REJECTED", "PAYMENT_INITIALIZATION")
		})
	}
	text := "We could not confirm whether Paystack sent a payment prompt. " +
		"Do not submit again while we verify this payment."
	return s.queries.PostponeAttempt(ctx, ordersdb.PostponeAttemptParams{
		ProviderReference: payment.reference, Status: "INITIATION_UNCONFIRMED", DisplayText: &text,
		DelaySeconds: askAgain.Seconds(), FromStates: []string{"CREATED"},
	})
}

func (s *Service) inPayment(
	ctx context.Context, reference string, work func(pgx.Tx, ordersdb.LockAttemptRow) error,
) error {
	_, err := db.InTx(ctx, s.pool, func(tx pgx.Tx) (none struct{}, err error) {
		attempt, err := s.queries.WithTx(tx).LockAttempt(ctx, reference)
		if err != nil {
			return none, err
		}
		return none, work(tx, attempt)
	})
	return err
}

// StartWaiting opens payments that a crash or an unclear answer left behind.
func (s *Service) StartWaiting(ctx context.Context) error {
	for range maxInOneTurn {
		row, err := s.queries.ClaimAttemptToStart(ctx, startLease.Seconds())
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		} else if err != nil {
			return err
		}
		email, err := contacts.Read(s.settings.Keys, contacts.PaymentEmail, row.SyntheticEmailCiphertext)
		if err != nil {
			return fmt.Errorf("payment %s: %w", row.ProviderReference, err)
		}
		err = s.start(context.WithoutCancel(ctx),
			startable{row.ProviderReference, email, row.Currency, row.ExpectedAmountMinor})
		if err != nil {
			return fmt.Errorf("payment %s: %w", row.ProviderReference, err)
		}
	}
	return nil
}

// VerifyWaiting asks Paystack about payments that nobody told us about.
func (s *Service) VerifyWaiting(ctx context.Context) error {
	var failed error
	for range maxInOneTurn {
		reference, err := s.queries.ClaimAttemptToVerify(ctx, verifyLease.Seconds())
		if errors.Is(err, pgx.ErrNoRows) {
			return failed
		} else if err != nil {
			return errors.Join(failed, err)
		}
		// One payment that keeps failing must not stop the others.
		if err := s.ask(context.WithoutCancel(ctx), reference, nil); err != nil {
			failed = errors.Join(failed, fmt.Errorf("payment %s: %w", reference, err))
		}
	}
	return failed
}

// ask verifies a payment at Paystack and applies the answer. webhook is the
// one that caused it, if any.
func (s *Service) ask(ctx context.Context, reference string, webhook *string) error {
	found, err := s.paystack.Verify(ctx, reference)
	if err != nil {
		return errors.Join(
			httpx.Unavailable("The payment could not be checked. Try again in a moment.", err),
			s.queries.PostponeAttempt(ctx, ordersdb.PostponeAttemptParams{
				ProviderReference: reference, Status: "VERIFICATION_UNCONFIRMED",
				DelaySeconds: askAgain.Seconds(),
				FromStates:   []string{"PENDING_AUTHORIZATION", "VERIFYING", "RECONCILING"},
			}))
	}
	return s.apply(ctx, reference, found, webhook)
}

// apply brings a payment up to date with what Paystack says. Doing it again,
// or in another order, changes nothing.
func (s *Service) apply(ctx context.Context, reference string, found paystack.Transaction, webhook *string) error {
	return s.inPayment(ctx, reference, func(tx pgx.Tx, attempt ordersdb.LockAttemptRow) error {
		result := "PROCESSED"
		var err error
		switch found.Status {
		case "success":
			if found.Amount == nil || *found.Amount != attempt.ExpectedAmountMinor || found.Currency != attempt.Currency {
				result = "INVESTIGATION"
				err = s.investigate(ctx, tx, attempt)
			} else {
				err = s.accept(ctx, tx, attempt, found.ID)
			}
		case "failed", "abandoned":
			if isOpen(attempt.State) {
				state := "FAILED"
				if found.Status == "abandoned" {
					state = "ABANDONED"
				}
				err = s.close(ctx, tx, attempt, state, found.Status, "PAYMENT_RESERVATION_RELEASED", "PAYMENT_FAILURE")
			}
		default:
			err = s.wait(ctx, tx, attempt, found.Status)
		}
		if err != nil || webhook == nil {
			return err
		}
		return s.queries.WithTx(tx).FinishWebhook(ctx, ordersdb.FinishWebhookParams{
			ID: *webhook, ProcessingState: result,
		})
	})
}

func isOpen(state string) bool {
	return state != "SUCCESS" && state != "FAILED" && state != "ABANDONED"
}

// close ends a payment without money, and puts its vouchers back.
func (s *Service) close(
	ctx context.Context, tx pgx.Tx, attempt ordersdb.LockAttemptRow, state, status, event, source string,
) error {
	err := s.queries.WithTx(tx).SetAttempt(ctx, ordersdb.SetAttemptParams{
		ID: attempt.ID, State: state, ProviderStatus: &status,
	})
	if err != nil {
		return err
	}
	return inventory.Release(ctx, tx, attempt.ID, event, source)
}

// wait handles a payment that is not finished at Paystack either.
func (s *Service) wait(ctx context.Context, tx pgx.Tx, attempt ordersdb.LockAttemptRow, status string) error {
	starting := attempt.State == "CREATED" ||
		attempt.ProviderStatus != nil && *attempt.ProviderStatus == "INITIATION_UNCONFIRMED"
	if !isOpen(attempt.State) || starting {
		return nil
	}
	next := attempt.AuthorizationExpiresAt
	graceEnds := next.Add(grace)
	switch {
	case attempt.Now.Before(next):
	case attempt.Now.Before(graceEnds):
		next = graceEnds
	default:
		next = attempt.Now.Add(askLater)
		err := inventory.Release(ctx, tx, attempt.ID, "PAYMENT_RECONCILIATION_GRACE_EXPIRED", "PAYMENT_RECONCILIATION")
		if err != nil {
			return err
		}
	}
	return s.queries.WithTx(tx).SetAttempt(ctx, ordersdb.SetAttemptParams{
		ID: attempt.ID, State: "RECONCILING", ProviderStatus: &status, NextReconciliationAt: &next,
	})
}

// investigate stops a payment of the wrong amount. A person has to decide, so
// nothing is sold or refunded.
func (s *Service) investigate(ctx context.Context, tx pgx.Tx, attempt ordersdb.LockAttemptRow) error {
	if isOpen(attempt.State) {
		status, next := "success", attempt.Now.Add(askMismatch)
		err := s.queries.WithTx(tx).SetAttempt(ctx, ordersdb.SetAttemptParams{
			ID: attempt.ID, State: "VERIFYING", ProviderStatus: &status, NextReconciliationAt: &next,
		})
		if err != nil {
			return err
		}
	}
	return operations.Enqueue(ctx, tx, operations.OutboxEvent{
		Type: operations.PaymentMismatch, AggregateType: "PAYMENT_ATTEMPT", AggregateID: attempt.ID, Version: 1,
		Payload: operations.AlertDetails{Reference: attempt.ProviderReference},
	})
}

// accept turns a payment into vouchers for the buyer, profit for the agent, and
// messages, all at once. Even a payment that was given up can still succeed.
func (s *Service) accept(ctx context.Context, tx pgx.Tx, attempt ordersdb.LockAttemptRow, transactionID string) error {
	if attempt.State == "SUCCESS" {
		return nil
	}
	order, err := s.queries.WithTx(tx).LockOrder(ctx, attempt.OrderID)
	if err != nil {
		return err
	}
	classification, status := "ACCEPTED", "success"
	if order.AcceptedPaymentAttemptID != nil {
		classification = "EXCESS"
	}
	batch := db.NewBatch(tx)
	queries := ordersdb.New(batch)
	err = queries.SetAttempt(ctx, ordersdb.SetAttemptParams{
		ID: attempt.ID, State: "SUCCESS", ProviderStatus: &status, Classification: &classification,
		TransactionID: some(clip(transactionID, 120)),
	})
	if err != nil {
		return err
	}
	if classification == "EXCESS" {
		err = refundExcess(ctx, batch, attempt, order.PublicReference, transactionID)
	} else {
		err = s.fulfill(ctx, tx, batch, attempt, order)
	}
	if err != nil {
		return err
	}
	return batch.Send(ctx)
}

// refundExcess asks for the second payment of an order to be paid back.
func refundExcess(
	ctx context.Context, batch *db.Batch, attempt ordersdb.LockAttemptRow, orderReference, transactionID string,
) error {
	metadata, err := json.Marshal(map[string]string{
		"providerReference": attempt.ProviderReference, "providerTransactionId": transactionID,
	}, json.Deterministic(true))
	if err != nil {
		return err
	}
	refundID := uuid.NewV4().String()
	return errors.Join(
		inventory.Release(ctx, batch, attempt.ID, "PAYMENT_RESERVATION_RELEASED", "EXCESS_PAYMENT"),
		ordersdb.New(batch).CreateExcessRefund(ctx, ordersdb.CreateExcessRefundParams{
			ID: refundID, PaymentAttemptID: attempt.ID, OrderID: attempt.OrderID,
			AmountMinor: attempt.ExpectedAmountMinor, SafeMetadata: metadata,
		}),
		operations.Enqueue(ctx, batch, operations.OutboxEvent{
			Type: operations.RefundApprovalRequired, AggregateType: "REFUND", AggregateID: refundID, Version: 1,
			Payload: operations.AlertDetails{Reference: orderReference},
		}),
	)
}

func (s *Service) fulfill(
	ctx context.Context, tx pgx.Tx, batch *db.Batch, attempt ordersdb.LockAttemptRow, order ordersdb.LockOrderRow,
) error {
	queries := ordersdb.New(batch)
	// These may belong to a later payment of the same order, which this one
	// makes unnecessary.
	vouchers, err := inventory.Held(ctx, tx, order.ID)
	if err != nil {
		return err
	}
	fresh := len(vouchers) == 0
	if fresh {
		vouchers, err = s.take(ctx, tx, order.ProductID, order.Quantity)
	}
	if errors.Is(err, inventory.ErrShort) {
		return errors.Join(
			queries.PayOrder(ctx, ordersdb.PayOrderParams{
				ID: order.ID, AttemptID: attempt.ID, FulfillmentState: "EXCEPTION",
			}),
			operations.Enqueue(ctx, batch, operations.OutboxEvent{
				Type: operations.PaidWithoutStock, AggregateType: "ORDER", AggregateID: order.ID, Version: 1,
				Payload: operations.AlertDetails{Reference: order.PublicReference},
			}),
		)
	} else if err != nil {
		return err
	}
	err = inventory.Sell(ctx, tx, inventory.Sale{
		OrderID: order.ID, AttemptID: attempt.ID, Vouchers: vouchers, Fresh: fresh,
	})
	if err != nil {
		return err
	}
	return errors.Join(
		queries.CompleteItems(ctx, order.ID),
		queries.PayOrder(ctx, ordersdb.PayOrderParams{
			ID: order.ID, AttemptID: attempt.ID, FulfillmentState: "COMPLETE",
		}),
		wallet.CreditSale(ctx, batch, order.AgentID, order.ID, attempt.ID, order.AgentProfitTotalMinor),
		delivery.Request(ctx, tx, batch, order.ID),
	)
}

// webhook is where Paystack reports what happened to a payment or a payout. An
// error makes Paystack send it again.
func (s *Service) webhook(w http.ResponseWriter, r *http.Request) error {
	body, err := httpx.RawBody(r)
	if err != nil {
		return err
	}
	if !s.paystack.Signed(body, r.Header.Get("X-Paystack-Signature")) {
		return httpx.Unauthorized("Invalid Paystack signature")
	}
	event, err := paystack.ReadEvent(body)
	if err != nil {
		return httpx.ErrNotJSON
	}
	if err := s.hear(context.WithoutCancel(r.Context()), body, event); err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusOK, map[string]bool{"accepted": true})
}

func (s *Service) hear(ctx context.Context, body []byte, event paystack.Event) error {
	about := event.Transaction
	if strings.HasPrefix(event.Type, "transfer.") {
		return s.payouts.Hear(ctx, about.Reference)
	}
	metadata, err := json.Marshal(map[string]string{"providerStatus": about.Status})
	if err != nil {
		return err
	}
	fingerprint := sha256.Sum256(body)
	saved, err := s.queries.SaveWebhook(ctx, ordersdb.SaveWebhookParams{
		Identity: hex.EncodeToString(fingerprint[:]), Fingerprint: fingerprint[:],
		EventType: clip(event.Type, 100), ProviderReference: some(clip(about.Reference, 80)),
		TransactionID: some(clip(about.ID, 120)), AmountMinor: about.Amount,
		Currency: some(clip(about.Currency, 3)), Metadata: metadata,
	})
	if err != nil || saved.ProcessingState != "RECEIVED" {
		return err
	}
	failed := about.Status == "failed" || about.Status == "abandoned"
	switch {
	case saved.PaymentAttemptID != nil && event.Type == "charge.success":
		// Paystack recommends asking before giving anything away.
		return s.ask(ctx, about.Reference, &saved.ID)
	case saved.PaymentAttemptID != nil && failed:
		return s.apply(ctx, about.Reference, about, &saved.ID)
	}
	return s.queries.FinishWebhook(ctx, ordersdb.FinishWebhookParams{ID: saved.ID, ProcessingState: "IGNORED"})
}

func clip(text string, most int) string {
	characters := []rune(text)
	return string(characters[:min(len(characters), most)])
}

// some returns nil for an empty text.
func some(text string) *string {
	if text == "" {
		return nil
	}
	return &text
}
