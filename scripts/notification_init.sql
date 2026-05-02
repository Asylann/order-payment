-- =============================================================================
-- notification_init.sql — Applied to notification_db on first startup
-- =============================================================================

-- Stores message_ids of successfully processed events.
-- message_id is the payment UUID — serves as the idempotency primary key.
CREATE TABLE IF NOT EXISTS processed_messages (
    message_id   TEXT        PRIMARY KEY,
    processed_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
