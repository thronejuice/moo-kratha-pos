-- +goose Up

CREATE INDEX idx_sessions_branch_closed ON dining_sessions (branch_id, closed_at) WHERE status = 'completed';

INSERT INTO permissions (code, description) VALUES ('reports.read', 'View sales, menu and table reports');

INSERT INTO role_permissions (role_id, permission_code)
SELECT r.id, 'reports.read' FROM roles r WHERE r.code IN ('owner', 'admin', 'manager');

-- +goose Down
DELETE FROM role_permissions WHERE permission_code = 'reports.read';
DELETE FROM permissions WHERE code = 'reports.read';
DROP INDEX IF EXISTS idx_sessions_branch_closed;
