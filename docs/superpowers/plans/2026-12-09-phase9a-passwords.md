# Phase 9A: Temporary Passwords and Account Page Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** An admin reset gives the user a random temporary password that must be changed at next sign-in, and every staff user has an account page to change their own password.

**Architecture:** Add `users.must_change_password`. The auth middleware answers 403 `PASSWORD_CHANGE_REQUIRED` for flagged users on every route except `/auth/me` and `/auth/change-password`. The web app routes flagged users to `/account`.

**Tech Stack:** Go Fiber v3, GORM, goose, openapi.yaml + `pnpm gen:api`, Next.js 16, vitest, Playwright.

**Spec:** `docs/phase9.md` section A.

## Already in the repo (do not rebuild)

`POST /auth/change-password` (verifies current password, revokes all refresh tokens, clears the cookie),
`POST /admin/users/{id}/reset-password` (admin types the password; rank rule, unlock, revoke tokens, audit),
`passwords.Validate/Hash`, `tests/integration` helpers `newFixture`, `addUser`, `mustLogin`, `do`, `login`, `testPassword`.
There is no web UI for change-password. The reset dialog in `apps/web/src/features/users/user-dialogs.tsx` asks the admin to type a password.

## Global Constraints

- Password policy is unchanged (`passwords.Validate`, min 10 chars).
- The temporary password is returned once in the reset response, never stored or logged, and never in the audit meta.
- Reset keeps its rules: not yourself, `CanManageRank`, unlock, revoke all refresh tokens.
- Thai UI text; follow `DESIGN.md` (touch targets, tokens). Conventional Commit subjects ≤ 72 chars.
- Contract first: edit `apps/api/openapi.yaml` (bump version to 0.18.0), then `pnpm gen:api` in `apps/web`.

## Review Focus

- A flagged user calls `/pos/...` or `/admin/...` with a valid token: 403 `PASSWORD_CHANGE_REQUIRED`, not data.
- A flagged user changes the password to the same temporary one: rejected (`WEAK_PASSWORD`-style 400), flag would otherwise never mean anything.
- Reset on an account that is already flagged: new temporary password replaces the old one; old one stops working.
- Reset target is a higher rank, yourself or a user of another restaurant: unchanged 403/409/404 and the password is not changed.
- After the change the flag is cleared and the user signs in again with the new password (all sessions already revoked).

## File Structure

- `apps/api/migrations/00016_must_change_password.sql` — new column.
- `apps/api/internal/users/{model,store,service,handler}.go` — field, principal loading, generated password.
- `apps/api/internal/authz/authz.go` — `Principal.MustChangePassword`.
- `apps/api/internal/auth/{handler,service}.go` — middleware block, `me` field, clear flag on change.
- `apps/web/src/features/account/account-page.tsx` + `apps/web/src/app/admin/account/page.tsx` — new page.
- `apps/web/src/features/auth/{admin-shell,login-form}.tsx`, `features/users/user-dialogs.tsx`, `lib/auth/session.ts` — redirect, hint, reset dialog.

---

### Task 1: Flag, middleware block, generated temporary password (API)

**Files:**
- Create: `apps/api/migrations/00016_must_change_password.sql`
- Modify: `apps/api/internal/authz/authz.go`, `internal/users/{model,store,service,handler}.go`, `internal/auth/{handler,service}.go`, `apps/api/openapi.yaml`
- Test: `apps/api/tests/integration/users_test.go`, `auth_test.go`

**Interfaces:**
- Produces: `authz.Principal.MustChangePassword bool`; `users.Service.ResetPassword(ctx, actor, userID, meta) (string, error)` returning the temporary password; `GET /auth/me` gains `must_change_password: boolean`; `POST /admin/users/{id}/reset-password` takes no body and returns 200 `{ data: { temporary_password: string } }`; error code `PASSWORD_CHANGE_REQUIRED` (403).

- [ ] **Step 1: Write failing integration tests**
  - In `users_test.go` replace the body-sending calls of `TestResetPasswordSignsUserOutAndUnlocks` with the new no-body call; assert 200, `data.temporary_password` is non-empty (≥ 10 chars), the user can sign in with it, old password fails, and `/auth/me` reports `must_change_password == true`.
  - New `TestFlaggedUserIsBlockedUntilPasswordChanged` in `auth_test.go`: after reset and login with the temporary password, `GET /pos/staff-calls` (or any `/pos` route the fixture role may call) and `GET /admin/users` return 403 with `code() == "PASSWORD_CHANGE_REQUIRED"`; `GET /auth/me` returns 200; change-password to the same temporary value returns 400; change-password to a new value returns 204; login with the new value and `/auth/me` shows `must_change_password == false`, and the earlier blocked routes now return 200.
  - New `TestResetTwiceReplacesTemporaryPassword`: reset twice, first temporary password no longer logs in, second does.
  - Keep the existing rank/self/other-restaurant reset tests, updated to the no-body call; they must still fail with the same codes.

- [ ] **Step 2: Run to confirm failure**

Run (from `apps/api`): `set -a; . ../../.env; set +a; go test -tags=integration -count=1 -run 'Reset|Flagged|ChangePassword' ./tests/integration/`
Expected: FAIL (compile or assertion errors).

