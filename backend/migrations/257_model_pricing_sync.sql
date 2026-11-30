SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '10min';

CREATE TABLE IF NOT EXISTS model_pricing_sync_config (
    id SMALLINT PRIMARY KEY CHECK (id = 1),
    config JSONB NOT NULL DEFAULT '{"enabled":false,"interval_minutes":360,"auto_create":true,"update_existing":true,"group_ids":[],"locked_models":[]}',
    revision BIGINT NOT NULL DEFAULT 0,
    next_run_at TIMESTAMPTZ,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
INSERT INTO model_pricing_sync_config (id) VALUES (1) ON CONFLICT DO NOTHING;

CREATE TABLE IF NOT EXISTS model_pricing_sync_runs (
    id BIGSERIAL PRIMARY KEY,
    status TEXT NOT NULL DEFAULT 'running',
    cancel_requested BOOLEAN NOT NULL DEFAULT FALSE,
    preview BOOLEAN NOT NULL DEFAULT FALSE,
    started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    finished_at TIMESTAMPTZ,
    heartbeat_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    result JSONB NOT NULL DEFAULT '{}'
);
CREATE INDEX IF NOT EXISTS idx_model_pricing_sync_runs_started ON model_pricing_sync_runs (started_at DESC);

CREATE TABLE IF NOT EXISTS model_pricing_sync_account_snapshots (
    account_id BIGINT PRIMARY KEY REFERENCES accounts(id) ON DELETE CASCADE,
    identity_hash TEXT NOT NULL,
    models JSONB NOT NULL,
    synced_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS model_pricing_sync_managed_models (
    channel_id BIGINT NOT NULL REFERENCES channels(id) ON DELETE CASCADE,
    platform TEXT NOT NULL,
    model TEXT NOT NULL,
    price_model TEXT NOT NULL,
    source TEXT NOT NULL,
    price_fingerprint TEXT NOT NULL DEFAULT '',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (channel_id, platform, model)
);

COMMENT ON TABLE model_pricing_sync_config IS 'Optional model/channel pricing sync; disabled until an administrator enables it';
COMMENT ON TABLE model_pricing_sync_runs IS 'Durable sync progress, preview and execution results; no credentials or upstream response bodies';
