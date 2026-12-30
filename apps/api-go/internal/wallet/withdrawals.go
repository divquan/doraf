package wallet

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/divquan/doraf/apps/api-go/internal/identity"
	"github.com/divquan/doraf/apps/api-go/internal/operations"
	"github.com/divquan/doraf/apps/api-go/internal/platform/db"
	"github.com/divquan/doraf/apps/api-go/internal/platform/httpx"
	"github.com/divquan/doraf/apps/api-go/internal/platform/paystack"
	"github.com/divquan/doraf/apps/api-go/internal/wallet/walletdb"
)

// In pesewas.
const (
	fee   = 100
	least = 1_000
	most  = 5_000_000
)

var digits = regexp.MustCompile(`^\d+$`)

type wanted struct{ amount, token string }

func readWanted(f *httpx.Fields) wanted {
	amount := f.Formatted("netAmountMinor", httpx.Matches(digits))
	f.OneOf("network", paystack.Networks...) // The saved account says which.
	return wanted{amount, f.Text("withdrawalToken", httpx.Length(43, 43))}
}

// withdraw puts a hold on the money. An administrator decides what follows.
func (s *Service) withdraw(w http.ResponseWriter, r *http.Request, agent identity.Agent) error {
	body, err := httpx.Body(r, readWanted)
	if err != nil {
		return err
	}
	amount, err := payable(body.amount)
	if err != nil {
		return err
	}
	if agent.Status != identity.Active {
		return httpx.Forbidden("This agent cannot request a withdrawal")
	}
	ctx := r.Context()
	made, err := db.InTx(ctx, s.pool, func(tx pgx.Tx) (none walletdb.CreateWithdrawalRow, err error) {
		queries := s.queries.WithTx(tx)
		if err := s.agents.UseWithdrawalToken(ctx, tx, agent.ID, body.token); err != nil {
			return none, err
		}
		walletID, err := lockFunds(ctx, queries, agent.ID, amount)
		if err != nil {
			return none, err
		}
		to, err := queries.GetDestination(ctx, agent.ID)
		if errors.Is(err, pgx.ErrNoRows) {
			return none, httpx.BadRequest(
				"A validated Mobile Money payout destination must be set up before requesting a withdrawal")
		} else if err != nil {
			return none, err
		}
		mask := to.PhoneMask
		if to.AccountName != "" {
			mask = to.AccountName + " (" + mask + ")"
		}
		made, err := queries.CreateWithdrawal(ctx, walletdb.CreateWithdrawalParams{
			AgentID: agent.ID, WalletAccountID: walletID, TransferRecipientID: to.ID,
			DestinationMask: mask, Network: to.Network, Net: amount, Fee: fee,
		})
		if err != nil {
			return none, err
		}
		return made, queries.CreateHold(ctx, made.ID)
	})
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, made)
}

// payable reads an amount that may be paid out.
func payable(text string) (int64, error) {
	amount, err := strconv.ParseInt(text, 10, 64)
	if err != nil || amount < least || amount > most {
		return 0, httpx.BadRequest("Withdrawal amount must be between GHS 10.00 and GHS 50,000.00")
	}
	return amount, nil
}

// lockFunds makes sure that the wallet can pay an amount and the fee. Nobody
// else can hold money of this wallet until the transaction ends.
func lockFunds(ctx context.Context, queries *walletdb.Queries, agentID string, amount int64) (walletID string, err error) {
	walletID, err = queries.LockWallet(ctx, agentID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", httpx.Conflict("No withdrawable balance is available")
	} else if err != nil {
		return "", err
	}
	balance, err := queries.GetBalance(ctx, agentID)
	if err == nil && balance.Ledger-balance.Held < amount+fee {
		err = httpx.Conflict("Insufficient withdrawable balance")
	}
	return walletID, err
}

// change lets an administrator act on one withdrawal, and answers with it.
func (s *Service) change(
	w http.ResponseWriter, r *http.Request, work func(context.Context, pgx.Tx, walletdb.LockWithdrawalRow) error,
) error {
	id, err := httpx.PathID(r, "withdrawalId")
	if err != nil {
		return err
	}
	ctx := r.Context()
	after, err := db.InTx(ctx, s.pool, func(tx pgx.Tx) (none walletdb.GetWithdrawalRow, err error) {
		queries := s.queries.WithTx(tx)
		withdrawal, err := queries.LockWithdrawal(ctx, id)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return none, err
		}
		if err := work(ctx, tx, withdrawal); err != nil {
			return none, err
		}
		return queries.GetWithdrawal(ctx, id)
	})
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, after)
}

