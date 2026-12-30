package wallet

import (
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/divquan/doraf/apps/api-go/internal/identity"
	"github.com/divquan/doraf/apps/api-go/internal/platform/db"
	"github.com/divquan/doraf/apps/api-go/internal/platform/httpx"
	"github.com/divquan/doraf/apps/api-go/internal/wallet/walletdb"
)

// agentFrom returns the status of the agent in the path.
func (s *Service) agentFrom(r *http.Request) (id, status string, err error) {
	if id, err = httpx.PathID(r, "agentId"); err != nil {
		return "", "", err
	}
	status, err = s.queries.GetAgentStatus(r.Context(), id)
	if errors.Is(err, pgx.ErrNoRows) {
		err = httpx.NotFound("Agent not found")
	}
	return id, status, err
}

func (s *Service) summaryForStaff(w http.ResponseWriter, r *http.Request, _ identity.Staff) error {
	id, _, err := s.agentFrom(r)
	if err != nil {
		return err
	}
	return s.showBalance(w, r, id)
}

type directPayout struct{ amount, destination, reason string }

func readDirectPayout(f *httpx.Fields) directPayout {
	return directPayout{
		f.Formatted("netAmountMinor", httpx.Matches(digits)),
		strings.TrimSpace(f.Text("destination", httpx.NotBlank(), httpx.Length(3, 120))),
		strings.TrimSpace(f.Text("reason", httpx.NotBlank(), httpx.Length(3, 500))),
	}
}

// startManualPayout lets an administrator pay an agent without a request, a
// code, or Paystack: in cash, for example, or when Paystack cannot reach the
// registered number. It holds the money first. After paying, the administrator
// records it with markPaid, or gives the money back with cancel.
func (s *Service) startManualPayout(w http.ResponseWriter, r *http.Request, staff identity.Staff) error {
	agentID, status, err := s.agentFrom(r)
	if err != nil {
		return err
	}
	body, err := httpx.Body(r, readDirectPayout)
	if err != nil {
		return err
	}
	amount, err := payable(body.amount)
	if err != nil {
		return err
	}
	if status != identity.Active {
		return httpx.Conflict("This agent is suspended. Restore the agent first.")
	}
	ctx := r.Context()
	made, err := db.InTx(ctx, s.pool, func(tx pgx.Tx) (none walletdb.GetWithdrawalRow, err error) {
		queries := s.queries.WithTx(tx)
		walletID, err := lockFunds(ctx, queries, agentID, amount)
		if err != nil {
			return none, err
		}
		// This also stops a double click from paying twice.
		if open, err := queries.HasOpenManualPayout(ctx, agentID); err != nil {
			return none, err
		} else if open {
			return none, httpx.Conflict("Another manual payout to this agent is still open. Confirm or cancel it first.")
		}
		id, err := queries.CreateManualPayout(ctx, walletdb.CreateManualPayoutParams{
			AgentID: agentID, WalletAccountID: walletID, Destination: body.destination,
			Net: amount, Fee: fee, StaffID: staff.ID, Reason: body.reason,
		})
		if err != nil {
			return none, err
		}
		if err := queries.CreateHold(ctx, id); err != nil {
			return none, err
		}
		payout := walletdb.LockWithdrawalRow{ID: id, AgentID: agentID, NetAmountMinor: amount, FeeAmountMinor: fee}
		err = audit(ctx, tx, staff, payout, "MANUAL_PAYOUT_STARTED", body.reason,
			map[string]string{"payoutMethod": byHand, "destination": body.destination})
		if err != nil {
			return none, err
		}
		return queries.GetWithdrawal(ctx, id)
	})
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, made)
}
