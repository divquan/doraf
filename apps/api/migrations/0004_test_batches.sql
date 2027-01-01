-- A test batch holds made-up vouchers, which only the agents selected for it can
-- sell. Nothing turns it back into real stock.
ALTER TABLE inventory_batch
    ADD COLUMN is_test boolean NOT NULL DEFAULT false,
    -- When an administrator took the unsold vouchers off sale for good.
    ADD COLUMN removed_at timestamptz;

CREATE TABLE inventory_batch_agent (
    batch_id uuid NOT NULL CONSTRAINT inventory_batch_agent_batch_id_fkey
        REFERENCES inventory_batch (id) ON UPDATE CASCADE ON DELETE RESTRICT,
    agent_id uuid NOT NULL CONSTRAINT inventory_batch_agent_agent_id_fkey
        REFERENCES agent (id) ON UPDATE CASCADE ON DELETE RESTRICT,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT inventory_batch_agent_pkey PRIMARY KEY (batch_id, agent_id)
);

CREATE INDEX inventory_batch_agent_agent_id_idx ON inventory_batch_agent (agent_id);