func audit(ctx context.Context, tx pgx.Tx, staff identity.Staff, withdrawal walletdb.LockWithdrawalRow,
	action, reason string, metadata map[string]string,
) error {
	metadata["agentId"] = withdrawal.AgentID
	metadata["netAmountMinor"] = strconv.FormatInt(withdrawal.NetAmountMinor, 10)
	metadata["feeAmountMinor"] = strconv.FormatInt(withdrawal.FeeAmountMinor, 10)
	return operations.Audit(ctx, tx, staff.Actor, operations.AuditEvent{
		Action: action, EntityType: "WITHDRAWAL", EntityID: withdrawal.ID, Reason: reason, Metadata: metadata,
	})
}

const (
	byPaystack = "PAYSTACK"
	byHand     = "MANUAL"
)

type decision struct {
	reason string
	method string
}

func readDecision(f *httpx.Fields) decision {
	read := decision{f.Text("reason", httpx.Length(3, 500)), byPaystack}
	method := f.OptionalText("payoutMethod", httpx.Check("must be one of the following values: PAYSTACK, MANUAL",
		func(value string) bool { return value == byPaystack || value == byHand }))
	if method != nil && *method != "" {
		read.method = *method
	}
	return read
}

func (s *Service) approve(w http.ResponseWriter, r *http.Request, staff identity.Staff) error {
	return s.decide(w, r, staff, true)
}

func (s *Service) reject(w http.ResponseWriter, r *http.Request, staff identity.Staff) error {
	return s.decide(w, r, staff, false)
}

func (s *Service) decide(w http.ResponseWriter, r *http.Request, staff identity.Staff, approve bool) error {
	body, err := httpx.Body(r, readDecision)
	if err != nil {
		return err
	}
	return s.change(w, r, func(ctx context.Context, tx pgx.Tx, withdrawal walletdb.LockWithdrawalRow) error {
		if withdrawal.State != "REQUESTED" {
			return httpx.Conflict("Withdrawal is no longer awaiting a decision")
		}
		queries := s.queries.WithTx(tx)
		state, action := "REJECTED", "WITHDRAWAL_REJECTED"
		if approve {
			eligible, err := s.eligible(ctx, tx, withdrawal.AgentID)
			switch {
			case err != nil:
				return err
			case !eligible:
				state, action = "CANCELLED", "WITHDRAWAL_CANCELLED"
			case body.method == byHand:
				state, action = "AWAITING_MANUAL_PAYMENT", "WITHDRAWAL_APPROVED"
			default:
				state, action = "APPROVED", "WITHDRAWAL_APPROVED"
			}
		}
		err := errors.Join(
			queries.DecideWithdrawal(ctx, walletdb.DecideWithdrawalParams{
				ID: withdrawal.ID, State: state, PayoutMethod: body.method, StaffID: staff.ID, Reason: body.reason,
			}),
			audit(ctx, tx, staff, withdrawal, action, body.reason, map[string]string{"payoutMethod": body.method}),
		)
		switch {
		case err != nil:
			return err
		case state == "REJECTED", state == "CANCELLED":
			return queries.ReleaseHold(ctx, withdrawal.ID)
		case state == "APPROVED":
			return operations.Enqueue(ctx, tx, operations.OutboxEvent{
				Type: operations.WithdrawalApproved, AggregateType: "WITHDRAWAL", AggregateID: withdrawal.ID, Version: 1,
				Payload: map[string]string{"withdrawalId": withdrawal.ID},
			})
		}
		return nil
	})
}

// eligible reports whether the wallet still covers every hold on it.
func (s *Service) eligible(ctx context.Context, tx pgx.Tx, agentID string) (bool, error) {
	queries := s.queries.WithTx(tx)
	if _, err := queries.LockWallet(ctx, agentID); err != nil {
		return false, err
	}
	status, err := queries.GetAgentStatus(ctx, agentID)
	if err != nil {
		return false, err
	}
	balance, err := queries.GetBalance(ctx, agentID)
	return status == identity.Active && balance.Ledger >= balance.Held, err
}

