-- +goose Up

-- One discount per bill (decided in Phase 2 planning). It comes off the subtotal before the service charge.
CREATE TABLE session_discounts (
    session_id UUID PRIMARY KEY REFERENCES dining_sessions(id),
    kind       VARCHAR(10) NOT NULL,
    value      NUMERIC(12,2) NOT NULL,
    reason     TEXT NOT NULL,
    created_by UUID REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_discount_kind CHECK (kind IN ('amount', 'percent')),
    CONSTRAINT chk_discount_value CHECK (value > 0 AND (kind = 'amount' OR value <= 100))
);

-- Payments are never deleted: a wrong one is voided and stays on record. amount is what was applied to the
-- bill; received and change_amount record the cash handed over.
CREATE TABLE payments (
    id                UUID PRIMARY KEY,
    restaurant_id     UUID NOT NULL REFERENCES restaurants(id),
    branch_id         UUID NOT NULL REFERENCES branches(id),
    dining_session_id UUID NOT NULL REFERENCES dining_sessions(id),
    method            VARCHAR(10) NOT NULL,
    amount            NUMERIC(12,2) NOT NULL,
    received          NUMERIC(12,2),
    change_amount     NUMERIC(12,2) NOT NULL DEFAULT 0,
    reference         VARCHAR(100) NOT NULL DEFAULT '',
    status            VARCHAR(10) NOT NULL DEFAULT 'paid',
    void_reason       TEXT,
    voided_by         UUID REFERENCES users(id),
    voided_at         TIMESTAMPTZ,
    created_by        UUID REFERENCES users(id),
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_payments_method CHECK (method IN ('cash', 'transfer')),
    CONSTRAINT chk_payments_status CHECK (status IN ('paid', 'voided')),
    CONSTRAINT chk_payments_amount CHECK (amount > 0 AND change_amount >= 0),
    CONSTRAINT chk_payments_void CHECK (status = 'paid' OR (void_reason IS NOT NULL AND voided_at IS NOT NULL))
);
CREATE INDEX idx_payments_session ON payments (dining_session_id);

-- Set when the session is closed: the receipt number and the bill exactly as it was settled, so a receipt
-- reprinted later never changes even if menu prices or rates do.
ALTER TABLE dining_sessions
    ADD COLUMN receipt_number VARCHAR(30),
    ADD COLUMN bill_snapshot  JSONB;
CREATE UNIQUE INDEX uq_sessions_receipt ON dining_sessions (branch_id, receipt_number) WHERE receipt_number IS NOT NULL;

CREATE TRIGGER trg_session_discounts_updated_at BEFORE UPDATE ON session_discounts FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER trg_payments_updated_at BEFORE UPDATE ON payments FOR EACH ROW EXECUTE FUNCTION set_updated_at();

INSERT INTO permissions (code, description) VALUES
    ('payments.read',     'View payments and receipts'),
    ('payments.write',    'Request payment, take payments and close a table'),
    ('payments.discount', 'Apply or remove a bill discount'),
    ('payments.void',     'Void a payment');

INSERT INTO role_permissions (role_id, permission_code)
SELECT r.id, p.code FROM roles r JOIN permissions p ON p.code LIKE 'payments.%'
WHERE (r.code IN ('owner', 'admin', 'manager'))
   OR (r.code = 'cashier' AND p.code IN ('payments.read', 'payments.write'));

-- +goose Down
DELETE FROM role_permissions WHERE permission_code LIKE 'payments.%';
DELETE FROM permissions WHERE code LIKE 'payments.%';
DROP INDEX IF EXISTS uq_sessions_receipt;
ALTER TABLE dining_sessions DROP COLUMN IF EXISTS bill_snapshot, DROP COLUMN IF EXISTS receipt_number;
DROP TABLE IF EXISTS payments;
DROP TABLE IF EXISTS session_discounts;
