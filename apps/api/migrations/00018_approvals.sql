-- +goose Up

-- A cashier or staff member asks for a discount or a time extension they may not give themselves; a manager decides.
-- payload holds what the action needs: {"discount_kind","value","reason"} or {"minutes","reason"}.
CREATE TABLE approval_requests (
    id                UUID PRIMARY KEY,
    restaurant_id     UUID NOT NULL REFERENCES restaurants(id),
    branch_id         UUID NOT NULL REFERENCES branches(id),
    dining_session_id UUID NOT NULL REFERENCES dining_sessions(id),
    kind              VARCHAR(10) NOT NULL,
    payload           JSONB NOT NULL,
    status            VARCHAR(10) NOT NULL DEFAULT 'pending',
    requested_by      UUID NOT NULL REFERENCES users(id),
    decided_by        UUID REFERENCES users(id),
    decided_at        TIMESTAMPTZ,
    note              TEXT,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_approval_kind CHECK (kind IN ('discount', 'extend')),
    CONSTRAINT chk_approval_status CHECK (status IN ('pending', 'approved', 'rejected', 'cancelled')),
    CONSTRAINT chk_approval_decided CHECK ((status = 'pending') = (decided_at IS NULL) OR status = 'cancelled')
);
CREATE UNIQUE INDEX uq_approval_pending ON approval_requests (dining_session_id, kind) WHERE status = 'pending';
CREATE INDEX idx_approval_branch ON approval_requests (branch_id, status, created_at);

INSERT INTO permissions (code, description) VALUES
    ('approvals.request', 'Ask for a discount or a time extension that needs approval'),
    ('approvals.decide',  'Approve or reject discount and extension requests');

INSERT INTO role_permissions (role_id, permission_code)
SELECT r.id, p.code FROM roles r JOIN permissions p ON
    (p.code = 'approvals.decide' AND r.code IN ('owner', 'admin', 'manager'))
 OR (p.code = 'approvals.request' AND r.code IN ('cashier', 'staff'));

-- +goose Down
DELETE FROM role_permissions WHERE permission_code LIKE 'approvals.%';
DELETE FROM permissions WHERE code LIKE 'approvals.%';
DROP TABLE IF EXISTS approval_requests;
