-- +goose Up

-- Buffet packages. price is the adult price per head, VAT included, stored unrounded.
-- warning_offsets_minutes: minutes before the session ends at which warnings fire, e.g. [15, 5].
CREATE TABLE packages (
    id                      UUID PRIMARY KEY,
    restaurant_id           UUID NOT NULL REFERENCES restaurants(id),
    name                    VARCHAR(100) NOT NULL,
    description             TEXT NOT NULL DEFAULT '',
    price                   NUMERIC(12,2) NOT NULL,
    duration_minutes        INTEGER NOT NULL,
    warning_offsets_minutes JSONB NOT NULL DEFAULT '[]',
    sort_order              INTEGER NOT NULL DEFAULT 0,
    is_active               BOOLEAN NOT NULL DEFAULT TRUE,
    created_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_packages_price CHECK (price >= 0 AND price <= 1000000),
    CONSTRAINT chk_packages_duration CHECK (duration_minutes >= 15 AND duration_minutes <= 720),
    CONSTRAINT chk_packages_warnings CHECK (jsonb_typeof(warning_offsets_minutes) = 'array')
);
CREATE UNIQUE INDEX uq_packages_name ON packages (restaurant_id, lower(name));

-- Which "included" menu items a package allows. Config only (not usage), so it cascades.
CREATE TABLE package_items (
    package_id   UUID NOT NULL REFERENCES packages(id) ON DELETE CASCADE,
    menu_item_id UUID NOT NULL REFERENCES menu_items(id) ON DELETE CASCADE,
    PRIMARY KEY (package_id, menu_item_id)
);
CREATE INDEX idx_package_items_item ON package_items (menu_item_id);

-- Guest types price a guest as a percentage of the package price: 100 = full, 50 = half, 0 = free.
-- Height bounds (cm) are optional: min inclusive, max exclusive. A type without bounds (e.g. adult) applies to anyone.
CREATE TABLE guest_types (
    id             UUID PRIMARY KEY,
    restaurant_id  UUID NOT NULL REFERENCES restaurants(id),
    name           VARCHAR(100) NOT NULL,
    price_percent  NUMERIC(5,2) NOT NULL,
    min_height_cm  INTEGER,
    max_height_cm  INTEGER,
    sort_order     INTEGER NOT NULL DEFAULT 0,
    is_active      BOOLEAN NOT NULL DEFAULT TRUE,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_guest_types_percent CHECK (price_percent >= 0 AND price_percent <= 100),
    CONSTRAINT chk_guest_types_height CHECK (
        (min_height_cm IS NULL OR (min_height_cm >= 0 AND min_height_cm <= 300))
        AND (max_height_cm IS NULL OR (max_height_cm >= 1 AND max_height_cm <= 300))
        AND (min_height_cm IS NULL OR max_height_cm IS NULL OR max_height_cm > min_height_cm)
    )
);
CREATE UNIQUE INDEX uq_guest_types_name ON guest_types (restaurant_id, lower(name));

CREATE TRIGGER trg_packages_updated_at BEFORE UPDATE ON packages FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER trg_guest_types_updated_at BEFORE UPDATE ON guest_types FOR EACH ROW EXECUTE FUNCTION set_updated_at();

INSERT INTO permissions (code, description) VALUES
    ('packages.read',  'View buffet packages and guest types, and calculate price quotes'),
    ('packages.write', 'Create, edit and delete buffet packages and guest types');

INSERT INTO role_permissions (role_id, permission_code)
SELECT r.id, p.code FROM roles r JOIN permissions p ON p.code IN ('packages.read', 'packages.write')
WHERE (r.code IN ('owner', 'admin', 'manager'))
   OR (r.code IN ('cashier', 'staff') AND p.code = 'packages.read');

-- +goose Down
DELETE FROM role_permissions WHERE permission_code IN ('packages.read', 'packages.write');
DELETE FROM permissions WHERE code IN ('packages.read', 'packages.write');
DROP TABLE IF EXISTS guest_types;
DROP TABLE IF EXISTS package_items;
DROP TABLE IF EXISTS packages;
