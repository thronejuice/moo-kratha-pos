# Phase 9B: Multi-Branch Access Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A restaurant can have several branches; each user may enter only the branches assigned to them (owner and admin: all), picks one after sign-in, and works in it exactly as today.

**Architecture:** Everything operational already filters by `Principal.BranchID`, so B only changes how that value is chosen. The access token gets a `branch` claim, re-validated against `user_branches` on every request; refresh tokens remember the branch. Menu, packages and guest types stay shared by the whole restaurant (owner's decision).

**Tech Stack:** Go Fiber v3, GORM, goose, openapi.yaml + `pnpm gen:api`, Next.js 16, vitest, Playwright.

**Spec:** `docs/phase9.md` section B.

## Global Constraints

- New permission codes: `branches.read`, `branches.write`, `branches.all` (granted to `owner` and `admin` only). Other roles' permissions do not change; they are the same in every branch.
- A user can always enter their home branch (`users.branch_id`); `user_branches` always contains it.
- A token for a branch the user may no longer enter is answered 401 `UNAUTHORIZED` (the client then refreshes and falls back to the home branch).
- Guest (QR) flows are untouched: a session already carries its branch.
- No branch deletion or deactivation, no per-branch menu or price (see Not in this plan).
- Contract first: edit `apps/api/openapi.yaml` (bump to 0.19.0), then `pnpm gen:api` in `apps/web`. Thai UI text; follow `DESIGN.md`. Commit subjects ≤ 72 chars.
- Run integration tests after the migration test has applied migrations: `go test -tags=integration -count=1 -run Migrations ./tests/integration/` first.

## Review Focus

- A branch-A cashier asks for a branch-B table, session or order by id: 404, never data (existing scoping must still hold with the new claim).
- `POST /auth/select-branch` with a branch of another restaurant or one the user lacks: 403 `BRANCH_FORBIDDEN`, token unchanged.
- Access token whose branch was removed from the user: 401 on the next request; after refresh the user is back in the home branch.
- Token with a `branch` claim for user X replayed after X is deactivated: 401 (unchanged).
- Owner creates a user with `branch_ids` containing another restaurant's branch: 400/404, nothing stored.
- Removing the home branch from a user's list: home moves to the first remaining branch; an empty list is rejected.
- Two browser tabs: switching branch in one reloads that tab; the other keeps working until its next refresh (refresh carries the latest branch) — no crash, no cross-branch write with a stale branch (writes use the token's branch, checked server-side).

## File Structure

- `apps/api/migrations/00017_user_branches.sql` — `user_branches`, `refresh_tokens.branch_id`, permissions.
- `apps/api/internal/users/{store,service,handler,model}.go` — branch list per user, assignment, `LoadPrincipalIn`.
- `apps/api/internal/auth/{tokens,service,handler}.go` — claim, refresh carry, `select-branch`, `me` fields.
- `apps/api/internal/branches/{handler,service}.go` — new package: list, create, rename.
- `apps/api/internal/server/server.go` — mount `/admin/branches`.
- `apps/web/src/features/branches/*`, `features/auth/{branch-picker,admin-shell}.tsx`, `features/users/{user-dialogs,users-page}.tsx`, `app/admin/branches/page.tsx`.

---

### Task 1: Data model and principal per branch (API)

**Files:**
- Create: `apps/api/migrations/00017_user_branches.sql`
- Modify: `apps/api/internal/users/{store,model,service}.go`, `apps/api/internal/authz/authz.go`
- Test: `apps/api/tests/integration/branches_test.go` (new), helper `addBranch` in `helpers_test.go`

**Interfaces:**
- Produces: `users.Store.BranchesFor(ctx, userID, restaurantID, all bool) ([]BranchView, error)`; `type BranchView struct{ ID uuid.UUID; Name string }` (JSON `id`, `name`); `users.Store.LoadPrincipalIn(ctx, userID, branchID uuid.UUID) (*authz.Principal, error)` — branchID `uuid.Nil` means home branch; returns `users.ErrBranchForbidden` when the user may not enter it; `LoadPrincipal(ctx, userID)` stays and equals `LoadPrincipalIn(ctx, userID, uuid.Nil)`; `authz.Principal.Branches []authz.BranchRef{ID, Name}` is not added (list comes from `BranchesFor`).
- Migration: `user_branches(user_id, branch_id, PRIMARY KEY (user_id, branch_id))` backfilled from `users.branch_id`; `refresh_tokens.branch_id UUID NULL REFERENCES branches(id)`; permissions inserted and granted per Global Constraints; matching Down.

- [ ] **Step 1: Write failing integration tests** in `branches_test.go`
  - `TestBranchesFor`: fixture user (cashier) gets exactly their home branch; after inserting a second branch and a `user_branches` row they get both; an owner gets every branch of the restaurant and none of another restaurant's.
  - `TestLoadPrincipalInRejectsForeignBranch`: cashier + branch not assigned → `ErrBranchForbidden`; assigned → principal with that `BranchID`; `uuid.Nil` → home.
  - Helper `f.addBranch(t, name) uuid.UUID` creates a branch in the fixture's restaurant.
- [ ] **Step 2: Run to confirm failure**
  Run (from `apps/api`): `set -a; . ../../.env; set +a; go test -tags=integration -count=1 -run 'Branch' ./tests/integration/` — Expected: FAIL (compile errors).
- [ ] **Step 3: Implement** migration, `BranchView`, `BranchesFor` (owner/admin = holders of `branches.all`: check the principal's permission list in the caller, so `all` is a parameter), `LoadPrincipalIn` (reads `users.branch_id`; chooses requested branch when allowed; `BranchID` set accordingly), `ErrBranchForbidden`.
- [ ] **Step 4: Run** the same command plus `go test -tags=integration -count=1 -run Migrations ./tests/integration/` — Expected: PASS.
- [ ] **Step 5: Commit** — `feat(api): user branches and per-branch principal`

---

### Task 2: Branch in the token, refresh and select-branch (API)

**Files:**
- Modify: `apps/api/internal/auth/{tokens,service,handler}.go`, `apps/api/openapi.yaml`
- Test: `apps/api/internal/auth/tokens_test.go`, `apps/api/tests/integration/branches_test.go`

**Interfaces:**
- Consumes: Task 1 `LoadPrincipalIn`, `BranchesFor`, `ErrBranchForbidden`.
- Produces: `TokenIssuer.Issue(userID, branchID uuid.UUID)` (claim `branch`, omitted for `uuid.Nil`); `TokenIssuer.Parse(raw) (userID, branchID uuid.UUID, err error)`; `auth.Service.SelectBranch(ctx, rawRefresh string, p *authz.Principal, branchID uuid.UUID, meta audit.Meta) (*Session, error)`; `POST /auth/select-branch` body `{branch_id}` → same body as refresh (`SessionResponse`, new cookie); `Me` gains `branch: {id, name}` and `branches: [{id, name}]`; error `BRANCH_FORBIDDEN` (403).

- [ ] **Step 1: Write failing tests**
  - `tokens_test.go`: a token issued with a branch parses back to that branch; without one `Parse` returns `uuid.Nil`; tampered token still fails.
  - Integration `TestSelectBranchSwitchesScope`: cashier with branches A (home) and B; login → `me.branch` is A and `me.branches` has both; `select-branch` B → 200 and the returned token's `/auth/me` shows B and `/pos/tables` (or the board route the fixture role can read) lists only B's tables (create one table in each); `/auth/refresh` with the new cookie keeps B.
  - `TestSelectBranchForbidden`: unassigned branch and another restaurant's branch → 403 `BRANCH_FORBIDDEN`; old token still works and still shows A.
  - `TestRemovedBranchFallsBackHome`: after deleting the `user_branches` row for B, a B token gets 401; refresh returns a session in A.
- [ ] **Step 2: Run to confirm failure** — Expected: FAIL.
- [ ] **Step 3: Implement**
  - `Authenticate`: `Parse` gives branch; `LoadPrincipalIn`; `ErrBranchForbidden` → 401.
  - `issueSession` receives the branch; stores it on the new refresh token; `Refresh` loads the principal with `rec.BranchID` (nil → home) and falls back to home on `ErrBranchForbidden`.
  - `SelectBranch`: validate with `LoadPrincipalIn`; then rotate exactly like `Refresh` (same family, revoke old, issue new) with the new branch; audit `auth.select_branch` with the branch id.
  - `MeResponse` fields from the principal's branch and `BranchesFor` (pass `p.Has("branches.all")`).
  - openapi: new path, `Me` fields, error code.
- [ ] **Step 4: Run all API checks** — `golangci-lint run ./... && go test -count=1 ./internal/... && go test -tags=integration -count=1 ./tests/integration/` — Expected: PASS.
- [ ] **Step 5: Commit** — `feat(api): choose the branch per session`

---

### Task 3: Branch management and user assignment (API)

**Files:**
- Create: `apps/api/internal/branches/{handler,service}.go`
- Modify: `apps/api/internal/server/server.go`, `apps/api/internal/users/{handler,service,store,model}.go`, `apps/api/openapi.yaml`
- Test: `apps/api/tests/integration/branches_test.go`, `users_test.go`

**Interfaces:**
- Consumes: Task 1 `BranchesFor`.
- Produces: `GET /admin/branches` (`branches.read`) → `[{id, name}]` of the restaurant; `POST /admin/branches` `{name}` (`branches.write`, 1–255 chars) → 201 branch; `PATCH /admin/branches/{id}` `{name}` (`branches.write`); users: create and patch accept `branch_ids: uuid[]` (1+ items, all in the actor's restaurant); `View` gains `branches: [{id, name}]`; first id becomes the home branch. Audit `branch.create`, `branch.update`, and branch changes in the existing user audit entries.

- [ ] **Step 1: Write failing integration tests**
  - Branch CRUD: owner creates, lists (sees both), renames; a cashier gets 403; another restaurant's branch id on PATCH → 404; empty name → 400.
  - Users: create a user with two `branch_ids` → `GET /admin/users/{id}` lists both; patch to one → other removed and home updated; empty list → 400; foreign-restaurant branch id → 400 and nothing stored; a manager without `branches.all` cannot assign a branch they cannot enter (400).
  - Keep every existing users test green (create without `branch_ids` = actor's current branch).
- [ ] **Step 2: Run to confirm failure** — Expected: FAIL.
- [ ] **Step 3: Implement** the new package (same handler/service layout as `internal/floor`), mount under the `/admin` group, extend users create/update inside their existing transactions, extend `View` and the list/get queries (batch-load branches for the list to avoid N+1), openapi + version bump.
- [ ] **Step 4: Run all API checks** (as Task 2 step 4) — Expected: PASS.
- [ ] **Step 5: Commit** — `feat(api): manage branches and assign them to users`

---

### Task 4: Web — picker, switcher, branch page, user form

**Files:**
- Create: `apps/web/src/features/auth/branch-picker.tsx` (+ `.test.tsx`), `apps/web/src/features/branches/branches-page.tsx` (+ `.test.tsx`), `apps/web/src/app/admin/branches/page.tsx` (title "สาขา")
- Modify: `features/auth/admin-shell.tsx` (+ its test), `features/auth/staff-screen.tsx`, `features/users/{user-dialogs,users-page}.tsx` (+ test), `apps/web/src/lib/api/schema.d.ts` (via `pnpm gen:api`), `lib/auth/session.test.ts` fixtures (`branch`, `branches`), `docs/manual.md`
- Test: `apps/e2e/tests/security.spec.ts` or new `branches.spec.ts` (named to sort last)

**Interfaces:**
- Consumes: Task 2/3 API (`Me.branch`, `Me.branches`, `POST /auth/select-branch`, `/admin/branches`, `branch_ids`).
- Produces: `BranchPicker` (full-screen choice shown once per browser session when `me.branches.length > 1`, remembered in `sessionStorage` key `mkp-branch-chosen`); header switcher (`<select aria-label="สาขา">`) for the same users; both call `select-branch`, store the new session with `setSession`, then `window.location.reload()` so sockets and screens restart in the new branch.

- [ ] **Step 1: Write failing vitest tests**
  - `branch-picker.test.tsx`: lists the user's branches; choosing one posts `/auth/select-branch` with its id, then reloads; an API error is shown and nothing reloads.
  - `admin-shell.test.tsx`: a user with two branches and no stored choice sees the picker instead of the page; with the stored choice sees the page and the header switcher; a user with one branch sees neither.
  - `branches-page.test.tsx`: lists branches; owner can add and rename; a user without `branches.write` sees a read-only list.
  - `users-page.test.tsx`: the user form shows branch checkboxes (labelled by branch name), at least one required; the list shows each user's branches.
- [ ] **Step 2: Run to confirm failure** — `pnpm exec vitest run` — Expected: new tests FAIL.
- [ ] **Step 3: Implement** after `pnpm gen:api`; add "สาขา" to `NAV` with permission `branches.read`; show the current branch name in the header; `StaffScreen` does not need the picker (it uses the already chosen branch).
- [ ] **Step 4: Write and run e2e** (`branches.spec.ts`, sorts before `security.spec.ts` is not required but keep logins ≤ 3): the owner creates a second branch and a table in each via `OwnerApi`, a two-branch cashier signs in, sees the picker, chooses the second branch, sees only its table, switches back from the header and sees the first. Run `apps/e2e/run.sh` — Expected: all PASS (45).
- [ ] **Step 5: Web checks** — `pnpm exec prettier --write src`, `eslint src`, `tsc --noEmit`, `vitest run` — Expected: clean.
- [ ] **Step 6: Commit** — `feat(web): branch picker, switcher and branch page`; open PR (needs the user's permission).

---

## Not in this plan

Branch deletion/deactivation; per-branch menus, prices or settings beyond what the settings page already stores per branch; per-branch permissions; closing a user's open sockets when their branch access changes (they drop at the next token refresh); cross-branch reports (phase D).

## Self-review

Spec coverage: `user_branches` + `branches.all` (Task 1), token/refresh/select-branch/`me` (Task 2), branch CRUD and user assignment (Task 3), picker, switcher, branch page, user form (Task 4). Names consistent: `LoadPrincipalIn`, `BranchesFor`, `BranchView`, `ErrBranchForbidden`, `BRANCH_FORBIDDEN`, `select-branch`, `branch_ids`.
