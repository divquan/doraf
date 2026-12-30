package wallet

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/divquan/doraf/apps/api-go/internal/identity"
	"github.com/divquan/doraf/apps/api-go/internal/operations"
	"github.com/divquan/doraf/apps/api-go/internal/platform/db"
	"github.com/divquan/doraf/apps/api-go/internal/platform/httpx"
	"github.com/divquan/doraf/apps/api-go/internal/platform/paystack"
	"github.com/divquan/doraf/apps/api-go/internal/wallet/walletdb"
)

const (
	// Paystack asks to wait this long before the same transfer is sent again.
	checkAfter   = 10 * time.Minute
	maxInOneTurn = 200

	// Our own words for a transfer that Paystack has not confirmed.
	submitting = "submitting"
	unknown    = "unknown"
	mismatch   = "mismatch"
)

// notPaid is every way Paystack says that no money left. An abandoned one
// waited too long for its code.
var notPaid = []string{"failed", "abandoned", "rejected", "blocked"}

// inProgress is every state in which Paystack may have the transfer.
var inProgress = []string{"SUBMITTED", "PENDING", "AWAITING_MERCHANT_OTP"}

// Submit pays an approved withdrawal through Paystack. It is the handler of
// operations.WithdrawalApproved.
func (s *Service) Submit(ctx context.Context, event operations.Event) error {
	id := event.AggregateID
	ready, err := db.InTx(ctx, s.pool, func(tx pgx.Tx) (bool, error) {
		queries := s.queries.WithTx(tx)
		withdrawal, err := queries.LockWithdrawal(ctx, id)
		if err != nil || withdrawal.State != "APPROVED" {
			return false, err
		}
		stop := func(state, reason string) (bool, error) {
			return false, errors.Join(
				queries.SetState(ctx, walletdb.SetStateParams{ID: id, State: state, Reason: &reason}),
				queries.ReleaseHold(ctx, id),
			)
		}
		eligible, err := s.eligible(ctx, tx, withdrawal.AgentID)
		if err != nil {
			return false, err
		} else if !eligible {
			return stop("CANCELLED", "Wallet eligibility changed before transfer")
		}
		recipient, err := queries.GetRecipientCode(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return stop("FAILED", "The withdrawal has no payout destination")
		} else if err != nil {
			return false, err
		}
		// From here on Paystack may have it, whatever happens to this process.
		return true, errors.Join(
			queries.CreateTransfer(ctx, walletdb.CreateTransferParams{
				WithdrawalID: id, ProviderReference: "dashchecker_wd_" + strings.ReplaceAll(id, "-", ""),
				RecipientCode: recipient,
			}),
			queries.SetState(ctx, walletdb.SetStateParams{ID: id, State: "SUBMITTED"}),
		)
	})
	if err != nil || !ready {
		return err
	}
	return s.send(ctx, id, false)
}

// send starts a transfer at Paystack and saves the outcome. again says that an
// earlier try may have arrived.
func (s *Service) send(ctx context.Context, id string, again bool) error {
	transfer, err := s.queries.GetTransfer(ctx, id)
	if err != nil {
		return err
	}
	found, err := s.paystack.StartTransfer(ctx, transfer.ProviderReference, transfer.RecipientCode,
		"Dashchecker withdrawal "+id, transfer.NetAmountMinor)
	if err != nil {
		s.logger.Warn("transfer not confirmed", "withdrawal", id, "again", again, "error", err.Error())
		refused := paystack.Refused(err)
		if refused && again {
			// It may be refused only because the first try did arrive.
			found, err = s.paystack.VerifyTransfer(ctx, transfer.ProviderReference)
			refused = paystack.Unknown(err)
		}
		if err != nil && refused {
			found.Status = "failed"
		} else if err != nil {
			found.Status = unknown
		}
	}
	return s.settle(ctx, id, found)
}

// settle brings a withdrawal up to date with what Paystack says. Doing it
// again, or in another order, changes nothing.
func (s *Service) settle(ctx context.Context, id string, found paystack.Transfer) error {
	_, err := db.InTx(ctx, s.pool, func(tx pgx.Tx) (none struct{}, err error) {
		queries := s.queries.WithTx(tx)
		withdrawal, err := queries.LockWithdrawal(ctx, id)
		if err != nil {
			return none, err
		}
		set := func(state, reason string) error {
			params := walletdb.SetStateParams{ID: id, State: state}
			if reason != "" {
				params.Reason = &reason
			}
			return queries.SetState(ctx, params)
		}
		open := slices.Contains(inProgress, withdrawal.State)
		status := found.Status
		switch {
		case status == "success" && (open || withdrawal.State == "FAILED"):
			if found.Amount == nil || *found.Amount != withdrawal.NetAmountMinor || found.Currency != withdrawal.Currency {
				status = mismatch
				err = s.alert(ctx, tx, operations.TransferMismatch, id)
				break
			}
			reason := ""
			if !open {
				// The hold is gone, and the agent may have spent the money again.
				reason = "Paystack paid this after reporting that it failed"
				err = s.alert(ctx, tx, operations.TransferPaidLate, id)
			}
			err = errors.Join(err, queries.DebitPayout(ctx, id), queries.ConsumeHold(ctx, id), set("SUCCESS", reason))
		case status == "reversed" && withdrawal.State == "SUCCESS":
			err = errors.Join(queries.CreditReturnedPayout(ctx, id),
				set("REVERSED", "Paystack returned the transferred funds"))
		case status == "reversed" && open:
			err = errors.Join(queries.ReleaseHold(ctx, id), set("REVERSED", "Paystack returned the transferred funds"))
		case slices.Contains(notPaid, status) && open:
			err = errors.Join(queries.ReleaseHold(ctx, id), set("FAILED", "Paystack could not complete the transfer"))
		case status == "otp" && open:
			err = set("AWAITING_MERCHANT_OTP", "")
		case open:
			err = set("PENDING", "")
		default:
			return none, nil // Old news.
		}
		if err != nil {
			return none, err
		}
		params := walletdb.SetTransferParams{WithdrawalID: id, ProviderStatus: clip(status, 40)}
		if found.Code != "" {
			params.TransferCode = &found.Code
		}
		return none, queries.SetTransfer(ctx, params)
	})
	return err
}

