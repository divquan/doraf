-- name: InsertAuditEvent :exec
INSERT INTO audit_event (actor_internal_user_id, actor_role, action, entity_type,
  entity_id, reason, authentication_strength, request_id, safe_metadata)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9);

-- name: InsertOutboxEvent :exec
INSERT INTO outbox_event (event_type, aggregate_type, aggregate_id,
  aggregate_version, payload, available_at)
VALUES ($1, $2, $3, $4, $5, COALESCE(sqlc.narg(available_at)::timestamptz, now()));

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
