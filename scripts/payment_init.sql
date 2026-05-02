-- =============================================================================
-- payment_init.sql — Applied to payment_db on first startup
-- =============================================================================

CREATE TABLE IF NOT EXISTS payments (
    id             TEXT        PRIMARY KEY,
    order_id       TEXT        NOT NULL,
    amount         BIGINT      NOT NULL,
    currency       TEXT        NOT NULL DEFAULT 'USD',
    customer_email TEXT        NOT NULL DEFAULT '',
    status         TEXT        NOT NULL DEFAULT 'success',
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_payments_amount ON payments (amount);
