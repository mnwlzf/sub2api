SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '10min';

-- Existing prices remain protected until an administrator explicitly opts in.
ALTER TABLE channel_model_pricing
    ADD COLUMN IF NOT EXISTS allow_auto_pricing BOOLEAN NOT NULL DEFAULT FALSE;

CREATE TABLE IF NOT EXISTS model_pricing_sync_fx_rate (
    id SMALLINT PRIMARY KEY CHECK (id = 1),
    rate NUMERIC(18, 8) NOT NULL CHECK (rate > 0),
    source TEXT NOT NULL,
    rate_date DATE NOT NULL,
    fetched_at TIMESTAMPTZ NOT NULL
);
