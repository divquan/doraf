-- name: InsertAuditEvent :exec
INSERT INTO audit_event (actor_internal_user_id, actor_role, action, entity_type,
  entity_id, reason, authentication_strength, request_id, safe_metadata)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9);

-- name: InsertOutboxEvent :exec
INSERT INTO outbox_event (event_type, aggregate_type, aggregate_id,
  aggregate_version, payload, available_at)
VALUES ($1, $2, $3, $4, $5, COALESCE(sqlc.narg(available_at)::timestamptz, now()))
ON CONFLICT (aggregate_type, aggregate_id, aggregate_version, event_type) DO NOTHING;

-- name: ClaimOutboxEvent :one
-- Takes the event that has waited longest, or one whose worker died.
UPDATE outbox_event SET state = 'CLAIMED', attempt_count = attempt_count + 1,
  claimed_at = now(), claim_token = gen_random_uuid(),
  lease_until = now() + make_interval(secs => sqlc.arg(lease_seconds)::float8)
WHERE id = (
  SELECT due.id FROM outbox_event due
  WHERE due.state = 'PENDING' AND due.available_at <= now()
    OR due.state = 'CLAIMED' AND due.lease_until <= now()
  ORDER BY due.available_at, due.created_at
  LIMIT 1 FOR UPDATE SKIP LOCKED
)
RETURNING id, event_type, aggregate_type, aggregate_id, payload, attempt_count,
  claim_token::uuid AS claim_token;

-- name: SecondsUntilNextEvent :one
SELECT COALESCE(EXTRACT(EPOCH FROM
  min(CASE state WHEN 'CLAIMED' THEN lease_until ELSE available_at END) - now()), 86400)::float8
FROM outbox_event WHERE state IN ('PENDING', 'CLAIMED');

-- name: FinishOutboxEvent :execrows
UPDATE outbox_event SET state = 'DISPATCHED', dispatched_at = now(), last_error = NULL,
  claimed_at = NULL, claim_token = NULL, lease_until = NULL
WHERE id = $1 AND claim_token = sqlc.arg(claim_token)::uuid;

-- name: RepeatOutboxEvent :execrows
UPDATE outbox_event SET state = 'PENDING', last_error = $2,
  available_at = now() + make_interval(secs => sqlc.arg(delay_seconds)::float8),
  claimed_at = NULL, claim_token = NULL, lease_until = NULL
WHERE id = $1 AND claim_token = sqlc.arg(claim_token)::uuid;

-- name: FailOutboxEvent :execrows
UPDATE outbox_event SET state = 'FAILED', last_error = $2,
  claimed_at = NULL, claim_token = NULL, lease_until = NULL
WHERE id = $1 AND claim_token = sqlc.arg(claim_token)::uuid;

-- name: FindAuditEvent :one
SELECT actor_internal_user_id, actor_role, authentication_strength, request_id
FROM audit_event WHERE action = $1 AND entity_id = $2
ORDER BY created_at LIMIT 1;

-- name: ClaimIdempotencyKey :execrows
INSERT INTO idempotency_record (scope, key, operation, request_fingerprint, expires_at)
VALUES ($1, $2, $3, $4, now() + interval '1 day')
ON CONFLICT (scope, key) DO NOTHING;

-- name: GetIdempotencyRecord :one
SELECT operation, request_fingerprint, outcome_reference
FROM idempotency_record
WHERE scope = $1 AND key = $2;

-- name: RecordOutcome :exec
UPDATE idempotency_record SET outcome_reference = sqlc.arg(outcome_reference)::text
WHERE scope = $1 AND key = $2;