- [ ] **Step 3: Implement**
  - Migration: `ALTER TABLE users ADD COLUMN must_change_password BOOLEAN NOT NULL DEFAULT FALSE;` with a matching goose Down.
  - `users.User.MustChangePassword bool`; `LoadPrincipal` copies it into the principal.
  - `ResetPassword` generates the password with `crypto/rand` (16 chars from an unambiguous alphanumeric alphabet; must satisfy `passwords.Validate`), updates `password_hash` and sets `must_change_password = true` in the same transaction as today's updates, returns the plain value. Handler returns 200 with `temporary_password`; the request body struct goes away.
  - `auth.Handler`: keep `Authenticate()` as the blocking middleware (403 `PASSWORD_CHANGE_REQUIRED`, message "Password change required" when `p.MustChangePassword`); add `AuthenticateAllowPending()` that skips the check and use it for `/auth/me` and `/auth/change-password` only. Factor the shared token/principal loading so there is no copy.
  - `Service.ChangePassword`: reject when `next` verifies equal to the current hash (400 `WEAK_PASSWORD`, message "New password must differ from the current one"); set `must_change_password = false` in the same update.
  - `MeResponse` gets `MustChangePassword bool \`json:"must_change_password"\``.
  - openapi: update `/admin/users/{id}/reset-password` (no requestBody, 200 response schema `TemporaryPassword`), add `must_change_password` to `Me`, document the 403 on change-password flow, bump version.

- [ ] **Step 4: Run all API checks**

Run: `golangci-lint run ./... && go test -count=1 ./internal/... && go test -tags=integration -count=1 ./tests/integration/`
Expected: all PASS.

- [ ] **Step 5: Commit** — `feat(api): temporary passwords and forced change at next sign-in`

---

### Task 2: Account page, forced change, reset dialog, login hint (web)

**Files:**
- Create: `apps/web/src/features/account/account-page.tsx`, `account-page.test.tsx`, `apps/web/src/app/admin/account/page.tsx` (metadata title "บัญชีของฉัน")
- Modify: `features/auth/admin-shell.tsx`, `features/auth/login-form.tsx`, `features/users/user-dialogs.tsx`, `features/users/users-page.test.tsx`, `apps/web/src/lib/api/` (regenerate with `pnpm gen:api`), `docs/manual.md`
- Test: `apps/e2e/tests/` new `password.spec.ts`

**Interfaces:**
- Consumes: Task 1 API (`must_change_password` on `Me`, reset returns `temporary_password`).
- Produces: route `/admin/account`; `AccountPage` component with fields current / new / confirm password.

- [ ] **Step 1: Write failing vitest tests**
  - `account-page.test.tsx`: mismatched confirmation shows an error and sends nothing; success calls `POST /auth/change-password`, then `clearSession()` and shows the login page text "เปลี่ยนรหัสผ่านแล้ว กรุณาเข้าสู่ระบบใหม่"; wrong current password shows the server message.
  - `users-page.test.tsx`: reset dialog has no password field, shows the temporary password once after confirming, with a copy button and the note "ให้ผู้ใช้เปลี่ยนรหัสผ่านทันทีหลังเข้าสู่ระบบ".
  - `login-form.test.tsx`: the text "ลืมรหัสผ่าน? ติดต่อผู้ดูแลระบบเพื่อรีเซ็ตรหัสผ่าน" is visible.
  - admin-shell test (extend `admin-home.test.tsx` or add one): a user with `must_change_password` is shown the account page only, with the notice "ต้องเปลี่ยนรหัสผ่านก่อนใช้งานต่อ", and no nav links.

- [ ] **Step 2: Run to confirm failure** — `pnpm exec vitest run` in `apps/web`. Expected: new tests FAIL.

- [ ] **Step 3: Implement** (after `pnpm gen:api`)
  - `AccountPage`: form using the existing `Input`/`Button`/`Alert`, `autoComplete` `current-password`/`new-password`, client check for min 10 chars and matching confirmation, calls `api.POST("/auth/change-password")`; on 204 calls `clearSession()` and routes to `/login?changed=1`; the login page shows the success note when `changed=1`.
  - `AdminShell`: when `user.must_change_password` and the path is not `/admin/account`, `router.replace("/admin/account")` and render the notice; hide nav while flagged. Add a "บัญชีของฉัน" link in the shell header for everyone.
  - `ResetPasswordDialog`: confirm step → `POST` with no body → show `temporary_password` in a read-only field with a copy button; closing clears it from state.
  - Login form: add the forgot-password hint line.
  - `docs/manual.md`: short section on resetting a password and the forced change.

- [ ] **Step 4: Write and run the e2e** (`apps/e2e/tests/password.spec.ts`): admin resets a staff user's password from the users page, reads the temporary password, signs in as that user, is held on `/admin/account`, changes the password, is returned to login, and signs in with the new password to reach the normal admin home. Run `apps/e2e/run.sh`. Expected: 44 tests PASS.

- [ ] **Step 5: Run web checks** — `pnpm exec prettier --write`, `eslint src`, `tsc --noEmit`, `vitest run`. Expected: clean, all PASS.

- [ ] **Step 6: Commit** — `feat(web): account page, forced password change, reset shows temporary password`; open PR (needs user permission).

---

## Not in this plan

Forcing a change for newly created users (the admin still types an initial password there); lockout/rate limit changes; password history; email or SMS. Say so in the PR.

## Self-review

Spec coverage: flag + change endpoint + reset + block + web screens + login hint + audit-without-password all map to Tasks 1–2 (audit entry stays as today and never receives the password). Existing endpoints reused, not rebuilt. Names consistent: `MustChangePassword`, `must_change_password`, `temporary_password`, `PASSWORD_CHANGE_REQUIRED`, `AuthenticateAllowPending`.
