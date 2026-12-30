// Package wallet owns what agents have earned. For now it only adds to it.
package wallet

import (
	"context"

	"github.com/divquan/doraf/apps/api-go/internal/platform/db"
	"github.com/divquan/doraf/apps/api-go/internal/wallet/walletdb"
)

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
