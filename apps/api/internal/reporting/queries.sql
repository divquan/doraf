-- name: CheckWallets :one
SELECT count(*) AS total, count(*) FILTER (WHERE ledger < held) AS wrong
FROM (
  SELECT
    COALESCE((SELECT sum(amount_minor) FROM ledger_entry WHERE wallet_account_id = w.id), 0) AS ledger,
    COALESCE((SELECT sum(amount_minor) FROM wallet_hold
      WHERE wallet_account_id = w.id AND state = 'ACTIVE'), 0) AS held
  FROM wallet_account w
) wallet;

-- name: CheckStock :one
-- Every imported voucher is still there, every reserved one has a live
-- reservation, and every sold one has a buyer.
WITH vouchers AS (
  SELECT product_id, count(*) AS total, count(*) FILTER (WHERE availability = 'RESERVED') AS reserved,
    count(*) FILTER (WHERE availability = 'SOLD') AS sold
  FROM voucher GROUP BY product_id
), imported AS (
  SELECT product_id, sum(accepted_row_count) AS total FROM inventory_batch GROUP BY product_id
), reserved AS (
  SELECT v.product_id, count(*) AS total FROM inventory_reservation r
  JOIN inventory_reservation_item i ON i.reservation_id = r.id
  JOIN voucher v ON v.id = i.voucher_id AND v.availability = 'RESERVED'
  WHERE r.state = 'ACTIVE' GROUP BY v.product_id
), sold AS (
  SELECT v.product_id, count(*) AS total FROM voucher_allocation a
  JOIN voucher v ON v.id = a.voucher_id AND v.availability = 'SOLD'
  GROUP BY v.product_id
), allocated AS (
  SELECT v.product_id, count(*) AS total FROM voucher_allocation a
  JOIN voucher v ON v.id = a.voucher_id GROUP BY v.product_id
)
SELECT count(*) AS total, count(*) FILTER (WHERE
  COALESCE(vouchers.total, 0) <> COALESCE(imported.total, 0)
  OR COALESCE(vouchers.reserved, 0) <> COALESCE(reserved.total, 0)
  OR COALESCE(vouchers.sold, 0) <> COALESCE(sold.total, 0)
  OR COALESCE(vouchers.sold, 0) <> COALESCE(allocated.total, 0)) AS wrong
FROM product p
LEFT JOIN vouchers ON vouchers.product_id = p.id
LEFT JOIN imported ON imported.product_id = p.id
LEFT JOIN reserved ON reserved.product_id = p.id
LEFT JOIN sold ON sold.product_id = p.id
LEFT JOIN allocated ON allocated.product_id = p.id;

-- name: CountUnallocatedOrders :one
SELECT count(*) FROM "order" o
WHERE o.payment_state = 'PAID' AND o.quantity > (
  SELECT count(*) FROM order_item i JOIN voucher_allocation a ON a.order_item_id = i.id WHERE i.order_id = o.id
);

-- name: ListStuckEvents :many
-- Late, abandoned by a worker, or given up after ten tries.
SELECT id, event_type, aggregate_type, aggregate_id, state, available_at, claimed_at, lease_until,
  last_error, created_at, count(*) OVER () AS total
FROM outbox_event
WHERE state = 'PENDING' AND available_at < now() - interval '10 minutes'
  OR state = 'CLAIMED' AND lease_until < now()
  OR state = 'FAILED'
ORDER BY created_at, id LIMIT 10;

-- name: RequeueStuckEvents :many
UPDATE outbox_event SET state = 'PENDING', available_at = now(),
  last_error = CASE WHEN state = 'CLAIMED' THEN 'Outbox claim lease expired; retry scheduled' ELSE last_error END,
  attempt_count = CASE WHEN state = 'FAILED' THEN 0 ELSE attempt_count END,
  claimed_at = NULL, claim_token = NULL, lease_until = NULL
WHERE id IN (
  SELECT e.id FROM outbox_event e
  WHERE e.state = 'CLAIMED' AND e.lease_until < now() OR e.state = 'FAILED'
  ORDER BY e.created_at LIMIT 100 FOR UPDATE SKIP LOCKED
)
RETURNING id, event_type, aggregate_type, aggregate_id, attempt_count;

-- name: GetFinances :one
SELECT
  COALESCE((SELECT sum(retail_total_minor) FROM "order" WHERE payment_state = 'PAID'), 0)::bigint AS sales,
  COALESCE((SELECT sum(amount_minor) FROM ledger_entry WHERE type = 'SALE_CREDIT'), 0)::bigint AS commissions,
  COALESCE((SELECT sum(amount_minor) FROM ledger_entry), 0)::bigint AS wallets,
  COALESCE((SELECT sum(amount_minor) FROM wallet_hold WHERE state = 'ACTIVE'), 0)::bigint AS holds,
  open.total AS withdrawals, open.amount::bigint AS withdrawal_amount
FROM (
  SELECT count(*) AS total, COALESCE(sum(net_amount_minor), 0) AS amount FROM withdrawal
  WHERE state IN ('REQUESTED', 'AWAITING_MANUAL_PAYMENT', 'APPROVED', 'AWAITING_MERCHANT_OTP', 'SUBMITTED', 'PENDING')
) open;

-- name: GetCounts :one
SELECT orders.total AS orders, orders.paid, orders.unpaid,
  messages.pending, messages.submitted, messages.delivered, messages.failed,
  agents.active, agents.suspended,
  (SELECT count(*) FROM outbox_event WHERE state = 'PENDING') AS outbox
FROM (
  SELECT count(*) AS total, count(*) FILTER (WHERE payment_state = 'PAID') AS paid,
    count(*) FILTER (WHERE payment_state = 'UNPAID') AS unpaid
  FROM "order"
) orders, (
  SELECT count(*) FILTER (WHERE state = 'PENDING') AS pending,
    count(*) FILTER (WHERE state = 'SUBMITTED') AS submitted,
    count(*) FILTER (WHERE state = 'DELIVERED') AS delivered,
    count(*) FILTER (WHERE state = 'FAILED') AS failed
  FROM delivery_message
) messages, (
  SELECT count(*) FILTER (WHERE status = 'ACTIVE') AS active,
    count(*) FILTER (WHERE status = 'SUSPENDED') AS suspended
  FROM agent
) agents;

-- name: ListProductSales :many
SELECT p.code AS product_code, p.name AS product_name,
  (SELECT count(*) FROM voucher_allocation a JOIN voucher v ON v.id = a.voucher_id
    WHERE v.product_id = p.id) AS sold_count,
  (SELECT count(*) FROM voucher v JOIN inventory_batch b ON b.id = v.batch_id
    WHERE v.product_id = p.id AND v.availability = 'AVAILABLE' AND NOT b.is_test) AS available_stock
FROM product p ORDER BY p.display_order;
