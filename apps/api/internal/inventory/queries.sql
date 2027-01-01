-- name: ProductExists :one
SELECT EXISTS (SELECT FROM product WHERE id = $1);

-- name: FindVouchers :many
-- Vouchers already in stock with any of these serial numbers or PINs.
SELECT serial_fingerprint, pin_fingerprint
FROM voucher
WHERE serial_fingerprint = ANY(sqlc.arg(serials)::bytea[])
  OR pin_fingerprint = ANY(sqlc.arg(pins)::bytea[]);

-- name: InsertBatch :exec
INSERT INTO inventory_batch (id, product_id, vendor_name, vendor_reference,
  acquisition_date, unit_acquisition_cost_minor, source_row_count,
  accepted_row_count, encrypted_data_key, kms_key_version, crypto_version,
  uploaded_by_actor_id, is_test)
VALUES (sqlc.arg(id), sqlc.arg(product_id), sqlc.arg(vendor_name),
  sqlc.arg(vendor_reference), sqlc.arg(acquisition_date)::text::date,
  sqlc.arg(unit_acquisition_cost_minor), sqlc.arg(voucher_count),
  sqlc.arg(voucher_count), sqlc.arg(encrypted_data_key), sqlc.arg(key_version),
  sqlc.arg(crypto_version), sqlc.arg(uploaded_by_actor_id), sqlc.arg(is_test));

-- name: InsertVouchers :copyfrom
INSERT INTO voucher (id, batch_id, product_id, serial_ciphertext, serial_nonce,
  serial_auth_tag, serial_fingerprint, serial_mask, serial_key_version,
  pin_ciphertext, pin_nonce, pin_auth_tag, pin_fingerprint, pin_mask,
  pin_key_version, crypto_version, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17);

-- name: RecordImport :exec
INSERT INTO inventory_event (voucher_id, event_type, resulting_availability,
  source_type, source_id, actor_id, safe_metadata)
SELECT v.id, 'IMPORTED', v.availability, 'INVENTORY_BATCH', b.id::text,
  b.uploaded_by_actor_id,
  jsonb_build_object('batchId', b.id, 'productId', b.product_id)
FROM inventory_batch b
JOIN voucher v ON v.batch_id = b.id
WHERE b.id = $1;

-- name: ListStock :many
-- Test vouchers that are available count as test only.
SELECT p.id, p.code, p.name, p.status, count(v.id) AS total,
  count(v.id) FILTER (WHERE v.availability = 'AVAILABLE' AND NOT b.is_test) AS available,
  count(v.id) FILTER (WHERE v.availability = 'AVAILABLE' AND b.is_test) AS test,
  count(v.id) FILTER (WHERE v.availability = 'RESERVED') AS reserved,
  count(v.id) FILTER (WHERE v.availability = 'SOLD') AS sold,
  count(v.id) FILTER (WHERE v.availability = 'QUARANTINED') AS quarantined,
  count(v.id) FILTER (WHERE v.availability = 'VOID') AS void,
  count(v.id) FILTER (WHERE v.dispute_disposition = 'REPLACED') AS replaced,
  count(v.id) FILTER (WHERE v.dispute_disposition = 'REFUNDED') AS refunded
FROM product p
LEFT JOIN voucher v ON v.product_id = p.id
LEFT JOIN inventory_batch b ON b.id = v.batch_id
GROUP BY p.id
ORDER BY p.display_order, p.name;

-- name: ListBatches :many
-- The newest batches, or one batch.
SELECT b.id, b.product_id, p.code AS product_code, p.name AS product_name,
  b.vendor_name, b.vendor_reference,
  to_char(b.acquisition_date, 'YYYY-MM-DD')::text AS acquisition_date,
  b.unit_acquisition_cost_minor, b.currency, b.source_row_count,
  b.accepted_row_count, b.imported_at, b.is_test, b.removed_at,
  u.display_name AS uploader
FROM inventory_batch b
JOIN product p ON p.id = b.product_id
LEFT JOIN internal_user u ON u.id = b.uploaded_by_actor_id
WHERE sqlc.narg(id)::uuid IS NULL OR b.id = sqlc.narg(id)
ORDER BY b.imported_at DESC, b.id DESC
LIMIT 25;

-- name: ListBatchVouchers :many
SELECT id, serial_mask, pin_mask, availability, dispute_disposition, created_at
FROM voucher
WHERE batch_id = $1
ORDER BY created_at, id;

-- name: ListBatchAgents :many
SELECT a.id, a.name FROM inventory_batch_agent s
JOIN agent a ON a.id = s.agent_id
WHERE s.batch_id = $1
ORDER BY a.name, a.id;

