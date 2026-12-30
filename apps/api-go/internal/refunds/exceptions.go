package refunds

import (
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/divquan/doraf/apps/api-go/internal/identity"
	"github.com/divquan/doraf/apps/api-go/internal/operations"
	"github.com/divquan/doraf/apps/api-go/internal/platform/db"
	"github.com/divquan/doraf/apps/api-go/internal/platform/httpx"
	"github.com/divquan/doraf/apps/api-go/internal/refunds/refundsdb"
)

type product struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

type payment struct {
	Reference     string  `json:"providerReference"`
	TransactionID *string `json:"providerTransactionId"`
}

// exception is a paid order that got no vouchers.
type exception struct {
	ID              string    `json:"id"`
	PublicReference string    `json:"publicReference"`
	Quantity        int32     `json:"quantity"`
	Currency        string    `json:"currency"`
	RetailTotal     string    `json:"retailTotalMinor"`
	CreatedAt       time.Time `json:"createdAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
	Product         product   `json:"product"`
	PaymentAttempts []payment `json:"paymentAttempts"`
}

func (s *Service) listExceptions(w http.ResponseWriter, r *http.Request, _ identity.Staff) error {
	rows, err := s.queries.ListExceptions(r.Context())
	if err != nil {
		return err
	}
	exceptions := make([]exception, len(rows))
	for index, row := range rows {
		exceptions[index] = exception{
			row.ID, row.PublicReference, row.Quantity, row.Currency, row.RetailTotalMinor, row.CreatedAt, row.UpdatedAt,
			product{row.Code, row.Name}, []payment{{row.ProviderReference, row.ProviderTransactionID}},
		}
	}
	return httpx.JSON(w, http.StatusOK, exceptions)
}

// refundException asks for the money of such an order to be paid back. The
// refund still needs approval, like any other.
func (s *Service) refundException(w http.ResponseWriter, r *http.Request, staff identity.Staff) error {
	id, err := httpx.PathID(r, "orderId")
	if err != nil {
		return err
	}
	reason, err := httpx.Body(r, readReason)
	if err != nil {
		return err
	}
	ctx := r.Context()
	created, err := db.InTx(ctx, s.pool, func(tx pgx.Tx) (none refundsdb.CreateRefundRow, err error) {
		queries := s.queries.WithTx(tx)
		order, err := queries.LockOrder(ctx, id)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return none, err
		}
		if order.FulfillmentState != "EXCEPTION" {
			return none, httpx.Conflict("Order is not awaiting fulfillment resolution")
		}
		if order.AcceptedPaymentAttemptID == nil {
			return none, httpx.Conflict("Accepted payment is missing")
		}
		created, err := queries.CreateRefund(ctx, refundsdb.CreateRefundParams{
			PaymentAttemptID: *order.AcceptedPaymentAttemptID, OrderID: id, AmountMinor: order.RetailTotalMinor,
			Currency: order.Currency, Reason: unfulfillable, ResolutionReason: reason,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return none, httpx.Conflict("A refund was already requested for this order")
		} else if err != nil {
			return none, err
		}
		return created, operations.Audit(ctx, tx, staff.Actor, operations.AuditEvent{
			Action: "REFUND_REQUESTED", EntityType: "REFUND", EntityID: created.ID, Reason: reason,
			Metadata: map[string]string{"orderId": id, "amountMinor": created.AmountMinor},
		})
	})
	if err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, created)
}
