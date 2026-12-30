-- An administrator can pay an agent without Mobile Money. The payout then says
-- in destination_mask how it was paid, and has no network.
ALTER TABLE withdrawal DROP CONSTRAINT withdrawal_network_allowed,
    ADD CONSTRAINT withdrawal_network_allowed
        CHECK (network IN ('MTN', 'TELECEL', 'AIRTELTIGO')
            OR (network = 'OTHER' AND payout_method = 'MANUAL'));
