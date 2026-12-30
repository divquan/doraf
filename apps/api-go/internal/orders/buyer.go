package orders

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/divquan/doraf/apps/api-go/internal/orders/ordersdb"
	"github.com/divquan/doraf/apps/api-go/internal/platform/httpx"
)

var orderReference = regexp.MustCompile(`^DRF-[0-9a-fA-F]{24}$`)

func (s *Service) findOrder(ctx context.Context, shop, reference string) (ordersdb.FindOrderRow, error) {
	if !shopIdentifier.MatchString(shop) || !orderReference.MatchString(reference) {
		return ordersdb.FindOrderRow{}, errNoOrder
	}
	order, err := s.queries.FindOrder(ctx, ordersdb.FindOrderParams{Reference: reference, Shop: shop})
	if errors.Is(err, pgx.ErrNoRows) {
		err = errNoOrder
	}
	return order, err
}

type payment struct {
	Reference              string    `json:"reference"`
	State                  string    `json:"state"`
	ProviderStatus         *string   `json:"providerStatus"`
	DisplayText            *string   `json:"displayText"`
	AuthorizationExpiresAt time.Time `json:"authorizationExpiresAt"`
	AccessCode             string    `json:"accessCode,omitzero"` // opens Paystack's checkout
}

func (p *payment) explain(text string) { p.DisplayText = &text }

func describePayment(order ordersdb.FindOrderRow, hasAccess bool) payment {
	result := payment{
		Reference: order.ProviderReference, State: order.AttemptState, ProviderStatus: order.ProviderStatus,
		DisplayText: order.AuthorizationDisplayText, AuthorizationExpiresAt: order.AuthorizationExpiresAt,
	}
	if hasAccess && order.ProviderAccessCode != nil {
		result.AccessCode = *order.ProviderAccessCode
	}
	return result
}

type deliveryCounts struct {
	Total     int      `json:"total"`
	Pending   int      `json:"pending"`
	Delivered int      `json:"delivered"`
	Channels  []string `json:"channels"`
}

func countDeliveries(messages []string) deliveryCounts {
	counts := deliveryCounts{Total: len(messages), Channels: []string{}}
	for _, message := range messages {
		channel, state, _ := strings.Cut(message, ":")
		switch state {
		case "PENDING":
			counts.Pending++
		case "DELIVERED":
			counts.Delivered++
		}
		if !slices.Contains(counts.Channels, channel) {
			counts.Channels = append(counts.Channels, channel)
		}
	}
	return counts
}

func (s *Service) status(w http.ResponseWriter, r *http.Request) error {
	reference := strings.TrimSpace(r.PathValue("orderReference"))
	return s.answerStatus(w, r, http.StatusOK, reference, s.hasAccess(r, reference))
}

func (s *Service) answerStatus(w http.ResponseWriter, r *http.Request, status int, reference string, hasAccess bool) error {
	order, err := s.findOrder(r.Context(), r.PathValue("webSalesId"), reference)
	if err != nil {
		return err
	}
	return httpx.JSON(w, status, struct {
		OrderReference   string         `json:"orderReference"`
		PaymentState     string         `json:"paymentState"`
		FulfillmentState string         `json:"fulfillmentState"`
		Payment          payment        `json:"payment"`
		Delivery         deliveryCounts `json:"delivery"`
	}{
		order.PublicReference, order.PaymentState, order.FulfillmentState,
		describePayment(order, hasAccess), countDeliveries(order.Deliveries),
	})
}

// verify asks Paystack about a payment now, for a buyer who just paid.
func (s *Service) verify(w http.ResponseWriter, r *http.Request) error {
	ctx, reference := r.Context(), strings.TrimSpace(r.PathValue("orderReference"))
	if !s.hasAccess(r, reference) {
		return httpx.Conflict(accessExpired)
	}
	order, err := s.findOrder(ctx, r.PathValue("webSalesId"), reference)
	if err != nil {
		return err
	}
	payment, state := order.ProviderReference, order.AttemptState
	if other := strings.TrimSpace(r.Header.Get("X-Payment-Reference")); other != "" && other != payment {
		payment = other
		state, err = s.queries.GetAttemptState(ctx, ordersdb.GetAttemptStateParams{
			ProviderReference: other, OrderID: order.ID,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoOrder
		} else if err != nil {
			return err
		}
	}
	if state != "SUCCESS" {
		if err := s.ask(context.WithoutCancel(ctx), payment, nil); err != nil {
			return err
		}
	}
	return s.answerStatus(w, r, http.StatusCreated, reference, true)
}

type revealed struct {
	OrderReference string            `json:"orderReference"`
	Product        revealedProduct   `json:"product"`
	Vouchers       []revealedVoucher `json:"vouchers"`
	UsageReminder  string            `json:"usageReminder"`
}

type revealedProduct struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

type revealedVoucher struct {
	Position     int32  `json:"position"`
	SerialNumber string `json:"serialNumber"`
	PIN          string `json:"pin"`
}

// reveal shows the buyer the vouchers they paid for.
func (s *Service) reveal(w http.ResponseWriter, r *http.Request) error {
	ctx, reference := r.Context(), strings.TrimSpace(r.PathValue("orderReference"))
	if !s.hasAccess(r, reference) {
		return httpx.Conflict(accessExpired)
	}
	notReady := httpx.NotFound("Paid order is not ready yet")
	order, err := s.findOrder(ctx, r.PathValue("webSalesId"), reference)
	if errors.Is(err, errNoOrder) {
		return notReady
	} else if err != nil {
		return err
	}
	if order.PaymentState != "PAID" ||
		order.FulfillmentState != "COMPLETE" && order.FulfillmentState != "PARTIALLY_REPLACED" {
		return notReady
	}
	sold, err := s.vouchers.ForOrder(ctx, order.ID)
	if err != nil {
		return err
	}
	if len(sold) != int(order.Quantity) {
		return httpx.Conflict("Voucher allocation is still processing")
	}
	answer := revealed{
		order.PublicReference, revealedProduct{order.ProductCode, order.ProductName}, nil,
		"Each checker supports three checks for one candidate and examination year.",
	}
	for _, voucher := range sold {
		answer.Vouchers = append(answer.Vouchers, revealedVoucher{voucher.Position, voucher.SerialNumber, voucher.PIN})
	}
	return httpx.JSON(w, http.StatusCreated, answer)
}
