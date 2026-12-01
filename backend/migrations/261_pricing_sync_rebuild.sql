SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '10min';

CREATE TABLE IF NOT EXISTS model_pricing_sync_upgrades (
    key TEXT PRIMARY KEY,
    applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    details JSONB NOT NULL
);

-- One-time reset, including historical manual opt-outs. Future explicit false
-- values remain protected. Never enable the task itself.
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM model_pricing_sync_upgrades WHERE key='enable_existing_auto_pricing') THEN
        WITH changed AS (
            UPDATE channel_model_pricing SET allow_auto_pricing=TRUE,updated_at=NOW()
            WHERE allow_auto_pricing=FALSE
            RETURNING id,channel_id,models
        ), touched AS (
            UPDATE channels SET updated_at=NOW() WHERE id IN (SELECT channel_id FROM changed)
        )
        INSERT INTO model_pricing_sync_upgrades(key,details)
        SELECT 'enable_existing_auto_pricing',jsonb_build_object('count',count(*),'previously_protected',COALESCE(jsonb_agg(to_jsonb(changed)),'[]'::jsonb)) FROM changed;
    END IF;
END $$;

-- Recover proven automatic range additions only. Unproven/manual mappings stay
-- untouched; discovery no longer mistakes them for a live upstream listing.
WITH additions AS (
    SELECT DISTINCT ON (a.id,m.key) a.id,m.key,m.value
    FROM model_pricing_sync_runs r
    CROSS JOIN LATERAL jsonb_array_elements(CASE WHEN jsonb_typeof(r.result->'range_updates')='array' THEN r.result->'range_updates' ELSE '[]'::jsonb END) u
    JOIN accounts a ON a.id=(u->>'account_id')::bigint
    CROSS JOIN LATERAL jsonb_each_text(CASE WHEN jsonb_typeof(u->'models')='object' THEN u->'models' ELSE '{}'::jsonb END) m
    WHERE u->>'status'='added' AND a.credentials->'model_mapping'->>m.key=m.value
    ORDER BY a.id,m.key,r.id DESC
), patches AS (
    SELECT id,jsonb_object_agg(key,value) AS models FROM additions GROUP BY id
)
UPDATE accounts a SET extra=jsonb_set(COALESCE(a.extra,'{}'::jsonb),'{pricing_sync_managed_models}',
    p.models || COALESCE(a.extra->'pricing_sync_managed_models','{}'::jsonb)),updated_at=NOW()
FROM patches p WHERE a.id=p.id AND NOT EXISTS (
    SELECT 1 FROM model_pricing_sync_upgrades WHERE key='recover_managed_ranges'
);
INSERT INTO model_pricing_sync_upgrades(key,details) VALUES('recover_managed_ranges','{}') ON CONFLICT DO NOTHING;