-- name: LockBatch :one
SELECT is_test, removed_at FROM inventory_batch WHERE id = $1 FOR NO KEY UPDATE;

-- name: MarkBatchAsTest :exec
UPDATE inventory_batch SET is_test = true WHERE id = $1;

-- name: UnselectAgents :exec
DELETE FROM inventory_batch_agent WHERE batch_id = $1;

-- name: SelectAgents :execrows
INSERT INTO inventory_batch_agent (batch_id, agent_id)
SELECT sqlc.arg(batch_id), id FROM agent WHERE id = ANY(sqlc.arg(agent_ids)::uuid[]);

-- name: RemoveBatch :exec
UPDATE inventory_batch SET removed_at = now() WHERE id = $1;

-- name: VoidAvailableVouchers :execrows
WITH voided AS (
  UPDATE voucher SET availability = 'VOID', version = version + 1, updated_at = now()
  WHERE batch_id = sqlc.arg(batch_id) AND availability = 'AVAILABLE'
  RETURNING id
)
INSERT INTO inventory_event (voucher_id, event_type, previous_availability,
  resulting_availability, source_type, source_id, actor_id)
SELECT id, 'VOUCHER_VOIDED', 'AVAILABLE', 'VOID', 'BATCH_REMOVAL',
  sqlc.arg(batch_id)::uuid::text, sqlc.arg(actor_id)::uuid
FROM voided;

-- name: LockVouchersToSell :many
-- The oldest stock goes first. Vouchers that another transaction is taking are
-- left out, so buyers do not wait for each other.
--
-- An agent selected for a test batch sells only test vouchers of that product
-- until the batch is removed, even when they run out. Others never sell one.
SELECT v.id FROM voucher v
JOIN inventory_batch b ON b.id = v.batch_id
WHERE v.product_id = sqlc.arg(product_id) AND v.availability = 'AVAILABLE'
  AND b.is_test = EXISTS (
    SELECT FROM inventory_batch_agent s JOIN inventory_batch t ON t.id = s.batch_id
    WHERE s.agent_id = sqlc.arg(agent_id) AND t.product_id = sqlc.arg(product_id)
      AND t.removed_at IS NULL)
  AND (NOT b.is_test OR EXISTS (
    SELECT FROM inventory_batch_agent s
    WHERE s.batch_id = b.id AND s.agent_id = sqlc.arg(agent_id)))
ORDER BY b.acquisition_date, b.imported_at, v.created_at, v.id
LIMIT sqlc.arg(quantity) FOR UPDATE OF v SKIP LOCKED;

-- name: CountAvailable :one
-- Counts what LockVouchersToSell can choose from.
SELECT count(*) FROM voucher v
JOIN inventory_batch b ON b.id = v.batch_id
WHERE v.product_id = sqlc.arg(product_id) AND v.availability = 'AVAILABLE'
  AND b.is_test = EXISTS (
    SELECT FROM inventory_batch_agent s JOIN inventory_batch t ON t.id = s.batch_id
    WHERE s.agent_id = sqlc.arg(agent_id) AND t.product_id = sqlc.arg(product_id)
      AND t.removed_at IS NULL)
  AND (NOT b.is_test OR EXISTS (
    SELECT FROM inventory_batch_agent s
    WHERE s.batch_id = b.id AND s.agent_id = sqlc.arg(agent_id)));

-- name: CreateReservation :exec
INSERT INTO inventory_reservation (id, order_id, payment_attempt_id, product_id,
  expires_at, updated_at)
VALUES ($1, $2, $3, $4, now() + make_interval(secs => sqlc.arg(seconds)::float8), now());

-- name: ReserveVouchers :exec
WITH reserved AS (
  UPDATE voucher SET availability = 'RESERVED', version = version + 1, updated_at = now()
  WHERE id = ANY(sqlc.arg(voucher_ids)::uuid[]) AND availability = 'AVAILABLE'
  RETURNING id
), item AS (
  INSERT INTO inventory_reservation_item (reservation_id, voucher_id)
  SELECT sqlc.arg(reservation_id), id FROM reserved ORDER BY id
)
INSERT INTO inventory_event (voucher_id, event_type, previous_availability,
  resulting_availability, source_type, source_id, safe_metadata)
SELECT id, 'VOUCHER_RESERVED', 'AVAILABLE', 'RESERVED', 'PAYMENT_ATTEMPT',
  sqlc.arg(payment_attempt_id)::uuid::text,
  jsonb_build_object('orderId', sqlc.arg(order_id)::uuid,
    'reservationId', sqlc.arg(reservation_id)::uuid)
