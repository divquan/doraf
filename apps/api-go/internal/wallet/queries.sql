-- name: OpenWallet :exec
INSERT INTO wallet_account (agent_id, updated_at) VALUES ($1, now())
ON CONFLICT (agent_id) DO NOTHING;

-- name: CreditSale :exec
INSERT INTO ledger_entry (wallet_account_id, order_id, payment_attempt_id, type,
  amount_minor, source_type, source_id)
SELECT w.id, sqlc.arg(order_id)::uuid, sqlc.arg(payment_attempt_id)::uuid, 'SALE_CREDIT',
  sqlc.arg(amount_minor), 'ORDER_SALE', sqlc.arg(order_id)::uuid::text
FROM wallet_account w WHERE w.agent_id = sqlc.arg(agent_id);
