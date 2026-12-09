-- +goose Up

-- Which branches a user may enter. users.branch_id stays as the home branch and is always allowed,
-- so rows here are only needed for extra branches. Holders of branches.all may enter every branch.
CREATE TABLE user_branches (
    user_id   UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    branch_id UUID NOT NULL REFERENCES branches(id),
    PRIMARY KEY (user_id, branch_id)
);
CREATE INDEX idx_user_branches_branch ON user_branches (branch_id);

-- The branch chosen for a session; NULL means the user's home branch.
ALTER TABLE refresh_tokens ADD COLUMN branch_id UUID REFERENCES branches(id);

INSERT INTO permissions (code, description) VALUES
    ('branches.read',  'View branches'),
    ('branches.write', 'Create and rename branches, assign users to branches'),
    ('branches.all',   'Enter every branch of the restaurant');

INSERT INTO role_permissions (role_id, permission_code)
SELECT r.id, p.code FROM roles r JOIN permissions p ON p.code LIKE 'branches.%' WHERE r.code IN ('owner', 'admin');

-- +goose Down
DELETE FROM role_permissions WHERE permission_code LIKE 'branches.%';
DELETE FROM permissions WHERE code LIKE 'branches.%';
ALTER TABLE refresh_tokens DROP COLUMN branch_id;
DROP TABLE IF EXISTS user_branches;
