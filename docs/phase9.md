# Phase 9: accounts, branches, approvals, owner views

Source: the owner's `design.md` (Stitch prompt pack) compared with what the app does today. It describes a
multi-branch product. Decisions below were made by the owner; the business rules the pack marks TBD stay minimal.

## Goals

- Staff can change their own password; admins can reset a forgotten one.
- A user can work in one or more branches; the owner sees all of them.
- Cashiers and staff can ask for a discount or a time extension; a manager decides.
- The owner gets an overview and a branch comparison.
- Roles and their permissions can be edited from the UI.

## Non-goals

- No email, social or SMS sign-in or password mail (the pack says username + password only).
- No per-branch menus or prices: menu, packages and prices stay shared by every branch of the restaurant (owner's decision).
  No a-la-carte ordering; no table reservations.
- No approval thresholds, new financial rules, VAT or refund changes.
- No automatic table closing or ordering stop when time ends (already the case since PR #36).

## Order of work

Each part is its own migration, API change and PR, in this order: A, B, C, D, E.

### A. Passwords

- `users.must_change_password BOOLEAN NOT NULL DEFAULT FALSE`.
- `POST /auth/change-password` (current + new password, same policy as today). Revokes all other refresh tokens.
- `POST /admin/users/{id}/reset-password` (permission `users.write`, same rank rule as editing users). Sets a random
  temporary password, sets `must_change_password`, revokes the user's refresh tokens, and returns the password once.
  Audit log entry without the password.
- While the flag is set, every API call except `/auth/me`, `/auth/change-password`, `/auth/logout` and `/auth/refresh`
  answers 403 `PASSWORD_CHANGE_REQUIRED`; the web app sends the user to the change-password screen.
- Web: `/account` (profile and change password), forced screen, "ลืมรหัสผ่าน?" on the login page explaining that
  an admin resets it, "รีเซ็ตรหัสผ่าน" action in the users list.

### B. Branches

- `user_branches (user_id, branch_id)`; filled from today's `users.branch_id`, which stays as the default branch.
- A role permission `branches.all` (owner and admin roles) means access to every branch of the restaurant.
- `GET /auth/me` lists the branches the user may use. `POST /auth/select-branch` returns an access token for that
  branch (the principal already carries `BranchID`, so existing handlers keep scoping by it).
- Branch CRUD under `/admin/branches` with new permissions `branches.read` and `branches.write`; users are assigned
  to branches in the user form.
- Web: branch picker after sign-in when the user has more than one branch, branch name and switcher in the header.
- Permissions are the same in every branch (they come from the role); the branch list only limits where a user may work.
- Checked while planning: zones, tables, sessions, orders, payments, staff calls, push, timers, notifications, reports and
  realtime rooms already filter by the principal's `BranchID`. Menu, packages and guest types have no `branch_id` and stay shared.
- The access token carries the chosen branch; it is re-checked against the user's branch list on every request. Refresh
  tokens remember the branch. Changing branch reloads the page so sockets and screens start clean.

### C. Approvals

- `approval_requests (id, branch_id, session_id, kind, payload, status, requested_by, decided_by, decided_at, note)`,
  kinds `discount` and `extend`, status `pending | approved | rejected | cancelled`.
- A user without `payments.discount` (or `sessions.extend`) can create a request instead of applying the change.
  A user with the new permission `approvals.decide` approves (the action is applied in the same transaction) or rejects.
  No amount or time limits.
- Pending requests show on the POS board and notify staff with `sessions.read` through the existing notification hub.
- Web: "ขออนุมัติ" in the table dialog, an approvals list for managers.

### D. Owner views

- Permission `reports.all_branches`. `GET /reports/overview` and `GET /reports/branches` return the same numbers
  as the existing sales report (net total of closed bills), grouped by branch for a date range.
- Web: `/admin/overview` (totals, revenue by branch, top items, table use) and `/admin/branches/compare`.

### E. Roles and permissions

- `/admin/roles` list, create, edit and delete for non-system roles, plus a matrix of modules and the existing
  permission codes (read, write and the specific ones such as `payments.discount`).
- System roles cannot be deleted; the owner role cannot lose permissions; nobody can grant a permission they lack or
  manage a role of a higher rank. One role per user stays.

## Approaches considered

- Per-branch permissions (a role differs by branch): more flexible, but needs a three-way user, role, branch join and
  a larger UI. Rejected for now; the owner chose same permissions everywhere.
- Self-service password reset: needs email or another channel the product does not have. Rejected.
- Approval thresholds: the pack says not to invent them. Rejected.
- Chosen: small additive migrations per part, reusing roles, the notification hub and the report queries.

## Testing

Each part adds integration tests (permissions, branch isolation, rank rules, the flag block) and one e2e, and keeps
the current suites green. Each PR updates `openapi.yaml`, `docs/manual.md` and regenerates the web client.

## Left to the builder

Names of the exact permission codes, screen layouts (follow `DESIGN.md`), and Thai wording.