func (s *Service) alert(ctx context.Context, tx pgx.Tx, kind, id string) error {
	return operations.Enqueue(ctx, tx, operations.OutboxEvent{
		Type: kind, AggregateType: "WITHDRAWAL", AggregateID: id, Version: 1,
		Payload: operations.AlertDetails{Reference: "withdrawal " + id},
	})
}

// CheckTransfers asks Paystack about transfers that nobody told us about, and
// sends those again that never arrived.
func (s *Service) CheckTransfers(ctx context.Context) error {
	var failed error
	for range maxInOneTurn {
		id, err := s.queries.ClaimTransferToCheck(ctx, checkAfter.Seconds())
		if errors.Is(err, pgx.ErrNoRows) {
			return failed
		} else if err != nil {
			return errors.Join(failed, err)
		}
		// One transfer that keeps failing must not stop the others.
		if err := s.check(context.WithoutCancel(ctx), id); err != nil {
			failed = errors.Join(failed, fmt.Errorf("withdrawal %s: %w", id, err))
		}
	}
	return failed
}

func (s *Service) check(ctx context.Context, id string) error {
	transfer, err := s.queries.GetTransfer(ctx, id)
	if err != nil {
		return err
	}
	found, err := s.paystack.VerifyTransfer(ctx, transfer.ProviderReference)
	if err == nil {
		return s.settle(ctx, id, found)
	}
	neverConfirmed := transfer.ProviderStatus == submitting || transfer.ProviderStatus == unknown
	if paystack.Unknown(err) && neverConfirmed {
		return s.send(ctx, id, true)
	}
	return err
}

// Hear handles a webhook about a transfer. It only takes from it which one to
// ask about.
func (s *Service) Hear(ctx context.Context, reference string) error {
	if reference == "" {
		return httpx.BadRequest("Transfer reference is required")
	}
	id, err := s.queries.FindTransfer(ctx, reference)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // Not ours.
	} else if err != nil {
		return err
	}
	found, err := s.paystack.VerifyTransfer(ctx, reference)
	if err != nil {
		return unclear(err) // Paystack sends the webhook again.
	}
	return s.settle(ctx, id, found)
}

type transferView struct {
	Reference string  `json:"reference"`
	Status    string  `json:"status"`
	Code      *string `json:"transferCode"`
	Amount    *int64  `json:"amountMinor,string"`
	Currency  *string `json:"currency"`
}

func (s *Service) showTransfer(w http.ResponseWriter, found paystack.Transfer) error {
	return httpx.JSON(w, http.StatusCreated, transferView{
		found.Reference, found.Status, some(found.Code), found.Amount, some(found.Currency),
	})
}

// some returns nil for an empty text.
func some(text string) *string {
	if text == "" {
		return nil
	}
	return &text
}

// verifyTransfer asks Paystack about a transfer now.
func (s *Service) verifyTransfer(w http.ResponseWriter, r *http.Request, _ identity.Staff) error {
	id, err := httpx.PathID(r, "withdrawalId")
	if err != nil {
		return err
	}
	ctx := context.WithoutCancel(r.Context())
	transfer, err := s.queries.GetTransfer(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return httpx.Conflict("Transfer has not been submitted")
	} else if err != nil {
		return err
	}
	found, err := s.paystack.VerifyTransfer(ctx, transfer.ProviderReference)
	if paystack.Unknown(err) {
		return httpx.Conflict("Paystack does not know this transfer yet. It is sent again by itself after ten minutes.")
	} else if err != nil {
		return unclear(err)
	}
	if err := s.settle(ctx, id, found); err != nil {
		return err
	}
	return s.showTransfer(w, found)
}

var sixDigits = regexp.MustCompile(`^\d{6}$`)

// finishTransfer passes on the code that Paystack sent to the business owner.
func (s *Service) finishTransfer(w http.ResponseWriter, r *http.Request, _ identity.Staff) error {
	id, err := httpx.PathID(r, "withdrawalId")
	if err != nil {
		return err
	}
	otp, err := httpx.Body(r, func(f *httpx.Fields) string { return f.Formatted("otp", httpx.Matches(sixDigits)) })
	if err != nil {
		return err
	}
	ctx := context.WithoutCancel(r.Context())
	transfer, err := s.queries.GetTransfer(ctx, id)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if transfer.State != "AWAITING_MERCHANT_OTP" || transfer.TransferCode == nil {
		return httpx.Conflict("Transfer is not awaiting merchant OTP")
	}
	found, err := s.paystack.FinishTransfer(ctx, transfer.ProviderReference, *transfer.TransferCode, otp)
	if err != nil {
		s.logger.Warn("transfer code not accepted", "withdrawal", id, "error", err.Error())
		if !paystack.Refused(err) {
			return unclear(err)
		}
		// A wrong code can end the transfer.
		if found, err := s.paystack.VerifyTransfer(ctx, transfer.ProviderReference); err == nil {
			if err := s.settle(ctx, id, found); err != nil {
				return err
			}
		}
		return httpx.BadRequest("Paystack did not accept this code")
	}
	if err := s.settle(ctx, id, found); err != nil {
		return err
	}
	return s.showTransfer(w, found)
}
