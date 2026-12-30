-- name: ListRefunds :many
-- First the ones that need an administrator, longest waiting first: new, or
-- failed and worth another try. Then, if asked for, all others.
SELECT r.id, r.order_id, r.payment_attempt_id, r.amount_minor::text AS amount_minor, r.currency,
  r.reason, r.state, r.requested_at, r.updated_at, r.last_error, r.safe_metadata,
  o.public_reference, a.provider_reference AS payment_reference
FROM refund r
JOIN "order" o ON o.id = r.order_id
JOIN payment_attempt a ON a.id = r.payment_attempt_id
WHERE r.state IN ('REQUESTED', 'FAILED') OR sqlc.arg(everything)::boolean
ORDER BY r.state IN ('REQUESTED', 'FAILED') DESC,
  CASE WHEN r.state IN ('REQUESTED', 'FAILED') THEN r.requested_at END, r.requested_at DESC, r.id
LIMIT 200;

-- name: LockRefund :one
SELECT r.id, r.order_id, r.payment_attempt_id, r.amount_minor, r.currency, r.reason, r.state,
  r.attempt_count, r.requested_at, r.provider_reference, a.provider_reference AS payment_reference,
  COALESCE(a.provider_transaction_id, '')::text AS transaction_id, o.public_reference
FROM refund r
JOIN payment_attempt a ON a.id = r.payment_attempt_id
JOIN "order" o ON o.id = r.order_id
WHERE r.id = $1 FOR UPDATE OF r;

-- name: ApproveRefund :one
UPDATE refund SET state = 'APPROVED', approved_at = now(), approved_by_id = sqlc.arg(staff_id)::uuid,
  provider_reference = NULL, last_error = NULL, updated_at = now(),
  safe_metadata = safe_metadata || jsonb_build_object('approvalReason', sqlc.arg(reason)::text)
WHERE id = $1
RETURNING id, order_id, payment_attempt_id, amount_minor::text AS amount_minor, currency, reason,
  state, requested_at, approved_at, approved_by_id, safe_metadata;

-- name: BeginRefund :execrows
UPDATE refund SET state = 'SUBMITTING', submission_key = sqlc.arg(submission_key)::text,
  attempt_count = attempt_count + 1, updated_at = now(),
  next_reconciliation_at = now() + make_interval(secs => sqlc.arg(lease_seconds)::float8)
WHERE id = $1 AND state = 'APPROVED';

-- name: SetRefund :exec
UPDATE refund SET state = $2, last_error = sqlc.narg(last_error)::text,
  provider_reference = COALESCE(sqlc.narg(provider_reference), provider_reference),
  next_reconciliation_at = CASE WHEN $2::refund_state = 'PENDING' THEN now() + interval '1 minute' END,
  updated_at = now()
WHERE id = $1;

-- name: CloseOrder :exec
UPDATE "order" SET payment_state = 'FULLY_REFUNDED', fulfillment_state = 'REFUNDED',
  version = version + 1, updated_at = now()
WHERE id = $1 AND fulfillment_state = 'EXCEPTION';

-- name: ClaimRefundToCheck :one
-- One that Paystack has not finished. Old ones are asked about less often.
UPDATE refund SET updated_at = now(),
  next_reconciliation_at = now() + greatest(interval '1 minute', (now() - approved_at) / 10)
WHERE id = (
  SELECT r.id FROM refund r
  WHERE r.state IN ('SUBMITTING', 'SUBMITTED', 'PENDING')
    AND (r.next_reconciliation_at IS NULL OR r.next_reconciliation_at <= now())
  ORDER BY r.next_reconciliation_at NULLS FIRST LIMIT 1 FOR UPDATE SKIP LOCKED
)
RETURNING id, COALESCE(approved_at, requested_at) <= now() - interval '1 hour' AS is_old;

-- name: ListExceptions :many
SELECT o.id, o.public_reference, o.quantity, o.currency, o.retail_total_minor::text AS retail_total_minor,
  o.created_at, o.updated_at, p.code, p.name, a.provider_reference, a.provider_transaction_id
FROM "order" o
JOIN product p ON p.id = o.product_id
JOIN payment_attempt a ON a.id = o.accepted_payment_attempt_id
WHERE o.fulfillment_state = 'EXCEPTION'
  AND NOT EXISTS (SELECT FROM refund r WHERE r.payment_attempt_id = a.id)
ORDER BY o.updated_at, o.id;

-- name: LockOrder :one
SELECT id, retail_total_minor, currency, fulfillment_state, accepted_payment_attempt_id
FROM "order" WHERE id = $1 FOR UPDATE;

-- name: CreateRefund :one
INSERT INTO refund (payment_attempt_id, order_id, amount_minor, currency, reason, safe_metadata, updated_at)
VALUES ($1, $2, $3, $4, $5, jsonb_build_object('resolutionReason', sqlc.arg(resolution_reason)::text), now())
ON CONFLICT (payment_attempt_id) DO NOTHING
RETURNING id, order_id, payment_attempt_id, amount_minor::text AS amount_minor, currency, reason,
  state, requested_at, safe_metadata;
