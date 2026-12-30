-- name: FindOrder :one
SELECT id, delivery_phone_ciphertext FROM "order"
WHERE public_reference = $1 AND payment_state = 'PAID'
  AND fulfillment_state IN ('COMPLETE', 'PARTIALLY_REPLACED');

-- name: CancelChallenges :exec
UPDATE buyer_recovery_challenge SET consumed_at = now()
WHERE order_id = sqlc.arg(order_id)::uuid AND consumed_at IS NULL;

-- name: CreateChallenge :exec
INSERT INTO buyer_recovery_challenge (id, order_id, verifier_fingerprint, max_attempts, expires_at)
VALUES ($1, sqlc.arg(order_id)::uuid, $2, $3, $4);

-- name: TryChallenge :one
-- Counts the attempt before the code is compared, so that guessing in parallel
-- gains nothing.
UPDATE buyer_recovery_challenge SET attempt_count = attempt_count + 1
WHERE id = $1 AND order_id IS NOT NULL AND consumed_at IS NULL AND expires_at > now()
  AND attempt_count < max_attempts
RETURNING verifier_fingerprint, order_id::uuid AS order_id;

-- name: ConsumeChallenge :execrows
UPDATE buyer_recovery_challenge
SET consumed_at = now(), recovery_token_fingerprint = $2, recovery_expires_at = $3
WHERE id = $1 AND consumed_at IS NULL;

-- name: FindRecovery :one
SELECT c.id, o.id AS order_id, o.public_reference, o.quantity, p.code, p.name
FROM buyer_recovery_challenge c
JOIN "order" o ON o.id = c.order_id
JOIN product p ON p.id = o.product_id
WHERE c.recovery_token_fingerprint = $1 AND c.recovery_expires_at > now();

-- name: MarkRecovered :exec
UPDATE buyer_recovery_challenge SET recovered_at = now() WHERE id = $1;

-- name: RecordEvent :exec
INSERT INTO buyer_recovery_event (challenge_id, order_id, event_type, safe_metadata)
VALUES ($1, sqlc.arg(order_id)::uuid, $2, $3);
