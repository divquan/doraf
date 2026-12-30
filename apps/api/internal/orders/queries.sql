-- name: CountOrders :one
SELECT count(*) FROM "order"
WHERE sqlc.narg(agent_id)::uuid IS NULL OR agent_id = sqlc.narg(agent_id);

-- name: ListOrders :many
SELECT o.id, o.public_reference, p.name AS product_name, o.quantity,
  o.retail_total_minor::text AS retail_total_minor,
  o.agent_profit_total_minor::text AS agent_profit_total_minor,
  o.delivery_phone_mask, o.payment_state::text AS payment_state,
  o.fulfillment_state::text AS fulfillment_state, a.name AS agent_name, o.created_at,
  ARRAY(SELECT m.channel::text || ':' || m.state::text FROM delivery_message m
    WHERE m.order_id = o.id ORDER BY m.channel, m.id)::text[] AS deliveries
FROM "order" o
JOIN product p ON p.id = o.product_id
JOIN agent a ON a.id = o.agent_id
WHERE sqlc.narg(agent_id)::uuid IS NULL OR o.agent_id = sqlc.narg(agent_id)
ORDER BY o.created_at DESC, o.id
LIMIT sqlc.arg(size)::int OFFSET sqlc.arg(skip)::bigint;

-- name: SumPaidOrders :one
-- The day and the week, which starts on Monday, follow Ghana, where local time
-- is UTC.
WITH paid AS (
  SELECT quantity, retail_total_minor, agent_profit_total_minor,
    created_at >= date_trunc('day', now(), 'UTC') AS today,
    created_at >= date_trunc('week', now(), 'UTC') AS this_week
  FROM "order"
  WHERE agent_id = $1 AND payment_state = 'PAID'
)
SELECT
  count(*) FILTER (WHERE today) AS today_orders,
  COALESCE(sum(quantity) FILTER (WHERE today), 0)::bigint AS today_units,
  COALESCE(sum(agent_profit_total_minor) FILTER (WHERE today), 0)::bigint AS today_profit,
  COALESCE(sum(retail_total_minor) FILTER (WHERE today), 0)::bigint AS today_retail,
  count(*) FILTER (WHERE this_week) AS week_orders,
  COALESCE(sum(quantity) FILTER (WHERE this_week), 0)::bigint AS week_units,
  COALESCE(sum(agent_profit_total_minor) FILTER (WHERE this_week), 0)::bigint AS week_profit,
  COALESCE(sum(retail_total_minor) FILTER (WHERE this_week), 0)::bigint AS week_retail,
  count(*) AS total_orders,
  COALESCE(sum(quantity), 0)::bigint AS total_units,
  COALESCE(sum(agent_profit_total_minor), 0)::bigint AS total_profit,
  COALESCE(sum(retail_total_minor), 0)::bigint AS total_retail
FROM paid;

-- name: FindShop :one
-- A permanent ID wins, so nobody can take over a link by choosing it as a slug.
SELECT id, tenant_id, COALESCE(slug, web_sales_id)::text AS channel FROM agent
WHERE (web_sales_id = sqlc.arg(identifier) OR slug = sqlc.arg(identifier)) AND status = 'ACTIVE'
ORDER BY (web_sales_id = sqlc.arg(identifier)) DESC
LIMIT 1;

-- name: FindOrder :one
-- An order with its latest payment attempt, for the shop it was made in.
SELECT o.id, o.agent_id, o.public_reference, o.quantity, o.currency, o.retail_total_minor,
  o.delivery_phone_mask, o.delivery_email_mask, o.price_expires_at,
  o.payment_state, o.fulfillment_state, p.code AS product_code, p.name AS product_name,
  a.provider_reference, a.state AS attempt_state, a.provider_status,
  a.authorization_display_text, a.authorization_expires_at, a.provider_access_code,
  ARRAY(SELECT m.channel::text || ':' || m.state::text FROM delivery_message m
    WHERE m.order_id = o.id ORDER BY m.channel, m.id)::text[] AS deliveries
FROM "order" o
JOIN product p ON p.id = o.product_id
JOIN agent shop ON shop.id = o.agent_id
JOIN payment_attempt a ON a.order_id = o.id AND a.attempt_number =
  (SELECT max(latest.attempt_number) FROM payment_attempt latest WHERE latest.order_id = o.id)