FROM reserved;

-- name: ReleaseReservation :exec
-- Does nothing when the payment attempt holds no vouchers any more. Vouchers of a
-- removed batch do not go back on sale. Locking the batch makes this wait for a
-- removal in progress, which could not see these vouchers.
WITH released AS (
  UPDATE inventory_reservation SET state = 'RELEASED', version = version + 1, updated_at = now()
  WHERE payment_attempt_id = sqlc.arg(payment_attempt_id) AND state = 'ACTIVE'
  RETURNING id
), batch AS (
  SELECT b.id, b.removed_at FROM inventory_batch b
  WHERE b.id IN (
    SELECT v.batch_id FROM released r
    JOIN inventory_reservation_item i ON i.reservation_id = r.id
    JOIN voucher v ON v.id = i.voucher_id)
  ORDER BY b.id FOR SHARE OF b
), freed AS (
  UPDATE voucher v SET
    availability = CASE WHEN b.removed_at IS NULL THEN 'AVAILABLE' ELSE 'VOID' END::voucher_availability,
    version = v.version + 1, updated_at = now()
  FROM released r
  JOIN inventory_reservation_item i ON i.reservation_id = r.id
  CROSS JOIN batch b
  WHERE v.id = i.voucher_id AND v.batch_id = b.id AND v.availability = 'RESERVED'
  RETURNING v.id, v.availability, r.id AS reservation_id
)
INSERT INTO inventory_event (voucher_id, event_type, previous_availability,
  resulting_availability, source_type, source_id, safe_metadata)
SELECT id, sqlc.arg(event_type), 'RESERVED', availability, sqlc.arg(source_type),
  sqlc.arg(payment_attempt_id)::uuid::text, jsonb_build_object('reservationId', reservation_id)
FROM freed;

-- name: LockReservedVouchers :many
-- An order holds vouchers through one payment attempt at a time.
SELECT i.voucher_id FROM inventory_reservation r
JOIN inventory_reservation_item i ON i.reservation_id = r.id
WHERE r.order_id = $1 AND r.state = 'ACTIVE'
ORDER BY i.voucher_id FOR UPDATE OF r;

-- name: ConsumeReservation :exec
UPDATE inventory_reservation SET state = 'CONSUMED', version = version + 1, updated_at = now()
WHERE order_id = $1 AND state = 'ACTIVE';

-- name: SellVouchers :execrows
-- Gives each item of the order one voucher.
WITH pair AS (
  SELECT item.id AS item_id, chosen.voucher_id
  FROM unnest(sqlc.arg(voucher_ids)::uuid[]) WITH ORDINALITY AS chosen (voucher_id, place)
  JOIN order_item item ON item.order_id = sqlc.arg(order_id) AND item.position = chosen.place
), before AS (
  SELECT v.id, v.availability FROM voucher v JOIN pair ON pair.voucher_id = v.id
), sold AS (
  UPDATE voucher v SET availability = 'SOLD', version = v.version + 1, updated_at = now()
  FROM pair WHERE v.id = pair.voucher_id AND v.availability IN ('AVAILABLE', 'RESERVED')
  RETURNING v.id, pair.item_id
), allocated AS (
  INSERT INTO voucher_allocation (order_item_id, voucher_id)
  SELECT item_id, id FROM sold
)
INSERT INTO inventory_event (voucher_id, event_type, previous_availability,
  resulting_availability, source_type, source_id, safe_metadata)
SELECT sold.id, sqlc.arg(event_type), before.availability, 'SOLD', sqlc.arg(source_type),
  sqlc.arg(payment_attempt_id)::uuid::text,
  jsonb_build_object('orderId', sqlc.arg(order_id)::uuid,
    'freshAllocation', sqlc.arg(is_fresh)::bool)
FROM sold JOIN before ON before.id = sold.id;

-- name: ListSoldVouchers :many
SELECT item.id AS item_id, item.position, v.id, v.product_id, v.batch_id, v.crypto_version,
  b.encrypted_data_key, v.serial_ciphertext, v.serial_nonce, v.serial_auth_tag,
  v.pin_ciphertext, v.pin_nonce, v.pin_auth_tag
FROM order_item item
JOIN voucher_allocation a ON a.order_item_id = item.id
JOIN voucher v ON v.id = a.voucher_id
JOIN inventory_batch b ON b.id = v.batch_id
WHERE item.order_id = $1 AND item.fulfillment_state = 'COMPLETE'
ORDER BY item.position;
