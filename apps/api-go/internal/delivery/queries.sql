-- name: CreateMessages :many
-- One SMS for each voucher, and one email with all of them when the buyer gave
-- an address.
INSERT INTO delivery_message (order_id, order_item_id, channel, destination_ciphertext,
  destination_mask, contact_encryption_key_id, contact_format_version,
  stable_client_reference, updated_at)
SELECT o.id, item.id, 'SMS'::delivery_channel, o.delivery_phone_ciphertext, o.delivery_phone_mask,
  o.contact_encryption_key_id, o.contact_format_version, 'sms-' || item.id, now()
FROM "order" o JOIN order_item item ON item.order_id = o.id
WHERE o.id = $1
UNION ALL
SELECT o.id, NULL::uuid, 'EMAIL', o.delivery_email_ciphertext, o.delivery_email_mask,
  o.contact_encryption_key_id, o.contact_format_version, 'email-' || o.id, now()
FROM "order" o
WHERE o.id = $1 AND o.delivery_email_ciphertext IS NOT NULL
RETURNING id;

-- name: LockMessage :one
SELECT id, order_id, order_item_id, channel, state, destination_ciphertext, destination_mask,
  stable_client_reference, attempt_count,
  GREATEST(EXTRACT(EPOCH FROM next_attempt_at - now()), 0)::float8 AS wait_seconds
FROM delivery_message WHERE id = $1 FOR UPDATE;

-- name: StartAttempt :one
-- After a crash this returns the attempt that was not finished.
WITH unfinished AS (
  SELECT a.id, a.attempt_number, a.stable_client_reference FROM delivery_attempt a
  WHERE a.delivery_message_id = sqlc.arg(message_id) AND a.state = 'PENDING'
), started AS (
  INSERT INTO delivery_attempt (delivery_message_id, attempt_number, stable_client_reference, provider)
  SELECT m.id, m.attempt_count + 1,
    m.stable_client_reference || '-attempt-' || (m.attempt_count + 1)::text, sqlc.arg(provider)
  FROM delivery_message m WHERE m.id = sqlc.arg(message_id) AND NOT EXISTS (SELECT FROM unfinished)
  RETURNING id, attempt_number, stable_client_reference
), counted AS (
  UPDATE delivery_message m SET attempt_count = m.attempt_count + 1, updated_at = now()
  WHERE m.id = sqlc.arg(message_id) AND NOT EXISTS (SELECT FROM unfinished)
)
SELECT * FROM unfinished UNION ALL SELECT * FROM started;

-- name: GetOrder :one
SELECT o.public_reference, o.quantity, p.code AS product_code, p.name AS product_name
FROM "order" o JOIN product p ON p.id = o.product_id
WHERE o.id = $1;

-- name: FinishAttempt :exec
WITH attempt AS (
  UPDATE delivery_attempt a SET state = sqlc.arg(attempt_state)::delivery_attempt_state,
    provider_message_reference = sqlc.narg(provider_message_reference),
    failure_classification = sqlc.narg(failure_classification),
    submitted_at = CASE WHEN sqlc.arg(attempt_state)::delivery_attempt_state = 'SUBMITTED' THEN now() END
  WHERE a.id = sqlc.arg(attempt_id) AND a.state = 'PENDING'
  RETURNING a.delivery_message_id
)
UPDATE delivery_message m SET state = sqlc.arg(message_state),
  next_attempt_at = now() + make_interval(secs => sqlc.narg(retry_seconds)::float8), updated_at = now()
WHERE m.id = (SELECT delivery_message_id FROM attempt);
