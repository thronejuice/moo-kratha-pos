-- +goose Up

CREATE TABLE restaurants (
    id         UUID PRIMARY KEY,
    name       VARCHAR(255) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE branches (
    id            UUID PRIMARY KEY,
    restaurant_id UUID NOT NULL REFERENCES restaurants(id),
    name          VARCHAR(255) NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_branches_restaurant ON branches (restaurant_id);

-- Permissions are identified by code (e.g. users.write). Later phases add rows in their own migrations.
CREATE TABLE permissions (
    code        VARCHAR(100) PRIMARY KEY,
    description TEXT NOT NULL
);

CREATE TABLE roles (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code        VARCHAR(50) NOT NULL UNIQUE,
    name        VARCHAR(100) NOT NULL,
    rank        INTEGER NOT NULL, -- lower = more privileged; used for "cannot manage higher roles" rules
    is_system   BOOLEAN NOT NULL DEFAULT TRUE
);

CREATE TABLE role_permissions (
    role_id         UUID NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
    permission_code VARCHAR(100) NOT NULL REFERENCES permissions(code) ON DELETE CASCADE,
    PRIMARY KEY (role_id, permission_code)
);

CREATE TABLE users (
    id                     UUID PRIMARY KEY,
    restaurant_id          UUID NOT NULL REFERENCES restaurants(id),
    branch_id              UUID NOT NULL REFERENCES branches(id),
    username               VARCHAR(50) NOT NULL,
    display_name           VARCHAR(100) NOT NULL,
    password_hash          TEXT NOT NULL,
    is_active              BOOLEAN NOT NULL DEFAULT TRUE,
    failed_login_attempts  INTEGER NOT NULL DEFAULT 0,
    locked_until           TIMESTAMPTZ,
    last_login_at          TIMESTAMPTZ,
    created_at             TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at             TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_users_username CHECK (username = lower(username) AND username ~ '^[a-z0-9._-]{3,50}$')
);
CREATE UNIQUE INDEX uq_users_username ON users (username);
CREATE INDEX idx_users_restaurant ON users (restaurant_id, is_active);

CREATE TABLE user_roles (
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role_id UUID NOT NULL REFERENCES roles(id),
    PRIMARY KEY (user_id, role_id)
);
-- The API assigns exactly one role per user for now.
CREATE UNIQUE INDEX uq_user_roles_single ON user_roles (user_id);

-- Refresh tokens are stored only as SHA-256 hashes. family_id groups a rotation chain so that
-- reuse of an already-rotated token revokes the whole chain.
CREATE TABLE refresh_tokens (
    id          UUID PRIMARY KEY,
    user_id     UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    family_id   UUID NOT NULL,
    token_hash  BYTEA NOT NULL UNIQUE,
    expires_at  TIMESTAMPTZ NOT NULL,
    revoked_at  TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    user_agent  TEXT,
    ip          INET
);
CREATE INDEX idx_refresh_tokens_user ON refresh_tokens (user_id);
CREATE INDEX idx_refresh_tokens_family ON refresh_tokens (family_id);

CREATE TABLE audit_logs (
    id             UUID PRIMARY KEY,
    restaurant_id  UUID NOT NULL REFERENCES restaurants(id),
    branch_id      UUID REFERENCES branches(id),
    actor_user_id  UUID REFERENCES users(id),
    action         VARCHAR(100) NOT NULL,
    entity_type    VARCHAR(50) NOT NULL,
    entity_id      VARCHAR(100),
    before_data    JSONB,
    after_data     JSONB,
    ip             INET,
    user_agent     TEXT,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_audit_logs_restaurant_created ON audit_logs (restaurant_id, created_at DESC);
CREATE INDEX idx_audit_logs_entity ON audit_logs (entity_type, entity_id);

CREATE TRIGGER trg_restaurants_updated_at BEFORE UPDATE ON restaurants FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER trg_branches_updated_at BEFORE UPDATE ON branches FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER trg_users_updated_at BEFORE UPDATE ON users FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Seed: system roles and the permissions that exist in Phase 1 (see PLAN.md section 2 and README).
INSERT INTO permissions (code, description) VALUES
    ('users.read',  'View staff users'),
    ('users.write', 'Create, edit, deactivate users and reset passwords'),
    ('roles.read',  'View roles and their permissions'),
    ('audit.read',  'View the audit log');

INSERT INTO roles (code, name, rank) VALUES
    ('owner',   'Owner',   10),
    ('admin',   'Admin',   20),
    ('manager', 'Manager', 30),
    ('cashier', 'Cashier', 40),
    ('staff',   'Staff',   50),
    ('kitchen', 'Kitchen', 60);

INSERT INTO role_permissions (role_id, permission_code)
SELECT r.id, p.code FROM roles r JOIN permissions p ON
    (r.code IN ('owner', 'admin'))
 OR (r.code = 'manager' AND p.code = 'audit.read');

-- +goose Down
DROP TABLE IF EXISTS audit_logs;
DROP TABLE IF EXISTS refresh_tokens;
DROP TABLE IF EXISTS user_roles;
DROP TABLE IF EXISTS users;
DROP TABLE IF EXISTS role_permissions;
DROP TABLE IF EXISTS roles;
DROP TABLE IF EXISTS permissions;
DROP TABLE IF EXISTS branches;
DROP TABLE IF EXISTS restaurants;
