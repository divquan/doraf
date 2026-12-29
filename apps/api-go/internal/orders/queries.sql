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
    WHERE m.order_id = o.id ORDER BY m.created_at, m.id)::text[] AS deliveries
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
