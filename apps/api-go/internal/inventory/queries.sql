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
  uploaded_by_actor_id)
VALUES (sqlc.arg(id), sqlc.arg(product_id), sqlc.arg(vendor_name),
  sqlc.arg(vendor_reference), sqlc.arg(acquisition_date)::text::date,
  sqlc.arg(unit_acquisition_cost_minor), sqlc.arg(voucher_count),
  sqlc.arg(voucher_count), sqlc.arg(encrypted_data_key), sqlc.arg(key_version),
  sqlc.arg(crypto_version), sqlc.arg(uploaded_by_actor_id));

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
SELECT p.id, p.code, p.name, p.status, count(v.id) AS total,
  count(v.id) FILTER (WHERE v.availability = 'AVAILABLE') AS available,
  count(v.id) FILTER (WHERE v.availability = 'RESERVED') AS reserved,
  count(v.id) FILTER (WHERE v.availability = 'SOLD') AS sold,
  count(v.id) FILTER (WHERE v.availability = 'QUARANTINED') AS quarantined,
  count(v.id) FILTER (WHERE v.availability = 'VOID') AS void,
  count(v.id) FILTER (WHERE v.dispute_disposition = 'REPLACED') AS replaced,
  count(v.id) FILTER (WHERE v.dispute_disposition = 'REFUNDED') AS refunded
FROM product p
LEFT JOIN voucher v ON v.product_id = p.id
GROUP BY p.id
ORDER BY p.display_order, p.name;

-- name: ListBatches :many
-- The newest batches, or one batch.
SELECT b.id, b.product_id, p.code AS product_code, p.name AS product_name,
  b.vendor_name, b.vendor_reference,
  to_char(b.acquisition_date, 'YYYY-MM-DD')::text AS acquisition_date,
  b.unit_acquisition_cost_minor, b.currency, b.source_row_count,
  b.accepted_row_count, b.imported_at, u.display_name AS uploader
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
