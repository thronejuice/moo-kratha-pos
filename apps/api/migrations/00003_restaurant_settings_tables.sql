-- +goose Up

-- Settings live on the restaurant (money rules) and branch (contact details).
-- Rates are percentages, e.g. 7.00 = 7%. Prices are VAT-inclusive (decided in Phase 1 planning).
ALTER TABLE restaurants
    ADD COLUMN vat_rate            NUMERIC(5,2) NOT NULL DEFAULT 7.00,
    ADD COLUMN service_charge_rate NUMERIC(5,2) NOT NULL DEFAULT 0.00,
    ADD COLUMN rounding_mode       VARCHAR(10)  NOT NULL DEFAULT 'none',
    ADD CONSTRAINT chk_restaurants_vat CHECK (vat_rate >= 0 AND vat_rate <= 100),
    ADD CONSTRAINT chk_restaurants_service CHECK (service_charge_rate >= 0 AND service_charge_rate <= 100),
    ADD CONSTRAINT chk_restaurants_rounding CHECK (rounding_mode IN ('none', 'baht'));

ALTER TABLE branches
    ADD COLUMN address TEXT        NOT NULL DEFAULT '',
    ADD COLUMN phone   VARCHAR(30) NOT NULL DEFAULT '';

CREATE TABLE zones (
    id            UUID PRIMARY KEY,
    restaurant_id UUID NOT NULL REFERENCES restaurants(id),
    branch_id     UUID NOT NULL REFERENCES branches(id),
    name          VARCHAR(100) NOT NULL,
    sort_order    INTEGER NOT NULL DEFAULT 0,
    is_active     BOOLEAN NOT NULL DEFAULT TRUE,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX uq_zones_branch_name ON zones (branch_id, lower(name));

CREATE TABLE tables (
    id            UUID PRIMARY KEY,
    restaurant_id UUID NOT NULL REFERENCES restaurants(id),
    branch_id     UUID NOT NULL REFERENCES branches(id),
    zone_id       UUID REFERENCES zones(id),
    code          VARCHAR(20) NOT NULL,
    seats         INTEGER NOT NULL DEFAULT 4,
    sort_order    INTEGER NOT NULL DEFAULT 0,
    is_active     BOOLEAN NOT NULL DEFAULT TRUE,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_tables_seats CHECK (seats >= 1 AND seats <= 100)
);
CREATE UNIQUE INDEX uq_tables_branch_code ON tables (branch_id, lower(code));
CREATE INDEX idx_tables_zone ON tables (zone_id);

CREATE TRIGGER trg_zones_updated_at BEFORE UPDATE ON zones FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER trg_tables_updated_at BEFORE UPDATE ON tables FOR EACH ROW EXECUTE FUNCTION set_updated_at();

INSERT INTO permissions (code, description) VALUES
    ('settings.read',  'View restaurant and branch settings'),
    ('settings.write', 'Change restaurant and branch settings'),
    ('tables.read',    'View zones and tables'),
    ('tables.write',   'Create, edit and delete zones and tables');

INSERT INTO role_permissions (role_id, permission_code)
SELECT r.id, p.code FROM roles r JOIN permissions p ON
    p.code IN ('settings.read', 'settings.write', 'tables.read', 'tables.write')
WHERE (r.code IN ('owner', 'admin'))
   OR (r.code = 'manager' AND p.code IN ('settings.read', 'tables.read', 'tables.write'))
   OR (r.code IN ('cashier', 'staff') AND p.code = 'tables.read');

-- +goose Down
DELETE FROM role_permissions WHERE permission_code IN ('settings.read', 'settings.write', 'tables.read', 'tables.write');
DELETE FROM permissions WHERE code IN ('settings.read', 'settings.write', 'tables.read', 'tables.write');
DROP TABLE IF EXISTS tables;
DROP TABLE IF EXISTS zones;
ALTER TABLE branches DROP COLUMN IF EXISTS phone, DROP COLUMN IF EXISTS address;
ALTER TABLE restaurants
    DROP CONSTRAINT IF EXISTS chk_restaurants_rounding,
    DROP CONSTRAINT IF EXISTS chk_restaurants_service,
    DROP CONSTRAINT IF EXISTS chk_restaurants_vat,
    DROP COLUMN IF EXISTS rounding_mode,
    DROP COLUMN IF EXISTS service_charge_rate,
    DROP COLUMN IF EXISTS vat_rate;
