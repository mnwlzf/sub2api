-- Keep the periodic balance-reminder scan cheap as the user table grows.
-- These are partial covering indexes, built concurrently so deployments do not
-- block balance and profile writes while they are created.
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_users_balance_notify_candidates
    ON users (id)
    INCLUDE (
        balance,
        balance_notify_threshold,
        balance_notify_threshold_type,
        total_recharged,
        balance_notify_cycle_threshold,
        balance_notify_notified_at,
        balance_notify_lease_until
    )
    WHERE balance_notify_eligible_at IS NOT NULL
      AND balance_notify_enabled = true
      AND deleted_at IS NULL
      AND status = 'active';

CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_users_balance_notify_cycles
    ON users (id)
    INCLUDE (
        balance,
        balance_notify_threshold,
        balance_notify_threshold_type,
        total_recharged
    )
    WHERE balance_notify_cycle_key IS NOT NULL
      AND deleted_at IS NULL;

-- The old narrow index is now covered by idx_users_balance_notify_candidates.
DROP INDEX CONCURRENTLY IF EXISTS idx_users_balance_notify_eligible;
