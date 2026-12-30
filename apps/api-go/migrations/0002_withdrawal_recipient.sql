-- A withdrawal is paid to the account it was requested for, even when the agent
-- chooses another account before an administrator approves it. Null only for
-- withdrawals that the NestJS API created.
ALTER TABLE withdrawal ADD COLUMN transfer_recipient_id uuid
    CONSTRAINT withdrawal_transfer_recipient_id_fkey
    REFERENCES transfer_recipient (id) ON UPDATE CASCADE ON DELETE RESTRICT;

CREATE OR REPLACE FUNCTION protect_withdrawal_financial_snapshot() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
  IF NEW.agent_id <> OLD.agent_id
    OR NEW.wallet_account_id <> OLD.wallet_account_id
    OR NEW.transfer_recipient_id IS DISTINCT FROM OLD.transfer_recipient_id
    OR NEW.destination_mask <> OLD.destination_mask
    OR NEW.network <> OLD.network
    OR NEW.net_amount_minor <> OLD.net_amount_minor
    OR NEW.fee_amount_minor <> OLD.fee_amount_minor
    OR NEW.hold_amount_minor <> OLD.hold_amount_minor
    OR NEW.currency <> OLD.currency
  THEN
    RAISE EXCEPTION 'withdrawal financial snapshots cannot be changed';
  END IF;
  RETURN NEW;
END;
$$;