WHERE o.public_reference = sqlc.arg(reference)
  AND sqlc.arg(shop)::text IN (o.channel_id_snapshot, shop.web_sales_id, shop.slug);

-- name: GetReference :one
SELECT public_reference FROM "order" WHERE id = $1;

-- name: CreateOrder :exec
INSERT INTO "order" (id, public_reference, tenant_id, agent_id, channel_type,
  channel_id_snapshot, product_id, quantity, base_total_minor, retail_total_minor,
  agent_profit_total_minor, delivery_phone_ciphertext, delivery_phone_fingerprint,
  delivery_phone_mask, delivery_email_ciphertext, delivery_email_fingerprint,
  delivery_email_mask, contact_encryption_key_id, contact_format_version,
  price_expires_at, updated_at)
VALUES ($1, $2, $3, $4, 'WEB', $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18,
  now() + make_interval(secs => sqlc.arg(price_seconds)::float8), now());

-- name: CreateItems :exec
INSERT INTO order_item (order_id, position, product_id, base_unit_price_minor,
  retail_unit_price_minor, agent_profit_unit_minor, updated_at)
SELECT sqlc.arg(order_id), position, sqlc.arg(product_id), sqlc.arg(base_price_minor),
  sqlc.arg(retail_price_minor), sqlc.arg(retail_price_minor)::bigint - sqlc.arg(base_price_minor)::bigint,
  now()
FROM generate_series(1, sqlc.arg(quantity)::int) AS position;

-- name: CreateAttempt :exec
-- The transaction that creates an attempt also claims the right to start it.
INSERT INTO payment_attempt (id, order_id, attempt_number, provider_reference,
  synthetic_email_ciphertext, synthetic_email_mask, expected_amount_minor, provider_status,
  authorization_expires_at, next_reconciliation_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, 'INITIALIZING',
  now() + make_interval(secs => sqlc.arg(authorization_seconds)::float8),
  now() + make_interval(secs => sqlc.arg(lease_seconds)::float8), now());

-- name: AbandonUnstartedAttempts :many
-- Payments that never opened, whose time is up, still hold vouchers.
UPDATE payment_attempt SET state = 'ABANDONED', next_reconciliation_at = NULL,
  version = version + 1, updated_at = now()
WHERE id IN (
  SELECT a.id FROM payment_attempt a
  JOIN inventory_reservation r ON r.payment_attempt_id = a.id
  WHERE r.product_id = $1 AND r.state = 'ACTIVE' AND r.expires_at <= now()
    AND a.state = 'CREATED' AND COALESCE(a.next_reconciliation_at, a.created_at) <= now()
  FOR UPDATE OF a SKIP LOCKED
)
RETURNING id;

-- name: LockOrder :one
SELECT id, public_reference, agent_id, product_id, quantity, payment_state, retail_total_minor,
  agent_profit_total_minor, accepted_payment_attempt_id,
  (price_expires_at <= statement_timestamp())::bool AS price_expired
FROM "order" WHERE id = $1 FOR UPDATE;

-- name: LatestAttempt :one
SELECT * FROM payment_attempt WHERE order_id = $1 ORDER BY attempt_number DESC LIMIT 1;

-- name: LockAttempt :one
SELECT id, order_id, provider_reference, expected_amount_minor, currency, state,
  provider_status, authorization_expires_at, statement_timestamp()::timestamptz AS now
FROM payment_attempt WHERE provider_reference = $1 FOR UPDATE;

-- name: ClaimAttemptToStart :one
-- One whose first try died, or that Paystack did not confirm. It keeps its
-- reference, so Paystack cannot charge twice.
UPDATE payment_attempt SET state = 'CREATED', provider_status = 'INITIALIZING',
  next_reconciliation_at = now() + make_interval(secs => sqlc.arg(lease_seconds)::float8),
  version = version + 1, updated_at = now()
WHERE id = (
  SELECT a.id FROM payment_attempt a
  WHERE (a.state = 'CREATED'
      OR a.state = 'RECONCILING' AND a.provider_status = 'INITIATION_UNCONFIRMED')
    AND COALESCE(a.next_reconciliation_at, a.created_at + interval '15 seconds') <= now()
  ORDER BY a.created_at LIMIT 1 FOR UPDATE SKIP LOCKED
)
RETURNING provider_reference, synthetic_email_ciphertext, expected_amount_minor, currency;

