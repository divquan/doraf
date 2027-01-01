-- These queries compare with statement_timestamp(), not now(). A transaction
-- can wait for the product lock, and now() would then be the time before the
-- change it waited for.

-- name: ListAgentPrices :many
-- What an agent pays, may charge, and does charge. A product without a price
-- yet is left out. A product that is off sale is still on sale for an agent who
-- is selected for a test batch of it; ListProductsOnSale has the same rule.
SELECT p.id, p.code, p.name, p.scope_disclosure,
  (CASE WHEN EXISTS (
      SELECT FROM inventory_batch_agent s JOIN inventory_batch t ON t.id = s.batch_id
      WHERE s.agent_id = $1 AND t.product_id = p.id AND t.removed_at IS NULL) THEN 'ACTIVE' ELSE p.status END)::product_status AS status,
  policy.currency,
  COALESCE(o.base_price_minor, policy.base_price_minor)::bigint AS base_price_minor,
  COALESCE(o.maximum_retail_price_minor, policy.maximum_retail_price_minor)::bigint
    AS maximum_retail_price_minor,
  price.retail_price_minor, (o.id IS NOT NULL)::bool AS is_override
FROM product p
JOIN product_pricing_policy policy ON policy.product_id = p.id
  AND policy.effective_from <= statement_timestamp()
  AND (policy.effective_to IS NULL OR policy.effective_to > statement_timestamp())
LEFT JOIN agent_pricing_override o ON o.product_id = p.id AND o.agent_id = $1
  AND o.effective_from <= statement_timestamp() AND (o.effective_to IS NULL OR o.effective_to > statement_timestamp())
LEFT JOIN agent_product_price price ON price.product_id = p.id AND price.agent_id = $1
WHERE sqlc.narg(product_id)::uuid IS NULL OR p.id = sqlc.narg(product_id)
ORDER BY p.display_order;

-- name: LockProductForPricing :one
-- Changing a product's prices waits for agents who are setting theirs, and
-- they wait for it. Take this lock before any other in this file.
SELECT id FROM product WHERE id = $1 FOR NO KEY UPDATE;

-- name: LockProductForAgentPrice :exec
SELECT id FROM product WHERE id = $1 FOR SHARE;

-- name: SetAgentPrice :one
INSERT INTO agent_product_price (agent_id, product_id, retail_price_minor, updated_at)
VALUES ($1, $2, $3, now())
ON CONFLICT (agent_id, product_id) DO UPDATE SET
  retail_price_minor = excluded.retail_price_minor,
  version = agent_product_price.version + 1,
  updated_at = now()
RETURNING *;

-- name: GetAgentPrice :one
SELECT * FROM agent_product_price WHERE id = $1;

-- name: EndPolicyAt :exec
UPDATE product_pricing_policy
SET effective_to = sqlc.arg(moment)::timestamptz, updated_at = now()
WHERE product_id = $1 AND effective_from < sqlc.arg(moment)::timestamptz
  AND (effective_to IS NULL OR effective_to > sqlc.arg(moment)::timestamptz);

-- name: CreatePolicy :one
INSERT INTO product_pricing_policy (product_id, base_price_minor,
  maximum_retail_price_minor, effective_from, reason, updated_at)
VALUES ($1, $2, $3, $4, $5, now())
RETURNING sqlc.embed(product_pricing_policy),
  (effective_from > statement_timestamp())::bool AS is_scheduled;

-- name: GetPolicy :one
SELECT * FROM product_pricing_policy WHERE id = $1;

-- name: GetPolicyAt :one
SELECT * FROM product_pricing_policy
WHERE product_id = $1 AND effective_from <= sqlc.arg(moment)::timestamptz
  AND (effective_to IS NULL OR effective_to > sqlc.arg(moment)::timestamptz);

-- name: AgentExists :one
SELECT EXISTS (SELECT FROM agent WHERE id = $1);

