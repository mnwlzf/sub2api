SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '10min';

-- New prices allow automatic recalculation by default. Preserve saved choices,
-- including explicit protection; this does not enable the synchronization task.
ALTER TABLE channel_model_pricing
    ALTER COLUMN allow_auto_pricing SET DEFAULT TRUE;
