// Package orders owns what buyers order and how they pay for it.
package orders

import (
	"github.com/jackc/pgx/v5/pgxpool"
	"log/slog"

	"github.com/divquan/doraf/apps/api-go/internal/identity"
	"github.com/divquan/doraf/apps/api-go/internal/inventory"
	"github.com/divquan/doraf/apps/api-go/internal/orders/ordersdb"
	"github.com/divquan/doraf/apps/api-go/internal/platform/config"
	"github.com/divquan/doraf/apps/api-go/internal/platform/httpx"
	"github.com/divquan/doraf/apps/api-go/internal/platform/paystack"
	"github.com/divquan/doraf/apps/api-go/internal/wallet"
)

type Service struct {
	pool     *pgxpool.Pool
	queries  *ordersdb.Queries
	vouchers *inventory.Service
	payouts  *wallet.Service
	paystack *paystack.Client
	logger   *slog.Logger
	settings config.Config
}

func New(
	pool *pgxpool.Pool, vouchers *inventory.Service, payouts *wallet.Service, payments *paystack.Client,
	logger *slog.Logger, settings config.Config,
) *Service {
	return &Service{pool, ordersdb.New(pool), vouchers, payouts, payments, logger, settings}
}

func (s *Service) Routes(router *httpx.Router, people *identity.Service) {
	const shop = "/v1/sales-channels/web/{webSalesId}/orders"
	router.Handle("POST "+shop, s.checkout)
	router.Handle("GET "+shop+"/{orderReference}", s.status)
	router.Handle("POST "+shop+"/{orderReference}/retry", s.retry)
	router.Handle("POST "+shop+"/{orderReference}/verify", s.verify)
	router.Handle("POST "+shop+"/{orderReference}/reveal", s.reveal)
	router.Handle("POST /v1/payments/paystack/webhook", s.webhook)
	s.staffRoutes(router, people)
}
