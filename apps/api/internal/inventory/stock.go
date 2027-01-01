package inventory

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/divquan/doraf/apps/api/internal/inventory/inventorydb"
	"github.com/divquan/doraf/apps/api/internal/platform/db"
)

// ErrShort means that there is not enough stock.
var ErrShort = errors.New("not enough vouchers in stock")

// Take locks vouchers that the transaction will reserve or sell for an agent.
// Which ones depends on the agent, because of test batches. When other
// buyers are taking what is left, and could still give it back, the transaction
// tries again.
func Take(ctx context.Context, tx pgx.Tx, productID, agentID string, quantity int32) ([]string, error) {
	queries := inventorydb.New(tx)
	vouchers, err := queries.LockVouchersToSell(ctx, inventorydb.LockVouchersToSellParams{
		ProductID: productID, AgentID: agentID, Quantity: quantity,
	})
	if err != nil || len(vouchers) == int(quantity) {
		return vouchers, err
	}
	available, err := queries.CountAvailable(ctx, inventorydb.CountAvailableParams{ProductID: productID, AgentID: agentID})
	switch {
	case err != nil:
		return nil, err
	case available >= int64(quantity):
		return nil, db.ErrBusy
	}
	return nil, ErrShort
}

// Reservation holds vouchers while a buyer pays.
type Reservation struct {
	ID        string
	OrderID   string
	AttemptID string
	ProductID string
	For       time.Duration
	Vouchers  []string // from Take
}

func Reserve(ctx context.Context, q db.Querier, r Reservation) error {
	queries := inventorydb.New(q)
	err := queries.CreateReservation(ctx, inventorydb.CreateReservationParams{
		ID: r.ID, OrderID: r.OrderID, PaymentAttemptID: r.AttemptID, ProductID: r.ProductID,
		Seconds: r.For.Seconds(),
	})
	if err != nil {
		return err
	}
	return queries.ReserveVouchers(ctx, inventorydb.ReserveVouchersParams{
		VoucherIds: r.Vouchers, ReservationID: r.ID, PaymentAttemptID: r.AttemptID, OrderID: r.OrderID,
	})
}

// Release puts back what a payment attempt still holds, if anything. Vouchers
// whose batch is off sale become void instead.
func Release(ctx context.Context, q db.Querier, attemptID, event, source string) error {
	return inventorydb.New(q).ReleaseReservation(ctx, inventorydb.ReleaseReservationParams{
		PaymentAttemptID: attemptID, EventType: event, SourceType: source,
	})
}

// Held locks and returns the vouchers that an order holds, if any. The order
// must be locked.
func Held(ctx context.Context, tx pgx.Tx, orderID string) ([]string, error) {
	return inventorydb.New(tx).LockReservedVouchers(ctx, orderID)
}

// Sale gives an order its vouchers for good.
type Sale struct {
	OrderID   string
	AttemptID string
	Vouchers  []string // from Held or Take
	// Fresh means the reservation was gone when the money arrived.
	Fresh bool
}

func Sell(ctx context.Context, tx pgx.Tx, sale Sale) error {
	queries := inventorydb.New(tx)
	event, source := "VOUCHER_SOLD", "PAYMENT_SUCCESS"
	if sale.Fresh {
		event, source = "VOUCHER_LATE_PAYMENT_SOLD", "LATE_PAYMENT_SUCCESS"
	} else if err := queries.ConsumeReservation(ctx, sale.OrderID); err != nil {
		return err
	}
	sold, err := queries.SellVouchers(ctx, inventorydb.SellVouchersParams{
		VoucherIds: sale.Vouchers, OrderID: sale.OrderID, EventType: event, SourceType: source,
		PaymentAttemptID: sale.AttemptID, IsFresh: sale.Fresh,
	})
	if err == nil && sold != int64(len(sale.Vouchers)) {
		err = fmt.Errorf("sold only %d of %d vouchers", sold, len(sale.Vouchers))
	}
	return err
}

// Sold is a voucher that belongs to a buyer. Never log one.
type Sold struct {
	ItemID   string
	Position int32
	Voucher
}

// ForOrder decrypts the vouchers that a buyer paid for.
func (s *Service) ForOrder(ctx context.Context, orderID string) ([]Sold, error) {
	rows, err := s.queries.ListSoldVouchers(ctx, orderID)
	if err != nil {
		return nil, err
	}
	vouchers := make([]Sold, len(rows))
	for index, row := range rows {
		voucher, err := Open(s.keys, Sealed{
			ID: row.ID, ProductID: row.ProductID, BatchID: row.BatchID, CryptoVersion: row.CryptoVersion,
			DataKey: row.EncryptedDataKey,
			Serial:  SealedValue{row.SerialCiphertext, row.SerialNonce, row.SerialAuthTag},
			PIN:     SealedValue{row.PinCiphertext, row.PinNonce, row.PinAuthTag},
		})
		if err != nil {
			return nil, err
		}
		vouchers[index] = Sold{row.ItemID, row.Position, voucher}
	}
	return vouchers, nil
}
