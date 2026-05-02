-- =============================================================================
-- order_notify.sql — Applied to order_db on first startup
-- =============================================================================

CREATE TABLE IF NOT EXISTS orders (
    id             TEXT        PRIMARY KEY,
    customer_id    TEXT        NOT NULL,
    customer_email TEXT        NOT NULL DEFAULT '',
    amount         BIGINT      NOT NULL,
    currency       TEXT        NOT NULL DEFAULT 'USD',
    status         TEXT        NOT NULL DEFAULT 'pending',
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_orders_customer_status ON orders (customer_id, status);

-- NOTIFY function: fires on INSERT and UPDATE
CREATE OR REPLACE FUNCTION notify_order_update()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    PERFORM pg_notify('order_updates', row_to_json(NEW)::text);
    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS order_update_trigger ON orders;
CREATE TRIGGER order_update_trigger
    AFTER INSERT OR UPDATE ON orders
    FOR EACH ROW
    EXECUTE FUNCTION notify_order_update();
