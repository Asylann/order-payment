CREATE TABLE IF NOT EXISTS payments (
    id         TEXT        PRIMARY KEY,
    order_id   TEXT        NOT NULL,
    amount     BIGINT      NOT NULL,
    currency   TEXT        NOT NULL DEFAULT 'USD',
    status     TEXT        NOT NULL DEFAULT 'success',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Index for amount-range filter queries
CREATE INDEX IF NOT EXISTS idx_payments_amount ON payments (amount);
