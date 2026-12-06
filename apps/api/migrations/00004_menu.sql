-- +goose Up

-- One menu per restaurant. Names are Thai only (decided in Phase 1 planning).
CREATE TABLE menu_categories (
    id            UUID PRIMARY KEY,
    restaurant_id UUID NOT NULL REFERENCES restaurants(id),
    name          VARCHAR(100) NOT NULL,
    sort_order    INTEGER NOT NULL DEFAULT 0,
    is_active     BOOLEAN NOT NULL DEFAULT TRUE,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX uq_menu_categories_name ON menu_categories (restaurant_id, lower(name));

-- pricing_type: 'included' items are covered by the buffet package (price must be 0);
-- 'extra' items are charged on top. Prices include VAT and are stored unrounded.
CREATE TABLE menu_items (
    id            UUID PRIMARY KEY,
    restaurant_id UUID NOT NULL REFERENCES restaurants(id),
    category_id   UUID NOT NULL REFERENCES menu_categories(id),
    name          VARCHAR(150) NOT NULL,
    description   TEXT NOT NULL DEFAULT '',
    pricing_type  VARCHAR(10) NOT NULL DEFAULT 'included',
    price         NUMERIC(12,2) NOT NULL DEFAULT 0,
    image_file    VARCHAR(60),
    sort_order    INTEGER NOT NULL DEFAULT 0,
    is_active     BOOLEAN NOT NULL DEFAULT TRUE,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_menu_items_pricing CHECK (pricing_type IN ('included', 'extra')),
    CONSTRAINT chk_menu_items_price CHECK (price >= 0 AND price <= 1000000),
    CONSTRAINT chk_menu_items_included_free CHECK (pricing_type = 'extra' OR price = 0)
);
CREATE UNIQUE INDEX uq_menu_items_name ON menu_items (restaurant_id, category_id, lower(name));
CREATE INDEX idx_menu_items_category ON menu_items (category_id);

CREATE TRIGGER trg_menu_categories_updated_at BEFORE UPDATE ON menu_categories FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER trg_menu_items_updated_at BEFORE UPDATE ON menu_items FOR EACH ROW EXECUTE FUNCTION set_updated_at();

INSERT INTO permissions (code, description) VALUES
    ('menu.read',  'View menu categories and items'),
    ('menu.write', 'Create, edit and delete menu categories and items, and upload images');

INSERT INTO role_permissions (role_id, permission_code)
SELECT r.id, p.code FROM roles r JOIN permissions p ON p.code IN ('menu.read', 'menu.write')
WHERE (r.code IN ('owner', 'admin', 'manager'))
   OR (r.code IN ('cashier', 'staff', 'kitchen') AND p.code = 'menu.read');

-- +goose Down
DELETE FROM role_permissions WHERE permission_code IN ('menu.read', 'menu.write');
DELETE FROM permissions WHERE code IN ('menu.read', 'menu.write');
DROP TABLE IF EXISTS menu_items;
DROP TABLE IF EXISTS menu_categories;
