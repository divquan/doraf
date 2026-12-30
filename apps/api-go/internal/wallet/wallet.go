// Package wallet owns what agents have earned, and how it is paid out to them.
//
// Every amount is a line in an append-only ledger. A withdrawal puts a hold on
// the money first, and only becomes a line once the agent has been paid.
package wallet

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/divquan/doraf/apps/api-go/internal/agents"
	"github.com/divquan/doraf/apps/api-go/internal/identity"
	"github.com/divquan/doraf/apps/api-go/internal/platform/db"
	"github.com/divquan/doraf/apps/api-go/internal/platform/httpx"
	"github.com/divquan/doraf/apps/api-go/internal/platform/paystack"
	"github.com/divquan/doraf/apps/api-go/internal/wallet/walletdb"
)

type Service struct {
	pool     *pgxpool.Pool
	queries  *walletdb.Queries
	agents   *agents.Service
	paystack *paystack.Client
	logger   *slog.Logger
}

func New(
	pool *pgxpool.Pool, sellers *agents.Service, payouts *paystack.Client, logger *slog.Logger,
) *Service {
	return &Service{pool, walletdb.New(pool), sellers, payouts, logger}
}

func (s *Service) Routes(router *httpx.Router, people *identity.Service) {
	const agent = "/v1/agent-wallet/"
	router.Handle("GET "+agent+"summary", people.Agent(s.summary))
	router.Handle("GET "+agent+"transactions", people.Agent(s.transactions))
	router.Handle("GET "+agent+"withdrawals", people.Agent(s.listForAgent))
	router.Handle("POST "+agent+"withdrawals", people.Agent(s.withdraw))
	router.Handle("GET "+agent+"payout-destination", people.Agent(s.showDestination))
	router.Handle("POST "+agent+"payout-destination", people.Agent(s.saveDestination))
	router.Handle("POST "+agent+"payout-destination/validate", people.Agent(s.validateDestination))

	const staff = "/v1/admin/withdrawals"
	administrator := func(pattern string, handler func(http.ResponseWriter, *http.Request, identity.Staff) error) {
		router.Handle(pattern, people.Staff(handler, identity.Administrator))
	}
	administrator("GET "+staff, s.listForStaff)
	administrator("POST "+staff+"/{withdrawalId}/approve", s.approve)
	administrator("POST "+staff+"/{withdrawalId}/reject", s.reject)
	administrator("POST "+staff+"/{withdrawalId}/mark-paid", s.markPaid)
	administrator("POST "+staff+"/{withdrawalId}/cancel", s.cancel)
	administrator("POST "+staff+"/{withdrawalId}/verify-transfer", s.verifyTransfer)
	administrator("POST "+staff+"/{withdrawalId}/finalize-transfer", s.finishTransfer)
	administrator("GET /v1/admin/agents/{agentId}/wallet", s.summaryForStaff)
	administrator("POST /v1/admin/agents/{agentId}/manual-payouts", s.startManualPayout)
}

// CreditSale gives an agent the profit of a paid order. The database refuses a
// second credit for the same order.
func CreditSale(ctx context.Context, q db.Querier, agentID, orderID, attemptID string, amount int64) error {
	queries := walletdb.New(q)
	if err := queries.OpenWallet(ctx, agentID); err != nil {
		return err
	}
	return queries.CreditSale(ctx, walletdb.CreditSaleParams{
		AgentID: agentID, OrderID: orderID, PaymentAttemptID: attemptID, AmountMinor: amount,
	})
}