-- name: EndOverrideAt :exec
UPDATE agent_pricing_override
SET effective_to = sqlc.arg(moment)::timestamptz, updated_at = now()
WHERE agent_id = $1 AND product_id = $2 AND effective_from < sqlc.arg(moment)::timestamptz
  AND (effective_to IS NULL OR effective_to > sqlc.arg(moment)::timestamptz);

-- name: CreateOverride :one
INSERT INTO agent_pricing_override (agent_id, product_id, base_price_minor,
  maximum_retail_price_minor, effective_from, reason, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, now())
RETURNING sqlc.embed(agent_pricing_override),
  (effective_from > statement_timestamp())::bool AS is_scheduled;

-- name: GetOverride :one
SELECT * FROM agent_pricing_override WHERE id = $1;

-- name: CloseOverride :one
UPDATE agent_pricing_override SET effective_to = statement_timestamp(), updated_at = now()
WHERE id = $1 AND effective_from < statement_timestamp() AND (effective_to IS NULL OR effective_to > statement_timestamp())
RETURNING *;

-- name: ListOverrides :many
SELECT o.id, o.product_id, p.code AS product_code, p.name AS product_name,
  o.base_price_minor, o.maximum_retail_price_minor, o.effective_from, o.effective_to,
  o.reason, o.created_at
FROM agent_pricing_override o
JOIN product p ON p.id = o.product_id
WHERE o.agent_id = $1 AND o.effective_from <= statement_timestamp()
  AND (o.effective_to IS NULL OR o.effective_to > statement_timestamp())
ORDER BY o.effective_from DESC;

-- name: ListProducts :many
SELECT id, code, name, status FROM product ORDER BY display_order;

-- name: ListCurrentPolicies :many
SELECT * FROM product_pricing_policy
WHERE effective_from <= statement_timestamp() AND (effective_to IS NULL OR effective_to > statement_timestamp());

-- name: ListAgents :many
SELECT a.id, a.name, a.phone_mask, a.status, a.web_sales_id,
  (SELECT count(*) FROM agent_pricing_override o
   WHERE o.agent_id = a.id AND o.effective_from <= statement_timestamp()
     AND (o.effective_to IS NULL OR o.effective_to > statement_timestamp())) AS override_count
FROM agent a
ORDER BY a.name;

-- name: ListPricesOutOfRange :many
-- Agents' prices that the current policy and override no longer allow.
SELECT price.id, price.retail_price_minor,
  COALESCE(o.base_price_minor, policy.base_price_minor)::bigint AS base_price_minor,
  COALESCE(o.maximum_retail_price_minor, policy.maximum_retail_price_minor)::bigint
    AS maximum_retail_price_minor
FROM agent_product_price price
JOIN product_pricing_policy policy ON policy.product_id = price.product_id
  AND policy.effective_from <= statement_timestamp()
  AND (policy.effective_to IS NULL OR policy.effective_to > statement_timestamp())
LEFT JOIN agent_pricing_override o ON o.product_id = price.product_id
  AND o.agent_id = price.agent_id AND o.effective_from <= statement_timestamp()
  AND (o.effective_to IS NULL OR o.effective_to > statement_timestamp())
WHERE price.product_id = $1
  AND (sqlc.narg(agent_id)::uuid IS NULL OR price.agent_id = sqlc.narg(agent_id))
  AND (price.retail_price_minor < COALESCE(o.base_price_minor, policy.base_price_minor)
    OR price.retail_price_minor >
      COALESCE(o.maximum_retail_price_minor, policy.maximum_retail_price_minor));

-- name: ClampPrice :one
UPDATE agent_product_price
SET retail_price_minor = $2, version = version + 1, updated_at = now()
WHERE id = $1
RETURNING *;

-- name: CurrentPolicyID :one
SELECT id FROM product_pricing_policy
WHERE product_id = $1 AND effective_from <= statement_timestamp()
  AND (effective_to IS NULL OR effective_to > statement_timestamp());

-- name: IsOverrideInForce :one
SELECT EXISTS (SELECT FROM agent_pricing_override
  WHERE id = $1 AND effective_from <= statement_timestamp()
    AND (effective_to IS NULL OR effective_to > statement_timestamp()));