type manualPayout struct {
	reference, amount string
	reason            *string
}

func readManualPayout(f *httpx.Fields) manualPayout {
	return manualPayout{
		f.Text("reference", httpx.Check("Transaction reference must contain a non-whitespace character",
			func(value string) bool { return strings.TrimSpace(value) != "" }), httpx.Length(3, 200)),
		f.Formatted("confirmedNetAmountMinor",
			httpx.Check("Confirmed amount must be a whole number of pesewas", digits.MatchString)),
		f.OptionalText("reason", httpx.MaxLength(500)),
	}
}

var errNoWithdrawal = httpx.Conflict("Withdrawal was not found")

// markPaid records that an administrator paid the agent by hand.
func (s *Service) markPaid(w http.ResponseWriter, r *http.Request, staff identity.Staff) error {
	body, err := httpx.Body(r, readManualPayout)
	if err != nil {
		return err
	}
	reference := strings.TrimSpace(body.reference)
	if len([]rune(reference)) < 3 {
		return httpx.BadRequest("Manual payout reference must contain at least 3 non-whitespace characters")
	}
	reason := trimmed(body.reason)
	err = s.change(w, r, func(ctx context.Context, tx pgx.Tx, withdrawal walletdb.LockWithdrawalRow) error {
		switch {
		case withdrawal.ID == "":
			return errNoWithdrawal
		case withdrawal.State == "SUCCESS" && withdrawal.ManualPaidAt != nil:
			return nil
		case withdrawal.State != "AWAITING_MANUAL_PAYMENT":
			return httpx.Conflict("Withdrawal is not awaiting a manual payout")
		case strings.TrimLeft(body.amount, "0") != strconv.FormatInt(withdrawal.NetAmountMinor, 10):
			return httpx.BadRequest("Confirmed amount does not match the approved payout")
		}
		because := "Manual payout confirmed"
		if reason != nil {
			because = *reason
		}
		queries := s.queries.WithTx(tx)
		return errors.Join(
			queries.DebitPayout(ctx, withdrawal.ID),
			queries.ConsumeHold(ctx, withdrawal.ID),
			audit(ctx, tx, staff, withdrawal, "WITHDRAWAL_MANUAL_PAID", because,
				map[string]string{"payoutMethod": byHand, "reference": reference}),
			queries.RecordManualPayout(ctx, walletdb.RecordManualPayoutParams{
				ID: withdrawal.ID, StaffID: staff.ID, Reference: reference, Reason: reason,
			}),
		)
	})
	if db.Violates(err, "withdrawal_manual_reference_key") {
		return httpx.Conflict("This manual payout reference has already been recorded")
	}
	return err
}

func (s *Service) cancel(w http.ResponseWriter, r *http.Request, staff identity.Staff) error {
	given, err := httpx.Body(r, func(f *httpx.Fields) *string {
		return f.OptionalText("reason", httpx.Length(3, 500))
	})
	if err != nil {
		return err
	}
	reason := "Cancelled before manual payout"
	if text := trimmed(given); text != nil {
		reason = *text
	}
	return s.change(w, r, func(ctx context.Context, tx pgx.Tx, withdrawal walletdb.LockWithdrawalRow) error {
		switch withdrawal.State {
		case "":
			return errNoWithdrawal
		case "CANCELLED":
			return nil
		case "AWAITING_MANUAL_PAYMENT":
		default:
			return httpx.Conflict("Withdrawal is not awaiting a manual payout")
		}
		queries := s.queries.WithTx(tx)
		return errors.Join(
			queries.SetState(ctx, walletdb.SetStateParams{ID: withdrawal.ID, State: "CANCELLED", Reason: &reason}),
			queries.ReleaseHold(ctx, withdrawal.ID),
			audit(ctx, tx, staff, withdrawal, "WITHDRAWAL_CANCELLED", reason, map[string]string{"payoutMethod": byHand}),
		)
	})
}

// trimmed returns nil when nothing is left.
func trimmed(text *string) *string {
	if text == nil {
		return nil
	}
	result := strings.TrimSpace(*text)
	if result == "" {
		return nil
	}
	return &result
}
