-- name: OpenWallet :exec
INSERT INTO wallet_account (agent_id, updated_at) VALUES ($1, now())
ON CONFLICT (agent_id) DO NOTHING;

-- name: CreditSale :exec
INSERT INTO ledger_entry (wallet_account_id, order_id, payment_attempt_id, type,
  amount_minor, source_type, source_id)
SELECT w.id, sqlc.arg(order_id)::uuid, sqlc.arg(payment_attempt_id)::uuid, 'SALE_CREDIT',
  sqlc.arg(amount_minor), 'ORDER_SALE', sqlc.arg(order_id)::uuid::text
FROM wallet_account w WHERE w.agent_id = sqlc.arg(agent_id);

-- name: GetBalance :one
-- Zeros for an agent who has no wallet yet.
SELECT
  COALESCE((SELECT sum(l.amount_minor) FROM ledger_entry l JOIN wallet_account w ON w.id = l.wallet_account_id
    WHERE w.agent_id = $1), 0)::bigint AS ledger,
  COALESCE((SELECT sum(h.amount_minor) FROM wallet_hold h JOIN wallet_account w ON w.id = h.wallet_account_id
    WHERE w.agent_id = $1 AND h.state = 'ACTIVE'), 0)::bigint AS held;

-- name: CountEntries :one
SELECT count(*) FROM ledger_entry l JOIN wallet_account w ON w.id = l.wallet_account_id
WHERE w.agent_id = $1 AND (sqlc.narg(type)::text IS NULL OR l.type = sqlc.narg(type)::text::ledger_entry_type);

-- name: ListEntries :many
SELECT l.id, l.type, l.amount_minor::text AS amount_minor, l.currency, l.created_at,
  o.public_reference
FROM ledger_entry l
JOIN wallet_account w ON w.id = l.wallet_account_id
LEFT JOIN "order" o ON o.id = l.order_id
WHERE w.agent_id = $1 AND (sqlc.narg(type)::text IS NULL OR l.type = sqlc.narg(type)::text::ledger_entry_type)
ORDER BY l.created_at DESC, l.type, l.id
LIMIT sqlc.arg(size)::int OFFSET sqlc.arg(skip)::bigint;

-- name: GetAgentStatus :one
SELECT status FROM agent WHERE id = $1;

-- name: LockAgent :exec
SELECT FROM agent WHERE id = $1 FOR NO KEY UPDATE;

-- name: GetDestination :one
-- Only an account on the agent's registered number counts.
SELECT r.id, r.network, COALESCE(r.account_name, '')::text AS account_name, r.phone_mask, r.created_at
FROM transfer_recipient r JOIN agent a ON a.id = r.agent_id AND a.phone_fingerprint = r.phone_fingerprint
WHERE r.agent_id = $1 AND r.active
ORDER BY r.created_at DESC LIMIT 1;

-- name: RetireDestinations :exec
UPDATE transfer_recipient SET active = false, updated_at = now() WHERE agent_id = $1 AND active;

-- name: SaveDestination :execrows
-- Paystack gives the same recipient again for the same account. No row means
-- that another agent has it.
INSERT INTO transfer_recipient (agent_id, network, account_name, phone_ciphertext,
  phone_fingerprint, phone_mask, recipient_code, updated_at)
VALUES ($1, $2, sqlc.arg(account_name)::text, $3, $4, $5, $6, now())
ON CONFLICT (recipient_code) DO UPDATE SET active = true, account_name = excluded.account_name,
  updated_at = now()
WHERE transfer_recipient.agent_id = excluded.agent_id;

-- name: LockWallet :one
-- Withdrawals of one agent take turns here. A sale can still be credited.
SELECT id FROM wallet_account WHERE agent_id = $1 FOR NO KEY UPDATE;

-- name: CreateWithdrawal :one
INSERT INTO withdrawal (agent_id, wallet_account_id, transfer_recipient_id, destination_mask,
  network, net_amount_minor, fee_amount_minor, hold_amount_minor, updated_at)
