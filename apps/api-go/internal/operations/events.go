package operations

import "context"

// The kinds of work that a transaction can ask for.
const (
	// A message with vouchers must go out.
	DeliveryRequested = "DELIVERY_MESSAGE_REQUESTED"

	// An administrator let money go out.
	WithdrawalApproved = "WITHDRAWAL_SUBMISSION_REQUIRED"
	RefundApproved     = "REFUND_SUBMISSION_REQUIRED"

	// A price that was set in advance starts now.
	PolicyDue   = "PRODUCT_PRICING_POLICY_ACTIVATION_DUE"
	OverrideDue = "AGENT_PRICING_OVERRIDE_ACTIVATION_DUE"

	// These tell the owner that a person has to step in.
	RefundApprovalRequired = "REFUND_APPROVAL_REQUIRED"
	PaidWithoutStock       = "PAID_ORDER_INVENTORY_EXCEPTION"
	PaymentMismatch        = "PAYMENT_MISMATCH"
	DeliveryFailed         = "DELIVERY_FAILED"
	WorkFailed             = "OUTBOX_EVENT_FAILED"
	RefundNeedsAttention   = "REFUND_NEEDS_ATTENTION"
	TransferMismatch       = "TRANSFER_MISMATCH"
	TransferPaidLate       = "TRANSFER_PAID_LATE"
	RecordsWrong           = "INVARIANT_DISCREPANCY"
)

// Recorded events need no work. The audit trail or the price itself already
// says what happened.
var Recorded = []string{
	"PRODUCT_PRICING_POLICY_CREATED",
	"AGENT_PRICING_OVERRIDE_CREATED",
	"AGENT_PRICING_OVERRIDE_CLOSED",
	"AGENT_RETAIL_PRICE_SET",
	"AGENT_RETAIL_PRICE_CLAMPED",

	// Only the NestJS API writes these. Here, a payment itself says when to
	// look at it again.
	"PAYMENT_INITIALIZATION_REQUESTED",
	"RESERVATION_EXPIRY_DUE",
}

// EventTypes is every event that Enqueue accepts. NewWorker insists on a
// handler for each, so none can wait forever.
var EventTypes = append([]string{
	DeliveryRequested, WithdrawalApproved, RefundApproved, PolicyDue, OverrideDue,
	RefundApprovalRequired, PaidWithoutStock, PaymentMismatch, DeliveryFailed, WorkFailed,
	RefundNeedsAttention, TransferMismatch, TransferPaidLate, RecordsWrong,
}, Recorded...)

// Ignore handles an event that needs no work.
func Ignore(context.Context, Event) error { return nil }
