-- +goose Up
ALTER TABLE orders DROP CONSTRAINT chk_orders_status,
    ADD CONSTRAINT chk_orders_status CHECK (status IN ('pending', 'preparing', 'ready', 'served', 'cancelled'));
ALTER TABLE order_items DROP CONSTRAINT chk_order_items_status,
    ADD CONSTRAINT chk_order_items_status CHECK (status IN ('pending', 'preparing', 'ready', 'served', 'cancelled')),
    -- when the kitchen took it; a cancelled item that has one was already being made
    ADD COLUMN started_at TIMESTAMPTZ;
-- which kitchen station makes the category's dishes; empty = every station
ALTER TABLE menu_categories ADD COLUMN station VARCHAR(30) NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE menu_categories DROP COLUMN station;
UPDATE order_items SET status = 'preparing' WHERE status = 'ready';
UPDATE orders SET status = 'preparing' WHERE status = 'ready';
ALTER TABLE order_items DROP COLUMN started_at,
    DROP CONSTRAINT chk_order_items_status,
    ADD CONSTRAINT chk_order_items_status CHECK (status IN ('pending', 'preparing', 'served', 'cancelled'));
ALTER TABLE orders DROP CONSTRAINT chk_orders_status,
    ADD CONSTRAINT chk_orders_status CHECK (status IN ('pending', 'preparing', 'served', 'cancelled'));
