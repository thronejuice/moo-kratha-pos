-- +goose Up

-- An order is one batch of dishes sent for a dining session. Items snapshot the name and price at order time.
CREATE TABLE orders (
    id                UUID PRIMARY KEY,
    restaurant_id     UUID NOT NULL REFERENCES restaurants(id),
    branch_id         UUID NOT NULL REFERENCES branches(id),
    dining_session_id UUID NOT NULL REFERENCES dining_sessions(id),
    order_number      VARCHAR(30) NOT NULL,
    source            VARCHAR(10) NOT NULL DEFAULT 'pos',
    status            VARCHAR(20) NOT NULL DEFAULT 'pending',
    note              TEXT NOT NULL DEFAULT '',
    created_by        UUID REFERENCES users(id),
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_orders_source CHECK (source IN ('pos', 'qr')),
    CONSTRAINT chk_orders_status CHECK (status IN ('pending', 'preparing', 'served', 'cancelled'))
);
CREATE UNIQUE INDEX uq_orders_number ON orders (branch_id, order_number);
CREATE INDEX idx_orders_session ON orders (dining_session_id);

CREATE TABLE order_items (
    id             UUID PRIMARY KEY,
    order_id       UUID NOT NULL REFERENCES orders(id),
    menu_item_id   UUID NOT NULL REFERENCES menu_items(id),
    item_name      VARCHAR(150) NOT NULL,
    pricing_type   VARCHAR(10) NOT NULL,
    unit_price     NUMERIC(12,2) NOT NULL,
    quantity       INTEGER NOT NULL,
    line_total     NUMERIC(12,2) NOT NULL,
    note           TEXT NOT NULL DEFAULT '',
    status         VARCHAR(20) NOT NULL DEFAULT 'pending',
    cancel_reason  TEXT,
    cancelled_by   UUID REFERENCES users(id),
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_order_items_pricing CHECK (pricing_type IN ('included', 'extra')),
    CONSTRAINT chk_order_items_status CHECK (status IN ('pending', 'preparing', 'served', 'cancelled')),
    CONSTRAINT chk_order_items_quantity CHECK (quantity >= 1 AND quantity <= 99),
    CONSTRAINT chk_order_items_price CHECK (unit_price >= 0 AND line_total >= 0)
);
CREATE INDEX idx_order_items_order ON order_items (order_id);
CREATE INDEX idx_order_items_menu_item ON order_items (menu_item_id);

CREATE TRIGGER trg_orders_updated_at BEFORE UPDATE ON orders FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER trg_order_items_updated_at BEFORE UPDATE ON order_items FOR EACH ROW EXECUTE FUNCTION set_updated_at();

INSERT INTO permissions (code, description) VALUES
    ('orders.read',   'View orders of a dining session'),
    ('orders.write',  'Create orders, change item status and cancel items that have not started'),
    ('orders.cancel', 'Cancel items already being prepared or served, and order after a session has expired');

INSERT INTO role_permissions (role_id, permission_code)
SELECT r.id, p.code FROM roles r JOIN permissions p ON p.code LIKE 'orders.%'
WHERE (r.code IN ('owner', 'admin', 'manager'))
   OR (r.code IN ('cashier', 'staff', 'kitchen') AND p.code IN ('orders.read', 'orders.write'));

-- +goose Down
DELETE FROM role_permissions WHERE permission_code LIKE 'orders.%';
DELETE FROM permissions WHERE code LIKE 'orders.%';
DROP TABLE IF EXISTS order_items;
DROP TABLE IF EXISTS orders;
