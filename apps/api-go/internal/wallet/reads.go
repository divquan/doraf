package wallet

import (
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/divquan/doraf/apps/api-go/internal/identity"
	"github.com/divquan/doraf/apps/api-go/internal/platform/httpx"
	"github.com/divquan/doraf/apps/api-go/internal/wallet/walletdb"
)

func (s *Service) summary(w http.ResponseWriter, r *http.Request, agent identity.Agent) error {
	return s.showBalance(w, r, agent.ID)
}

func (s *Service) showBalance(w http.ResponseWriter, r *http.Request, agentID string) error {
	balance, err := s.queries.GetBalance(r.Context(), agentID)
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusOK, struct {
		Ledger       int64  `json:"ledgerBalanceMinor,string"`
		Held         int64  `json:"activeHoldsMinor,string"`
		Withdrawable int64  `json:"withdrawableMinor,string"`
		Currency     string `json:"currency"`
		IsNegative   bool   `json:"isNegative"`
		Debt         int64  `json:"negativeBalanceMinor,string"`
	}{
		balance.Ledger, balance.Held, max(0, balance.Ledger-balance.Held), "GHS",
		balance.Ledger < 0, max(0, -balance.Ledger),
	})
}

var entryTypes = map[string]string{
	"SALE_CREDIT":                "Sale profit credit",
	"SALE_REVERSAL_DEBIT":        "Sale payment reversal",
	"PAYOUT_DEBIT":               "Withdrawal payout",
	"PAYOUT_FEE_DEBIT":           "Withdrawal fee",
	"PAYOUT_COMPENSATION_CREDIT": "Returned withdrawal funds",
	"ADJUSTMENT_CREDIT":          "Account credit adjustment",
	"ADJUSTMENT_DEBIT":           "Account debit adjustment",
}

type entry struct {
	ID             string    `json:"id"`
	Type           string    `json:"type"`
	Amount         string    `json:"amountMinor"`
	Currency       string    `json:"currency"`
	Description    string    `json:"description"`
	CreatedAt      time.Time `json:"createdAt"`
	OrderReference string    `json:"orderReference,omitzero"`
}

func (s *Service) transactions(w http.ResponseWriter, r *http.Request, agent identity.Agent) error {
	var only *string
	if wanted := r.URL.Query().Get("type"); wanted != "" {
		if entryTypes[wanted] == "" {
			return httpx.BadRequest("type must be one of the following values: " + strings.Join(typeNames(), ", "))
		}
		only = &wanted
	}
	total, err := s.queries.CountEntries(r.Context(), walletdb.CountEntriesParams{AgentID: agent.ID, Type: only})
	if err != nil {
		return err
	}
	page := httpx.PageOf(r, total)
	rows, err := s.queries.ListEntries(r.Context(), walletdb.ListEntriesParams{
		AgentID: agent.ID, Type: only, Size: int32(page.Limit), Skip: page.Skip(),
	})
	if err != nil {
		return err
	}
	var items []entry
	for _, row := range rows {
		item := entry{
			ID: row.ID, Type: row.Type, Amount: row.AmountMinor, Currency: row.Currency,
			Description: entryTypes[row.Type], CreatedAt: row.CreatedAt,
		}
		if row.PublicReference != nil {
			item.OrderReference = "Order " + *row.PublicReference
			if strings.HasPrefix(row.Type, "SALE_") {
				item.Description += " (" + item.OrderReference + ")"
			}
		}
		items = append(items, item)
	}
	return httpx.JSON(w, http.StatusOK, struct {
		Items      []entry    `json:"items"`
		Pagination httpx.Page `json:"pagination"`
	}{items, page})
}

func typeNames() (names []string) {
	for name := range entryTypes {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

func (s *Service) listForAgent(w http.ResponseWriter, r *http.Request, agent identity.Agent) error {
	withdrawals, err := s.queries.ListAgentWithdrawals(r.Context(), agent.ID)
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusOK, withdrawals)
}

type staffView struct {
	ID                string           `json:"id"`
	State             string           `json:"state"`
	PayoutMethod      string           `json:"payoutMethod"`
	NetAmount         string           `json:"netAmountMinor"`
	FeeAmount         string           `json:"feeAmountMinor"`
	HoldAmount        string           `json:"holdAmountMinor"`
	DestinationMask   string           `json:"destinationMask"`
	Network           string           `json:"network"`
	RequestedAt       time.Time        `json:"requestedAt"`
	DecisionReason    *string          `json:"decisionReason"`
	ManualPaidAt      *time.Time       `json:"manualPaidAt"`
	ManualReference   *string          `json:"manualReference"`
	Agent             staffViewOfAgent `json:"agent"`
	ManualPaidByName  *string          `json:"manualPaidByName"`
	TransferStatus    *string          `json:"transferStatus"`
	TransferUpdatedAt *time.Time       `json:"transferUpdatedAt"`
}

type staffViewOfAgent struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	PhoneMask string `json:"phoneMask"`
	Status    string `json:"status"`
}

func (s *Service) listForStaff(w http.ResponseWriter, r *http.Request, _ identity.Staff) error {
	rows, err := s.queries.ListWithdrawals(r.Context())
	if err != nil {
		return err
	}
	views := make([]staffView, len(rows))
	for index, row := range rows {
		views[index] = staffView{
			row.ID, row.State, row.PayoutMethod, row.NetAmountMinor, row.FeeAmountMinor, row.HoldAmountMinor,
			row.DestinationMask, row.Network, row.RequestedAt, row.DecisionReason, row.ManualPaidAt,
			row.ManualReference,
			staffViewOfAgent{row.AgentID, row.AgentName, row.AgentPhoneMask, row.AgentStatus},
			row.ManualPaidByName, row.TransferStatus, row.TransferUpdatedAt,
		}
	}
	return httpx.JSON(w, http.StatusOK, views)
}