VALUES ($1, $2, sqlc.arg(transfer_recipient_id)::uuid, $3, $4, sqlc.arg(net), sqlc.arg(fee),
  sqlc.arg(net)::bigint + sqlc.arg(fee)::bigint, now())
RETURNING id, state, net_amount_minor::text AS net_amount_minor,
  fee_amount_minor::text AS fee_amount_minor, hold_amount_minor::text AS hold_amount_minor,
  destination_mask, network, requested_at;

-- name: HasOpenManualPayout :one
SELECT EXISTS (SELECT FROM withdrawal WHERE agent_id = $1 AND state = 'AWAITING_MANUAL_PAYMENT');

-- name: CreateManualPayout :one
INSERT INTO withdrawal (agent_id, wallet_account_id, destination_mask, network, net_amount_minor,
  fee_amount_minor, hold_amount_minor, state, payout_method, approved_by_id, decision_reason,
  decided_at, updated_at)
VALUES ($1, $2, sqlc.arg(destination), 'OTHER', sqlc.arg(net), sqlc.arg(fee),
  sqlc.arg(net)::bigint + sqlc.arg(fee)::bigint, 'AWAITING_MANUAL_PAYMENT', 'MANUAL',
  sqlc.arg(staff_id)::uuid, sqlc.arg(reason)::text, now(), now())
RETURNING id;

-- name: CreateHold :exec
INSERT INTO wallet_hold (wallet_account_id, withdrawal_id, amount_minor)
SELECT w.wallet_account_id, w.id, w.hold_amount_minor FROM withdrawal w WHERE w.id = $1;

-- name: ListAgentWithdrawals :many
SELECT id, state, payout_method, manual_reference, net_amount_minor::text AS net_amount_minor,
  fee_amount_minor::text AS fee_amount_minor, hold_amount_minor::text AS hold_amount_minor,
  destination_mask, network, requested_at, decided_at, decision_reason
FROM withdrawal WHERE agent_id = $1
ORDER BY requested_at DESC, id LIMIT 100;

-- name: ListWithdrawals :many
SELECT w.id, w.state, w.payout_method, w.net_amount_minor::text AS net_amount_minor,
  w.fee_amount_minor::text AS fee_amount_minor, w.hold_amount_minor::text AS hold_amount_minor,
  w.destination_mask, w.network, w.requested_at, w.decision_reason, w.manual_paid_at,
  w.manual_reference, a.id AS agent_id, a.name AS agent_name, a.phone_mask AS agent_phone_mask,
  a.status AS agent_status, u.display_name AS manual_paid_by_name,
  t.provider_status AS transfer_status, t.updated_at AS transfer_updated_at
FROM withdrawal w
JOIN agent a ON a.id = w.agent_id
LEFT JOIN internal_user u ON u.id = w.manual_paid_by_id
LEFT JOIN transfer_attempt t ON t.withdrawal_id = w.id
ORDER BY w.requested_at DESC, w.id LIMIT 100;

-- name: LockWithdrawal :one
SELECT w.id, w.agent_id, w.wallet_account_id, w.net_amount_minor, w.fee_amount_minor, w.currency,
  w.state, w.manual_paid_at, h.state AS hold_state
FROM withdrawal w JOIN wallet_hold h ON h.withdrawal_id = w.id
WHERE w.id = $1 FOR UPDATE;

-- name: GetWithdrawal :one
SELECT id, agent_id, wallet_account_id, destination_mask, network,
  net_amount_minor::text AS net_amount_minor, fee_amount_minor::text AS fee_amount_minor,
  hold_amount_minor::text AS hold_amount_minor, currency, state, payout_method, approved_by_id,
  manual_paid_by_id, manual_paid_at, manual_reference, decision_reason, requested_at, decided_at,
  created_at, updated_at
FROM withdrawal WHERE withdrawal.id = $1;

-- name: DecideWithdrawal :exec
UPDATE withdrawal SET state = $2, payout_method = $3, approved_by_id = sqlc.arg(staff_id)::uuid,
  decision_reason = sqlc.arg(reason)::text, decided_at = now(), updated_at = now()
WHERE id = $1;

-- name: SetState :exec
UPDATE withdrawal SET state = $2, decision_reason = COALESCE(sqlc.narg(reason), decision_reason),
  updated_at = now()