-- name: ClaimAttemptToVerify :one
UPDATE payment_attempt SET state = 'VERIFYING',
  next_reconciliation_at = now() + make_interval(secs => sqlc.arg(lease_seconds)::float8),
  version = version + 1, updated_at = now()
WHERE id = (
  SELECT a.id FROM payment_attempt a
  WHERE a.state IN ('PENDING_AUTHORIZATION', 'VERIFYING', 'RECONCILING')
    AND a.provider_status IS DISTINCT FROM 'INITIATION_UNCONFIRMED'
    AND a.next_reconciliation_at <= now()
  ORDER BY a.next_reconciliation_at LIMIT 1 FOR UPDATE SKIP LOCKED
)
RETURNING provider_reference;

-- name: OpenAttempt :exec
UPDATE payment_attempt SET state = 'PENDING_AUTHORIZATION', provider_status = 'initialized',
  provider_access_code = $2, authorization_display_text = $3, initialized_at = now(),
  next_reconciliation_at = authorization_expires_at, version = version + 1, updated_at = now()
WHERE provider_reference = $1 AND state = 'CREATED';

-- name: PostponeAttempt :exec
-- Paystack gave no clear answer to the last question.
UPDATE payment_attempt SET state = 'RECONCILING', provider_status = sqlc.arg(status)::text,
  authorization_display_text = COALESCE(sqlc.narg(display_text), authorization_display_text),
  next_reconciliation_at = now() + make_interval(secs => sqlc.arg(delay_seconds)::float8),
  version = version + 1, updated_at = now()
WHERE provider_reference = $1 AND state = ANY(sqlc.arg(from_states)::text[]::payment_attempt_state[])
  AND provider_status IS DISTINCT FROM 'INITIATION_UNCONFIRMED';

-- name: SetAttempt :exec
UPDATE payment_attempt SET state = $2, provider_status = $3,
  classification = COALESCE(sqlc.narg(classification)::text::payment_attempt_classification, classification),
  provider_transaction_id = COALESCE(sqlc.narg(transaction_id), provider_transaction_id),
  next_reconciliation_at = $4, last_verified_at = now(), version = version + 1, updated_at = now()
WHERE id = $1;

-- name: PayOrder :exec
UPDATE "order" SET accepted_payment_attempt_id = sqlc.arg(attempt_id)::uuid, payment_state = 'PAID',
  fulfillment_state = $2, version = version + 1, updated_at = now()
WHERE id = $1;

-- name: CompleteItems :exec
UPDATE order_item SET fulfillment_state = 'COMPLETE', updated_at = now() WHERE order_id = $1;

-- name: CreateExcessRefund :exec
INSERT INTO refund (id, payment_attempt_id, order_id, amount_minor, reason, safe_metadata, updated_at)
VALUES ($1, $2, $3, $4, 'EXCESS_PAYMENT', $5, now());

-- name: SaveWebhook :one
-- The same webhook again returns the row of the first.
INSERT INTO payment_event (payment_attempt_id, provider_event_identity, event_type,
  provider_reference, provider_transaction_id, reported_amount_minor, reported_currency,
  payload_fingerprint, safe_metadata)
VALUES ((SELECT a.id FROM payment_attempt a WHERE a.provider_reference = sqlc.narg(provider_reference)),
  sqlc.arg(identity), sqlc.arg(event_type), sqlc.narg(provider_reference), sqlc.narg(transaction_id),
  sqlc.narg(amount_minor), sqlc.narg(currency), sqlc.arg(fingerprint), sqlc.arg(metadata))
ON CONFLICT (provider_event_identity) DO UPDATE
  SET provider_event_identity = excluded.provider_event_identity
RETURNING id, processing_state, payment_attempt_id;

-- name: FinishWebhook :exec
UPDATE payment_event SET processing_state = $2, processed_at = now()
WHERE id = $1 AND processing_state = 'RECEIVED';

-- name: GetAttemptState :one
SELECT state FROM payment_attempt WHERE provider_reference = $1 AND order_id = $2;
