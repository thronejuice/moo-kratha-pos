-- +goose Up

-- Limits for orders placed by guests through a table QR code, adjustable per restaurant.
ALTER TABLE restaurants
    ADD COLUMN qr_max_item_quantity     INTEGER NOT NULL DEFAULT 10,
    ADD COLUMN qr_max_pending_items     INTEGER NOT NULL DEFAULT 30,
    ADD COLUMN qr_cancel_window_seconds INTEGER NOT NULL DEFAULT 60,
    ADD CONSTRAINT chk_restaurants_qr_limits CHECK (
        qr_max_item_quantity BETWEEN 1 AND 99
        AND qr_max_pending_items BETWEEN 1 AND 500
        AND qr_cancel_window_seconds BETWEEN 0 AND 3600);

-- One row per accepted guest submit. A repeated Idempotency-Key for the same session returns the stored order
-- instead of creating a second one; the hash catches a key reused for a different basket.
CREATE TABLE order_requests (
    dining_session_id UUID NOT NULL REFERENCES dining_sessions(id),
    idempotency_key   UUID NOT NULL,
    request_hash      CHAR(64) NOT NULL,
    order_id          UUID NOT NULL REFERENCES orders(id),
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (dining_session_id, idempotency_key)
);

-- +goose Down
DROP TABLE IF EXISTS order_requests;
ALTER TABLE restaurants
    DROP CONSTRAINT IF EXISTS chk_restaurants_qr_limits,
    DROP COLUMN IF EXISTS qr_max_item_quantity,
    DROP COLUMN IF EXISTS qr_max_pending_items,
    DROP COLUMN IF EXISTS qr_cancel_window_seconds;