WHERE id = $1;

-- name: RecordManualPayout :exec
UPDATE withdrawal SET state = 'SUCCESS', manual_paid_by_id = sqlc.arg(staff_id)::uuid,
  manual_paid_at = now(), manual_reference = sqlc.arg(reference)::text,
  decision_reason = COALESCE(sqlc.narg(reason), decision_reason), updated_at = now()
WHERE id = $1;

-- name: ReleaseHold :exec
UPDATE wallet_hold SET state = 'RELEASED', released_at = now()
WHERE withdrawal_id = $1 AND state = 'ACTIVE';

-- name: ConsumeHold :exec
UPDATE wallet_hold SET state = 'CONSUMED', consumed_at = now()
WHERE withdrawal_id = $1 AND state = 'ACTIVE';

-- name: DebitPayout :exec
INSERT INTO ledger_entry (wallet_account_id, type, amount_minor, currency, source_type, source_id)
SELECT w.wallet_account_id, entry.type::ledger_entry_type, entry.amount, w.currency, entry.source, w.id::text
FROM withdrawal w, LATERAL (VALUES
  ('PAYOUT_DEBIT', -w.net_amount_minor, 'WITHDRAWAL_PAYOUT'),
  ('PAYOUT_FEE_DEBIT', -w.fee_amount_minor, 'WITHDRAWAL_FEE')
) AS entry (type, amount, source)
WHERE w.id = $1;

-- name: CreditReturnedPayout :exec
INSERT INTO ledger_entry (wallet_account_id, type, amount_minor, currency, source_type, source_id)
SELECT w.wallet_account_id, 'PAYOUT_COMPENSATION_CREDIT', w.net_amount_minor, w.currency,
  'WITHDRAWAL_REVERSAL', w.id::text
FROM withdrawal w WHERE w.id = $1;

-- name: GetRecipientCode :one
-- The NestJS API did not save the recipient, but it was the newest one then.
SELECT r.recipient_code FROM withdrawal w JOIN transfer_recipient r ON r.agent_id = w.agent_id
WHERE w.id = $1 AND (r.id = w.transfer_recipient_id
  OR w.transfer_recipient_id IS NULL AND r.created_at <= w.requested_at)
ORDER BY r.created_at DESC LIMIT 1;

-- name: CreateTransfer :exec
INSERT INTO transfer_attempt (withdrawal_id, provider_reference, recipient_code, provider_status, updated_at)
VALUES ($1, $2, $3, 'submitting', now());

-- name: GetTransfer :one
SELECT t.provider_reference, t.recipient_code, t.transfer_code, t.provider_status, w.state,
  w.net_amount_minor
FROM transfer_attempt t JOIN withdrawal w ON w.id = t.withdrawal_id
WHERE t.withdrawal_id = $1;

-- name: FindTransfer :one
SELECT withdrawal_id FROM transfer_attempt WHERE provider_reference = $1;

-- name: SetTransfer :exec
UPDATE transfer_attempt SET provider_status = $2,
  transfer_code = COALESCE(sqlc.narg(transfer_code), transfer_code), updated_at = now()
WHERE withdrawal_id = $1;

-- name: ClaimTransferToCheck :one
-- One that Paystack may still change, asked about less and less often. Even a
-- paid one can come back, so for a week it is asked about whenever its age has
-- doubled.
UPDATE transfer_attempt SET updated_at = now()
WHERE id = (
  SELECT t.id FROM transfer_attempt t
  WHERE t.updated_at <= now() - greatest(make_interval(secs => sqlc.arg(least_seconds)::float8),
      CASE t.provider_status WHEN 'success' THEN t.updated_at - t.created_at ELSE (now() - t.created_at) / 10 END)
    AND t.provider_status NOT IN ('failed', 'reversed', 'abandoned', 'rejected', 'blocked')
    AND (t.provider_status <> 'success' OR t.updated_at < t.created_at + interval '7 days')
  ORDER BY t.updated_at LIMIT 1 FOR UPDATE SKIP LOCKED
)
RETURNING withdrawal_id;
