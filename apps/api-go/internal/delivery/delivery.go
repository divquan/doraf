// Package delivery sends paid vouchers to buyers.
package delivery

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/divquan/doraf/apps/api-go/internal/contacts"
	"github.com/divquan/doraf/apps/api-go/internal/delivery/deliverydb"
	"github.com/divquan/doraf/apps/api-go/internal/inventory"
	"github.com/divquan/doraf/apps/api-go/internal/operations"
	"github.com/divquan/doraf/apps/api-go/internal/platform/config"
	"github.com/divquan/doraf/apps/api-go/internal/platform/db"
	"github.com/divquan/doraf/apps/api-go/internal/platform/hubtel"
	"github.com/divquan/doraf/apps/api-go/internal/platform/loops"
	"github.com/divquan/doraf/apps/api-go/internal/platform/provider"
)

// retries is when to try again after a refusal: 1, 5, and 15 minutes after the
// first attempt.
var retries = []time.Duration{time.Minute, 4 * time.Minute, 10 * time.Minute}

type Service struct {
	pool     *pgxpool.Pool
	queries  *deliverydb.Queries
	vouchers *inventory.Service
	sms      *hubtel.Client // nil when not configured, like email
	email    *loops.Client
	logger   *slog.Logger
	settings config.Config
}

func New(
	pool *pgxpool.Pool, vouchers *inventory.Service, sms *hubtel.Client, email *loops.Client,
	logger *slog.Logger, settings config.Config,
) *Service {
	return &Service{pool, deliverydb.New(pool), vouchers, sms, email, logger, settings}
}

type payload struct {
	MessageID string `json:"deliveryMessageId"`
}

// Request queues the messages of an order that was just paid. The transaction
// that sells the vouchers calls it, so neither happens without the other.
func Request(ctx context.Context, tx pgx.Tx, events db.Querier, orderID string) error {
	messages, err := deliverydb.New(tx).CreateMessages(ctx, orderID)
	if err != nil {
		return err
	}
	for _, id := range messages {
		err := operations.Enqueue(ctx, events, operations.OutboxEvent{
			Type: operations.DeliveryRequested, AggregateType: "DELIVERY_MESSAGE", AggregateID: id,
			Version: 1, Payload: payload{id},
		})
		if err != nil {
			return err
		}
	}
	return nil
}

type attempt struct {
	id, reference string
	number        int
	message       deliverydb.LockMessageRow
}

// Handle sends one message. A buyer can get the same message twice only when
// the process dies between sending it and saving that. Losing it would be
// worse.
func (s *Service) Handle(ctx context.Context, event operations.Event) error {
	var request payload
	if err := json.Unmarshal(event.Payload, &request); err != nil {
		return err
	}
	current, err := s.start(ctx, request.MessageID)
	if err != nil || current == nil {
		return err
	}
	// Nothing has been sent when this fails, so the attempt stays open and the
	// worker calls again.
	send, order, err := s.prepare(ctx, *current)
	if err != nil {
		return err
	}
	providerID, failure := send(ctx)
	return s.finish(ctx, *current, order, providerID, failure)
}

// start returns nil when there is nothing left to send.
func (s *Service) start(ctx context.Context, messageID string) (*attempt, error) {
	return db.InTx(ctx, s.pool, func(tx pgx.Tx) (*attempt, error) {
		queries := s.queries.WithTx(tx)
		message, err := queries.LockMessage(ctx, messageID)
		if err != nil || message.State != "PENDING" {
			return nil, err
		}
		if message.WaitSeconds > 0 {
			return nil, operations.Later(message.WaitSeconds * float64(time.Second))
		}
		name := "hubtel"
		if message.Channel == "EMAIL" {
			name = "loops"
		}
		if !s.configured(message.Channel) {
			name = "development"
		}
		row, err := queries.StartAttempt(ctx, deliverydb.StartAttemptParams{MessageID: messageID, Provider: name})
		return &attempt{row.ID, row.StableClientReference, int(row.AttemptNumber), message}, err
	})
}

func (s *Service) configured(channel string) bool {
	return channel == "SMS" && s.sms != nil || channel == "EMAIL" && s.email != nil
}

type sender func(context.Context) (providerID string, err error)

