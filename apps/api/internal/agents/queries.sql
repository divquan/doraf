-- name: FindAgentByPhone :one
SELECT id FROM agent WHERE phone_fingerprint = $1;

-- name: GetAgentPhone :one
SELECT phone_ciphertext, phone_fingerprint, phone_mask, encryption_key_id, format_version
FROM agent WHERE id = $1;

-- name: CancelChallenges :exec
UPDATE otp_challenge SET consumed_at = now()
WHERE phone_fingerprint = $1 AND purpose = $2 AND consumed_at IS NULL;

-- name: CreateChallenge :exec
INSERT INTO otp_challenge (id, purpose, agent_id, phone_ciphertext, phone_fingerprint,
  phone_mask, encryption_key_id, format_version, verifier_fingerprint, max_attempts, expires_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11);

-- name: TryChallenge :one
-- Counts the attempt before the code is compared, so that guessing in parallel
-- gains nothing.
UPDATE otp_challenge SET attempt_count = attempt_count + 1
WHERE id = $1 AND purpose::text = ANY(sqlc.arg(purposes)::text[])
  AND consumed_at IS NULL AND expires_at > now()
  AND attempt_count < max_attempts
  AND (sqlc.narg(only_agent_id)::uuid IS NULL OR agent_id = sqlc.narg(only_agent_id))
RETURNING verifier_fingerprint, agent_id;

-- name: ConsumeChallenge :execrows
UPDATE otp_challenge
SET consumed_at = now(),
    completion_token_fingerprint = sqlc.narg(completion_token_fingerprint),
    completion_expires_at = sqlc.narg(completion_expires_at)
WHERE id = $1 AND consumed_at IS NULL;

-- name: CompleteRegistration :one
UPDATE otp_challenge SET completed_at = now()
WHERE completion_token_fingerprint = $1 AND purpose = 'AGENT_REGISTRATION'
  AND completed_at IS NULL AND completion_expires_at > now()
RETURNING phone_ciphertext, phone_fingerprint, phone_mask, encryption_key_id, format_version;

-- name: CompleteWithdrawal :execrows
UPDATE otp_challenge SET completed_at = now()
WHERE completion_token_fingerprint = $1 AND purpose = 'AGENT_WITHDRAWAL'
  AND agent_id = sqlc.arg(agent_id)::uuid AND completed_at IS NULL AND completion_expires_at > now();

-- name: CreateTenant :one
INSERT INTO agent_tenant DEFAULT VALUES RETURNING id;

-- name: CreateAgent :one
INSERT INTO agent (tenant_id, name, phone_ciphertext, phone_fingerprint, phone_mask,
  encryption_key_id, format_version, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, now())
RETURNING id, tenant_id, name, phone_mask, status;

-- name: GetAgent :one
SELECT id, tenant_id, name, phone_mask, status FROM agent WHERE id = $1;

-- name: GetAgentForStaff :one
SELECT id, name, phone_mask, status, created_at FROM agent WHERE id = $1;

-- name: LockAgent :one
SELECT status FROM agent WHERE id = $1 FOR UPDATE;

-- name: SetAgentStatus :one
UPDATE agent SET status = $2, version = version + 1, updated_at = now()
WHERE id = $1
RETURNING id, name, phone_mask, status;

-- name: CreateOnboarding :exec
INSERT INTO agent_onboarding (agent_id, updated_at) VALUES ($1, now())
ON CONFLICT (agent_id) DO NOTHING;

-- name: GetOnboarding :one
SELECT current_step, started_at, products_reviewed_at, storefront_shared_at,
  completed_at, last_dismissed_at
FROM agent_onboarding WHERE agent_id = $1;

-- name: RecordOnboarding :exec
UPDATE agent_onboarding SET
  current_step = GREATEST(current_step, sqlc.arg(step)::int),
  started_at = CASE WHEN sqlc.arg(action)::text = 'START'
    THEN COALESCE(started_at, now()) ELSE started_at END,
  storefront_configured_at = CASE sqlc.arg(action)::text
    WHEN 'STOREFRONT_CONFIGURED' THEN now()
    WHEN 'COMPLETE' THEN COALESCE(storefront_configured_at, now())
    ELSE storefront_configured_at END,
  prices_configured_at = CASE sqlc.arg(action)::text
    WHEN 'PRICES_CONFIGURED' THEN now()
    WHEN 'COMPLETE' THEN COALESCE(prices_configured_at, now())
    ELSE prices_configured_at END,
  products_reviewed_at = CASE WHEN sqlc.arg(action)::text = 'PRODUCTS_REVIEWED'
    THEN now() ELSE products_reviewed_at END,
  storefront_shared_at = CASE WHEN sqlc.arg(action)::text = 'STOREFRONT_SHARED'
    THEN now() ELSE storefront_shared_at END,
  completed_at = CASE WHEN sqlc.arg(action)::text = 'COMPLETE'
    THEN now() ELSE completed_at END,
  last_dismissed_at = CASE WHEN sqlc.arg(action)::text = 'DISMISS'
    THEN now() ELSE last_dismissed_at END,
  updated_at = now()
WHERE agent_id = $1;

-- name: GetStorefront :one
SELECT web_sales_id, slug, store_name, tagline, logo_url, banner_url, whatsapp_number,
  theme_preset, announcement
FROM agent WHERE id = $1;

-- name: UpdateStorefront :exec
-- A null argument leaves the field alone, and an empty one clears it.
UPDATE agent SET
  slug = NULLIF(COALESCE(sqlc.narg(slug), slug), ''),
  store_name = NULLIF(COALESCE(sqlc.narg(store_name), store_name), ''),
  tagline = NULLIF(COALESCE(sqlc.narg(tagline), tagline), ''),
  logo_url = NULLIF(COALESCE(sqlc.narg(logo_url), logo_url), ''),
  banner_url = NULLIF(COALESCE(sqlc.narg(banner_url), banner_url), ''),
  whatsapp_number = NULLIF(COALESCE(sqlc.narg(whatsapp_number), whatsapp_number), ''),
  theme_preset = NULLIF(COALESCE(sqlc.narg(theme_preset), theme_preset), ''),
  announcement = NULLIF(COALESCE(sqlc.narg(announcement), announcement), ''),
  updated_at = now()
WHERE id = $1;

-- name: ResolveStorefront :one
-- A permanent ID wins, so nobody can take over a link by choosing it as a slug.
SELECT id, name, web_sales_id, slug, store_name, tagline, logo_url, banner_url,
  whatsapp_number, theme_preset, announcement
FROM agent
WHERE (web_sales_id = sqlc.arg(identifier) OR slug = sqlc.arg(identifier)) AND status = 'ACTIVE'
ORDER BY (web_sales_id = sqlc.arg(identifier)) DESC
LIMIT 1;

-- name: ListProductsOnSale :many
-- An agent selected for a test batch sells that product even while it is off
-- sale; ListAgentPrices has the same rule.
SELECT p.id, p.code, p.name, p.scope_disclosure, 'ACTIVE'::product_status AS status,
  price.retail_price_minor,
  price.currency
FROM agent_product_price price
JOIN product p ON p.id = price.product_id
WHERE price.agent_id = $1 AND (p.status = 'ACTIVE' OR EXISTS (
    SELECT FROM inventory_batch_agent s JOIN inventory_batch t ON t.id = s.batch_id
    WHERE s.agent_id = $1 AND t.product_id = p.id AND t.removed_at IS NULL))
ORDER BY p.display_order;
