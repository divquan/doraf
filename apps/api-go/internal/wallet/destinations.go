package wallet

import (
	"context"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"

	"github.com/divquan/doraf/apps/api-go/internal/agents"
	"github.com/divquan/doraf/apps/api-go/internal/identity"
	"github.com/divquan/doraf/apps/api-go/internal/platform/db"
	"github.com/divquan/doraf/apps/api-go/internal/platform/httpx"
	"github.com/divquan/doraf/apps/api-go/internal/platform/paystack"
	"github.com/divquan/doraf/apps/api-go/internal/wallet/walletdb"
)

func (s *Service) showDestination(w http.ResponseWriter, r *http.Request, agent identity.Agent) error {
	destination, err := s.queries.GetDestination(r.Context(), agent.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return httpx.JSON(w, http.StatusOK, nil)
	} else if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusOK, destination)
}

// destination is an account that Paystack knows, and the name it gave for it.
type destination struct {
	account paystack.Account
	phone   agents.Phone
	name    string
}

// readDestination reads an account from the request and looks up its owner.
func (s *Service) readDestination(r *http.Request, agent identity.Agent) (found destination, err error) {
	type wanted struct{ network, number string }
	body, err := httpx.Body(r, func(f *httpx.Fields) wanted {
		return wanted{f.OneOf("network", paystack.Networks...), f.Text("accountNumber", httpx.MaxLength(24))}
	})
	if err != nil {
		return found, err
	}
	if agent.Status != identity.Active {
		return found, httpx.Forbidden("Agent account is not active")
	}
	found.phone, err = agents.ProtectPhone(s.keys, body.number)
	if err != nil {
		return found, err
	}
	found.account = paystack.Account{Number: found.phone.Number, Network: body.network}
	found.name, err = s.paystack.AccountName(r.Context(), found.account)
	if paystack.Refused(err) {
		s.logger.Warn("account not found", "error", err.Error())
		return found, httpx.BadRequest("Paystack could not find this Mobile Money account. Check the number and network.")
	}
	return found, unclear(err)
}

// unclear hides from the caller why Paystack gave no answer.
func unclear(err error) error {
	if err == nil {
		return nil
	}
	return httpx.Unavailable("Paystack did not answer. Try again in a moment.", err)
}

func (s *Service) validateDestination(w http.ResponseWriter, r *http.Request, agent identity.Agent) error {
	found, err := s.readDestination(r, agent)
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, map[string]string{
		"network": found.account.Network, "accountNumberMask": found.phone.Mask, "accountName": found.name,
	})
}

func (s *Service) saveDestination(w http.ResponseWriter, r *http.Request, agent identity.Agent) error {
	found, err := s.readDestination(r, agent)
	if err != nil {
		return err
	}
	ctx := r.Context()
	recipient, err := s.paystack.CreateRecipient(ctx, found.account, found.name)
	if err != nil {
		return unclear(err)
	}
	if err := s.replaceDestination(ctx, agent.ID, recipient, found); err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, map[string]string{
		"network": found.account.Network, "accountName": found.name, "phoneMask": found.phone.Mask,
	})
}

func (s *Service) replaceDestination(ctx context.Context, agentID, recipient string, with destination) error {
	_, err := db.InTx(ctx, s.pool, func(tx pgx.Tx) (none struct{}, err error) {
		queries := s.queries.WithTx(tx)
		if err := errors.Join(queries.LockAgent(ctx, agentID), queries.RetireDestinations(ctx, agentID)); err != nil {
			return none, err
		}
		saved, err := queries.SaveDestination(ctx, walletdb.SaveDestinationParams{
			AgentID: agentID, Network: with.account.Network, AccountName: clip(with.name, 120),
			PhoneCiphertext: with.phone.Ciphertext, PhoneFingerprint: with.phone.Fingerprint,
			PhoneMask: with.phone.Mask, RecipientCode: recipient,
		})
		if err == nil && saved != 1 {
			err = httpx.Conflict("Another agent is already paid to this Mobile Money account")
		}
		return none, err
	})
	return err
}

func clip(text string, most int) string {
	characters := []rune(text)
	return string(characters[:min(len(characters), most)])
}