func (s *Service) prepare(ctx context.Context, current attempt) (sender, deliverydb.GetOrderRow, error) {
	message := current.message
	order, err := s.queries.GetOrder(ctx, message.OrderID)
	if err != nil {
		return nil, order, err
	}
	if !s.configured(message.Channel) {
		return func(context.Context) (string, error) {
			if s.settings.Production {
				return "", provider.Refuse(message.Channel, 0, "not configured")
			}
			s.logger.Info("development delivery", "channel", message.Channel,
				"to", message.DestinationMask, "reference", current.reference)
			return "", nil
		}, order, nil
	}
	vouchers, err := s.vouchers.ForOrder(ctx, message.OrderID)
	if err != nil {
		return nil, order, err
	}
	if len(vouchers) != int(order.Quantity) {
		return nil, order, fmt.Errorf("order %s has %d of %d vouchers", order.PublicReference, len(vouchers), order.Quantity)
	}
	kind := contacts.DeliveryPhone
	if message.Channel == "EMAIL" {
		kind = contacts.DeliveryEmail
	}
	to, err := contacts.Read(s.settings.Keys, kind, message.DestinationCiphertext)
	if err != nil {
		return nil, order, err
	}
	if message.Channel == "EMAIL" {
		return s.byEmail(current, order, vouchers, to), order, nil
	}
	for _, voucher := range vouchers {
		if message.OrderItemID != nil && voucher.ItemID == *message.OrderItemID {
			text := fmt.Sprintf(
				"Dashchecker %s %d/%d: Serial %s PIN %s. Order %s. Valid for 3 checks, locks to candidate/year.",
				order.ProductCode, voucher.Position, order.Quantity, voucher.SerialNumber, voucher.PIN,
				order.PublicReference)
			return func(ctx context.Context) (string, error) {
				return s.sms.Send(ctx, to, text, current.reference)
			}, order, nil
		}
	}
	return nil, order, errors.New("the message has no voucher")
}

func (s *Service) byEmail(
	current attempt, order deliverydb.GetOrderRow, vouchers []inventory.Sold, to string,
) sender {
	type voucher struct {
		Position     int32  `json:"position"`
		SerialNumber string `json:"serialNumber"`
		PIN          string `json:"pin"`
	}
	list := make([]voucher, len(vouchers))
	for index, sold := range vouchers {
		list[index] = voucher{sold.Position, sold.SerialNumber, sold.PIN}
	}
	variables := struct {
		OrderReference    string    `json:"orderReference"`
		ProductCode       string    `json:"productCode"`
		ProductName       string    `json:"productName"`
		Quantity          int32     `json:"quantity"`
		Vouchers          []voucher `json:"vouchers"`
		DeliveryReference string    `json:"deliveryReference"`
	}{order.PublicReference, order.ProductCode, order.ProductName, order.Quantity, list, current.reference}
	return func(ctx context.Context) (string, error) {
		return s.email.Send(ctx, s.settings.Loops.TransactionalID, to, current.reference, variables)
	}
}

// finish saves what happened. A message that may have gone out is never sent
// again.
func (s *Service) finish(
	ctx context.Context, current attempt, order deliverydb.GetOrderRow, providerID string, failure error,
) error {
	result := deliverydb.FinishAttemptParams{
		AttemptID: current.id, AttemptState: "SUBMITTED", MessageState: "SUBMITTED",
	}
	var again error
	if providerID != "" {
		result.ProviderMessageReference = &providerID
	}
	if failure != nil {
		known, isKnown := errors.AsType[*provider.Error](failure)
		kind := "AMBIGUOUS"
		result.AttemptState, result.MessageState = "UNKNOWN", "UNKNOWN"
		if isKnown && known.Refused {
			kind = "DEFINITIVE"
			result.AttemptState, result.MessageState = "FAILED", "FAILED"
			if current.number <= len(retries) {
				wait := retries[current.number-1]
				seconds := wait.Seconds()
				result.MessageState, result.RetrySeconds = "PENDING", &seconds
				again = operations.Later(wait)
			}
		}
		result.FailureClassification = &kind
		s.logger.Warn("delivery failed", "message", current.message.ID, "attempt", current.number,
			"result", result.MessageState, "error", failure.Error())
	}
	_, err := db.InTx(ctx, s.pool, func(tx pgx.Tx) (none struct{}, err error) {
		if err := s.queries.WithTx(tx).FinishAttempt(ctx, result); err != nil || failure == nil || again != nil {
			return none, err
		}
		return none, operations.Enqueue(ctx, tx, operations.OutboxEvent{
			Type: operations.DeliveryFailed, AggregateType: "DELIVERY_MESSAGE", AggregateID: current.message.ID,
			Version: 1, Payload: operations.AlertDetails{Reference: order.PublicReference},
		})
	})
	if err != nil {
		return err
	}
	return again
}
