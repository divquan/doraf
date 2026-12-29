-- name: ListAvailable :many
SELECT code, name, scope_disclosure, disclosure_version
FROM product
WHERE status = 'ACTIVE'
ORDER BY display_order;

-- name: UpsertProduct :exec
INSERT INTO product (code, name, scope_disclosure, display_order, updated_at)
VALUES ($1, $2, $3, $4, now())
ON CONFLICT (code) DO UPDATE SET
  name = excluded.name,
  scope_disclosure = excluded.scope_disclosure,
  display_order = excluded.display_order,
  updated_at = now();
