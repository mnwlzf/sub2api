-- Balance reminder rollout: default-on preference, reminder-cycle state and an
-- administrator-visible delivery ledger.
--
-- This migration is the one-time transition from "feature did not exist" to
-- "enabled by default". Do not repeat the preference UPDATE in application
-- startup code: after this migration a false value is an explicit user choice.
ALTER TABLE users
    ALTER COLUMN balance_notify_enabled SET DEFAULT true;

UPDATE users
SET balance_notify_enabled = true
WHERE balance_notify_enabled IS DISTINCT FROM true;

-- A user who has never used balance-funded quota must not receive low-balance
-- reminders merely because registration defaults are enabled.
ALTER TABLE users ADD COLUMN IF NOT EXISTS balance_notify_eligible_at TIMESTAMPTZ;
ALTER TABLE users ADD COLUMN IF NOT EXISTS balance_notify_cycle_threshold DECIMAL(20, 8);
ALTER TABLE users ADD COLUMN IF NOT EXISTS balance_notify_cycle_key VARCHAR(80);
ALTER TABLE users ADD COLUMN IF NOT EXISTS balance_notify_notified_at TIMESTAMPTZ;
ALTER TABLE users ADD COLUMN IF NOT EXISTS balance_notify_lease_until TIMESTAMPTZ;

-- Only balance-funded usage makes a user eligible. Subscription-funded usage
-- has billing_type = 1 and must not opt the user into wallet-balance alerts.
UPDATE users AS u
SET balance_notify_eligible_at = usage.first_used_at
FROM (
    SELECT user_id, MIN(created_at) AS first_used_at
    FROM usage_logs
    WHERE billing_type = 0 AND actual_cost > 0
    GROUP BY user_id
) AS usage
WHERE u.id = usage.user_id
  AND u.balance_notify_eligible_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_users_balance_notify_eligible
    ON users (id)
    WHERE balance_notify_eligible_at IS NOT NULL
      AND balance_notify_enabled = true
      AND deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS balance_notify_email_logs (
    id              BIGSERIAL PRIMARY KEY,
    user_id         BIGINT REFERENCES users(id) ON DELETE SET NULL,
    username        VARCHAR(100) NOT NULL DEFAULT '',
    account_email   VARCHAR(255) NOT NULL DEFAULT '',
    recipient_email VARCHAR(255) NOT NULL,
    balance         DECIMAL(20, 8) NOT NULL DEFAULT 0,
    threshold       DECIMAL(20, 8) NOT NULL DEFAULT 0,
    threshold_type  VARCHAR(20) NOT NULL DEFAULT 'fixed',
    trigger_source  VARCHAR(20) NOT NULL,
    status          VARCHAR(20) NOT NULL,
    subject         VARCHAR(500) NOT NULL DEFAULT '',
    body            TEXT NOT NULL DEFAULT '',
    error_message   TEXT NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    sent_at         TIMESTAMPTZ NULL
);

CREATE INDEX IF NOT EXISTS idx_balance_notify_email_logs_created
    ON balance_notify_email_logs (created_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS idx_balance_notify_email_logs_user
    ON balance_notify_email_logs (user_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_balance_notify_email_logs_status
    ON balance_notify_email_logs (status, created_at DESC);
