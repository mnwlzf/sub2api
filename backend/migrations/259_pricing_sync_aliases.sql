SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '10min';

CREATE TABLE IF NOT EXISTS model_pricing_sync_aliases (
    id BIGSERIAL PRIMARY KEY,
    platform TEXT NOT NULL DEFAULT '',
    source_model TEXT NOT NULL,
    reference_model TEXT NOT NULL,
    note TEXT NOT NULL DEFAULT '',
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    origin_run_id BIGINT REFERENCES model_pricing_sync_runs(id) ON DELETE SET NULL,
    created_by BIGINT REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT model_pricing_sync_aliases_source_not_blank CHECK (length(btrim(source_model)) > 0),
    CONSTRAINT model_pricing_sync_aliases_reference_not_blank CHECK (length(btrim(reference_model)) > 0),
    CONSTRAINT model_pricing_sync_aliases_source_different CHECK (lower(btrim(source_model)) <> lower(btrim(reference_model)) )
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_model_pricing_sync_aliases_source ON model_pricing_sync_aliases (lower(platform), lower(source_model));
CREATE INDEX IF NOT EXISTS idx_model_pricing_sync_aliases_reference ON model_pricing_sync_aliases (lower(reference_model));

COMMENT ON TABLE model_pricing_sync_aliases IS 'Administrator-maintained model name to existing pricing-card mappings; AI suggestions never write here automatically';

CREATE TABLE IF NOT EXISTS model_pricing_sync_reviews (
    run_id BIGINT NOT NULL REFERENCES model_pricing_sync_runs(id) ON DELETE CASCADE,
    platform TEXT NOT NULL,
    source_model TEXT NOT NULL,
    reference_model TEXT NOT NULL DEFAULT '',
    decision TEXT NOT NULL CHECK (decision IN ('approved', 'rejected')),
    note TEXT NOT NULL DEFAULT '',
    reviewed_by BIGINT REFERENCES users(id) ON DELETE SET NULL,
    reviewed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (run_id, platform, source_model)
);
