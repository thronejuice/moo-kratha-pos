-- +goose Up

-- Per-branch, per-day running numbers for human-readable documents (S-20261206-0001).
CREATE TABLE document_counters (
    branch_id  UUID NOT NULL REFERENCES branches(id),
    kind       VARCHAR(20) NOT NULL,
    day        DATE NOT NULL,
    last_value INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (branch_id, kind, day)
);

ALTER TABLE restaurants ADD COLUMN require_cleaning BOOLEAN NOT NULL DEFAULT TRUE;
-- Set when a table is released and waits to be cleaned; NULL otherwise.
ALTER TABLE tables ADD COLUMN cleaning_since TIMESTAMPTZ;

-- A dining session is one party at one table. Package and price are snapshotted so later menu edits never change a bill.
CREATE TABLE dining_sessions (
    id                      UUID PRIMARY KEY,
    restaurant_id           UUID NOT NULL REFERENCES restaurants(id),
    branch_id               UUID NOT NULL REFERENCES branches(id),
    table_id                UUID NOT NULL REFERENCES tables(id),
    session_number          VARCHAR(30) NOT NULL,
    package_id              UUID NOT NULL REFERENCES packages(id),
    package_name            VARCHAR(255) NOT NULL,
    package_price           NUMERIC(12,2) NOT NULL,
    started_at              TIMESTAMPTZ NOT NULL,
    duration_minutes        INTEGER NOT NULL,
    warning_offsets_minutes JSONB NOT NULL DEFAULT '[]',
    expires_at              TIMESTAMPTZ NOT NULL,
    closed_at               TIMESTAMPTZ,
    status                  VARCHAR(20) NOT NULL DEFAULT 'active',
    cancel_reason           TEXT,
    opened_by               UUID REFERENCES users(id),
    closed_by               UUID REFERENCES users(id),
    created_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_sessions_status CHECK (status IN ('active', 'payment_pending', 'completed', 'cancelled')),
    CONSTRAINT chk_sessions_duration CHECK (duration_minutes >= 1),
    CONSTRAINT chk_sessions_price CHECK (package_price >= 0)
);
CREATE UNIQUE INDEX uq_sessions_number ON dining_sessions (branch_id, session_number);
-- A table has at most one open session at a time.
CREATE UNIQUE INDEX uq_sessions_open_table ON dining_sessions (table_id) WHERE status IN ('active', 'payment_pending');
CREATE INDEX idx_sessions_branch_status ON dining_sessions (branch_id, status);
CREATE INDEX idx_sessions_expires_active ON dining_sessions (expires_at) WHERE status = 'active';

CREATE TABLE session_guests (
    id            UUID PRIMARY KEY,
    session_id    UUID NOT NULL REFERENCES dining_sessions(id),
    guest_type_id UUID NOT NULL REFERENCES guest_types(id),
    type_name     VARCHAR(100) NOT NULL,
    price_percent NUMERIC(5,2) NOT NULL,
    guest_count   INTEGER NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_session_guests_count CHECK (guest_count >= 1 AND guest_count <= 500),
    CONSTRAINT chk_session_guests_percent CHECK (price_percent >= 0 AND price_percent <= 100),
    CONSTRAINT uq_session_guests UNIQUE (session_id, guest_type_id)
);

CREATE TABLE session_extensions (
    id                  UUID PRIMARY KEY,
    session_id          UUID NOT NULL REFERENCES dining_sessions(id),
    minutes             INTEGER NOT NULL,
    reason              TEXT NOT NULL DEFAULT '',
    previous_expires_at TIMESTAMPTZ NOT NULL,
    new_expires_at      TIMESTAMPTZ NOT NULL,
    created_by          UUID REFERENCES users(id),
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_extension_minutes CHECK (minutes > 0)
);
CREATE INDEX idx_session_extensions_session ON session_extensions (session_id);

CREATE TABLE session_table_moves (
    id            UUID PRIMARY KEY,
    session_id    UUID NOT NULL REFERENCES dining_sessions(id),
    from_table_id UUID NOT NULL REFERENCES tables(id),
    to_table_id   UUID NOT NULL REFERENCES tables(id),
    moved_by      UUID REFERENCES users(id),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_session_moves_session ON session_table_moves (session_id);

CREATE TRIGGER trg_sessions_updated_at BEFORE UPDATE ON dining_sessions FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER trg_session_guests_updated_at BEFORE UPDATE ON session_guests FOR EACH ROW EXECUTE FUNCTION set_updated_at();

INSERT INTO permissions (code, description) VALUES
    ('sessions.read',   'View the table dashboard and dining sessions'),
    ('sessions.write',  'Open tables, change guest counts, move tables, mark tables ready'),
    ('sessions.extend', 'Extend a dining session'),
    ('sessions.cancel', 'Cancel a dining session');

INSERT INTO role_permissions (role_id, permission_code)
SELECT r.id, p.code FROM roles r JOIN permissions p ON p.code LIKE 'sessions.%'
WHERE (r.code IN ('owner', 'admin', 'manager'))
   OR (r.code = 'cashier' AND p.code IN ('sessions.read', 'sessions.write', 'sessions.extend'))
   OR (r.code = 'staff' AND p.code IN ('sessions.read', 'sessions.write'));

-- +goose Down
DELETE FROM role_permissions WHERE permission_code LIKE 'sessions.%';
DELETE FROM permissions WHERE code LIKE 'sessions.%';
DROP TABLE IF EXISTS session_table_moves;
DROP TABLE IF EXISTS session_extensions;
DROP TABLE IF EXISTS session_guests;
DROP TABLE IF EXISTS dining_sessions;
ALTER TABLE tables DROP COLUMN IF EXISTS cleaning_since;
ALTER TABLE restaurants DROP COLUMN IF EXISTS require_cleaning;
DROP TABLE IF EXISTS document_counters;
