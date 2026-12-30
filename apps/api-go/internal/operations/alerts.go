package operations

import (
	"context"
	"encoding/json/v2"
	"log/slog"
	"sync"
	"time"

	"github.com/divquan/doraf/apps/api-go/internal/platform/config"
	"github.com/divquan/doraf/apps/api-go/internal/platform/loops"
)

// quiet is how long one kind of problem sends no more email, so that an outage
// does not fill the owner's inbox.
const quiet = 15 * time.Minute

// Problems says what each alert is about.
var Problems = map[string]string{
	RefundApprovalRequired: "A buyer paid twice for one order. Approve the refund of the second payment.",
	PaidWithoutStock:       "A buyer paid, but there were not enough vouchers left. Refund the order.",
	PaymentMismatch:        "Paystack reports a payment with another amount or currency than the order. Nothing was sold. Check it in Paystack.",
	DeliveryFailed:         "A message with vouchers failed or may not have arrived. The buyer can still see them on the order page.",
	RefundNeedsAttention:   "Paystack did not complete a refund. Check it in Paystack, then approve it again if the buyer still has no money.",
	TransferMismatch:       "Paystack reports a withdrawal with another amount or currency than was approved. Check it in Paystack.",
	TransferPaidLate:       "Paystack paid a withdrawal after saying that it had failed. The agent's wallet may now be negative.",
	RecordsWrong:           "The daily check found records that do not agree. See the dashboard.",
	WorkFailed:             "Background work failed ten times and has stopped. The logs say why.",
}

// AlertDetails is the payload of an alert.
type AlertDetails struct {
	Reference string `json:"reference"` // what to search for; never a secret
}

// Alerts tells the owner about problems. The logs always have them all.
type Alerts struct {
	logger   *slog.Logger
	email    *loops.Client
	settings *config.Alerts // nil when only the logs are wanted
	mutex    sync.Mutex
	sent     map[string]time.Time
	now      func() time.Time
}

func NewAlerts(logger *slog.Logger, email *loops.Client, settings *config.Alerts) *Alerts {
	return &Alerts{logger: logger, email: email, settings: settings, sent: map[string]time.Time{}, now: time.Now}
}

// Handle is the Handler for every kind in Problems.
func (a *Alerts) Handle(ctx context.Context, event Event) error {
	var details AlertDetails
	if err := json.Unmarshal(event.Payload, &details); err != nil {
		return err
	}
	problem := Problems[event.Type]
	a.logger.Error("alert", "problem", problem, "reference", details.Reference,
		"kind", event.Type, "id", event.AggregateID)
	if a.settings == nil {
		return nil
	}
	a.mutex.Lock()
	defer a.mutex.Unlock()
	if last, ok := a.sent[event.Type]; ok && a.now().Sub(last) < quiet {
		return nil
	}
	_, err := a.email.Send(ctx, a.settings.TransactionalID, a.settings.Email, "alert-"+event.ID,
		map[string]string{"problem": problem, "reference": details.Reference})
	if err == nil {
		a.sent[event.Type] = a.now()
	}
	return err
}
