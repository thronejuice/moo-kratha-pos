# Phase 9C: Approval Requests Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A cashier or staff member who may not give a discount or extend a table can ask for it; a manager approves or rejects, and an approval applies the change.

**Architecture:** New `approval_requests` table and `internal/approvals` package. Approving runs the existing discount or extend logic inside the same transaction that marks the request approved, so a request is applied exactly once. The existing `payments.SetDiscount` and `sessions.Extend` are split into a transaction body (`...Tx`) and their current wrapper; behavior and permissions of the direct routes do not change.

**Tech Stack:** Go Fiber v3, GORM, goose, openapi.yaml + `pnpm gen:api`, Next.js 16, vitest, Playwright.

**Spec:** `docs/phase9.md` section C.

## Global Constraints

- New permissions: `approvals.request` (roles `cashier`, `staff`) and `approvals.decide` (roles `owner`, `admin`, `manager`). Nobody else changes.
- No amount, percent or time threshold; any request that the direct action would accept is accepted (same validation: discount kind `amount|percent`, value > 0 with ≤ 2 decimals, percent ≤ 100, reason required; extend minutes `15|30|60`).
- A requester can never decide their own request (409 `CANNOT_DECIDE_OWN`).
- One pending request per session and kind (partial unique index); a second one answers 409 `REQUEST_PENDING`.
- Requests belong to the principal's branch and never cross it; all lookups filter by `branch_id`.
- Requests are not auto-closed or pushed as notifications in this phase; the board and the approvals page refetch on the existing realtime signal that every `/pos` write already sends.
- Contract first: `openapi.yaml` 0.20.0, then `pnpm gen:api`. Thai UI text; follow `DESIGN.md`. Commit subjects ≤ 72 chars.
- Run the migrations test before the other integration tests: `go test -tags=integration -count=1 -run Migrations ./tests/integration/`.

## Review Focus

- Two managers approve the same request at once: the change is applied once (one extension row / one discount), the second gets 409 `REQUEST_NOT_PENDING`.
- Approve when the session was closed or paid meanwhile: the action's own error comes back (`SESSION_NOT_OPEN`, `SESSION_NOT_ACTIVE`, payments exist), the request stays `pending`, nothing is applied; the manager can reject it.
- A request for a session of another branch or restaurant, or an unknown session: 404.
- A user with only `approvals.request` calls approve/reject: 403; a user with only `approvals.decide` calls create: 403.
- Requester cancels own pending request; cannot cancel someone else's or an already decided one.
- Approve applies with the approver as actor (audit shows who approved and who asked), not the requester.
- The requester without the permission still cannot call the direct discount/extend routes (unchanged 403).

## File Structure

- `apps/api/migrations/00018_approvals.sql` — table, permissions.
- `apps/api/internal/payments/service.go`, `internal/sessions/service.go` — `SetDiscountTx`, `ExtendTx` split out.
- `apps/api/internal/approvals/{handler,service}.go` — new package; mounted on `/pos` in `internal/server/server.go`.
- `apps/web/src/features/approvals/*`, `features/pos/session-dialog.tsx`, `features/pos/payment-panel.tsx`, `app/admin/approvals/page.tsx`, `features/auth/admin-shell.tsx` (nav).

---

### Task 1: Table, permissions, reusable transaction bodies (API)

**Files:**
- Create: `apps/api/migrations/00018_approvals.sql`
- Modify: `apps/api/internal/payments/service.go`, `apps/api/internal/sessions/service.go`
- Test: existing payments and sessions integration tests (`payments_test.go`, `sessions_test.go`) must stay green; add `approvals_test.go` skeleton helpers.

**Interfaces:**
- Produces: `payments.Service.SetDiscountTx(ctx, tx *gorm.DB, p *authz.Principal, sid uuid.UUID, in DiscountInput, meta audit.Meta) (*orders.Bill, error)` (the transaction body, including validation of `in`); `sessions.Service.ExtendTx(ctx, tx *gorm.DB, p *authz.Principal, sid uuid.UUID, minutes int, reason string, meta audit.Meta) (*Session, error)`; the public `SetDiscount` and `Extend` call them inside their own transaction and wrap errors exactly as today.
- Migration: `approval_requests(id uuid pk, restaurant_id, branch_id, dining_session_id, kind varchar(10) CHECK IN ('discount','extend'), payload jsonb, status varchar(10) CHECK IN ('pending','approved','rejected','cancelled'), requested_by uuid, decided_by uuid NULL, decided_at timestamptz NULL, note text NULL, created_at)`; unique index on `(dining_session_id, kind) WHERE status = 'pending'`; index on `(branch_id, status, created_at)`; permissions inserted and granted per Global Constraints; Down drops table and permissions.

- [ ] **Step 1:** Run the current payments and sessions integration tests to record the green baseline (migrations test first).
- [ ] **Step 2:** Implement the migration and the two `...Tx` splits (pure refactor, no behavior change).
- [ ] **Step 3:** Run all API checks — `golangci-lint run ./... && go test -count=1 ./internal/... && go test -tags=integration -count=1 ./tests/integration/` — Expected: PASS, same test count as before.
- [ ] **Step 4: Commit** — `refactor(api): discount and extend usable inside a transaction`

---

### Task 2: Approval service and routes (API)

**Files:**
- Create: `apps/api/internal/approvals/{handler,service}.go`
- Modify: `apps/api/internal/server/server.go`, `apps/api/openapi.yaml`
- Test: `apps/api/tests/integration/approvals_test.go`

**Interfaces:**
- Consumes: Task 1 `SetDiscountTx`, `ExtendTx`.
- Produces on the `/pos` group: `POST /pos/sessions/{id}/approval-requests` (`approvals.request`) body `{kind: "discount"|"extend", kind "amount"|"percent" and value for discount as {discount_kind, value}, minutes for extend, reason}` → 201 `ApprovalRequest`; `GET /pos/approval-requests?status=pending` (`approvals.decide` sees every request of the branch; `approvals.request` sees only its own) → list newest first, each with `id, kind, status, session_id, table_code, requested_by_name, payload, reason, note, decided_by_name, created_at, decided_at`; `POST /pos/approval-requests/{id}/approve` and `/reject` (`approvals.decide`, optional `{note}`); `POST /pos/approval-requests/{id}/cancel` (requester). List hides requests whose session is no longer open. Errors: `REQUEST_PENDING`, `REQUEST_NOT_PENDING` (409), `CANNOT_DECIDE_OWN` (409), `REQUEST_NOT_FOUND` (404).
- Audit actions: `approval.request`, `approval.approve`, `approval.reject`, `approval.cancel`; the approve entry is written by the existing discount/extend audit plus the approval entry referencing the request id.

- [ ] **Step 1: Write failing integration tests** covering every Review Focus line plus the happy paths: cashier requests a 10% discount → manager lists it → approves → the bill shows the discount and the request is `approved`; staff requests 30 minutes → manager approves → `expires_at` moved by 30; reject leaves the bill untouched; duplicate pending → 409; self-decide → 409; cancel by owner of the request; concurrent approve (two goroutines) → exactly one 200 and exactly one discount/extension; approve after session close → action error and request still `pending`; foreign branch/restaurant session → 404; permission gaps → 403.
- [ ] **Step 2: Run to confirm failure** — `go test -tags=integration -count=1 -run Approval ./tests/integration/` — Expected: FAIL.
- [ ] **Step 3: Implement** the service (decide inside one transaction: `SELECT ... FOR UPDATE` the request filtered by branch, check `pending`, run `SetDiscountTx`/`ExtendTx` as the approver, then set status/`decided_*`) and the handler; openapi + version bump.
- [ ] **Step 4: Run all API checks** (as Task 1 step 3) — Expected: PASS.
- [ ] **Step 5: Commit** — `feat(api): approval requests for discounts and extensions`

---

### Task 3: Web — request buttons, approvals page, e2e

**Files:**
- Create: `apps/web/src/features/approvals/{approvals-page,request-dialog}.tsx` (+ tests), `apps/web/src/app/admin/approvals/page.tsx` (title "รออนุมัติ"), `apps/e2e/tests/approvals.spec.ts`
- Modify: `features/pos/session-dialog.tsx`, `features/pos/payment-panel.tsx` (show "ขออนุมัติส่วนลด" when the user lacks `payments.discount` but has `approvals.request`; "ขออนุมัติต่อเวลา" likewise for `sessions.extend`), `features/auth/admin-shell.tsx` (nav "รออนุมัติ", permission `approvals.decide`; requesters reach their requests from the dialog), `apps/web/src/lib/api/schema.d.ts` (`pnpm gen:api`), `docs/manual.md`
- Test: vitest below; e2e named to sort last (login rate limit, keep ≤ 3 sign-ins).

**Interfaces:**
- Consumes: Task 2 API.
- Produces: `RequestDialog` (kind-specific form: discount kind/value/reason, or minutes/reason; shows the server error); `ApprovalsPage` (pending list with table code, who asked, what, reason; "อนุมัติ" / "ปฏิเสธ" buttons with optional note; refetch on the realtime signal and every 20 s; shows the action's error when approve fails).

- [ ] **Step 1: Write failing vitest tests**
  - `request-dialog.test.tsx`: discount form posts `/pos/sessions/{id}/approval-requests` with kind, value and reason; empty reason blocks the call; server error is shown.
  - `approvals-page.test.tsx`: lists pending requests; approve posts `/approve` then reloads; reject posts `/reject` with the note; a failed approve shows its message and keeps the row; a user without `approvals.decide` sees a permission message.
  - POS dialog tests: a cashier (no `payments.discount`, has `approvals.request`) sees "ขออนุมัติส่วนลด" and not the direct discount form; a manager sees the direct form and no request button.
- [ ] **Step 2: Run to confirm failure** — `pnpm exec vitest run` — Expected: new tests FAIL.
- [ ] **Step 3: Implement** after `pnpm gen:api`.
- [ ] **Step 4: Write and run e2e** (`approvals.spec.ts`): owner API creates a cashier and a manager, opens a session; the cashier requests a discount in the UI, the manager approves it on the approvals page, the cashier's bill shows the discount. Run `apps/e2e/run.sh` — Expected: all PASS (46).
- [ ] **Step 5: Web checks** — `pnpm exec prettier --write src`, `eslint src`, `tsc --noEmit`, `vitest run` — Expected: clean.
- [ ] **Step 6: Commit** — `feat(web): request and approve discounts and extensions`; open PR (needs the user's permission).

---

## Not in this plan

Push or sound notifications for new requests (the page and board refetch on signals only); expiry of old requests; requests for other actions (void, cancel); thresholds; showing a requester's request history outside the table dialog.

## Self-review

Spec coverage: request kinds, manager decision, no threshold, notification via existing signal (Tasks 2–3). Refactor in Task 1 keeps direct routes unchanged. Names consistent: `SetDiscountTx`, `ExtendTx`, `approvals.request`, `approvals.decide`, `REQUEST_PENDING`, `REQUEST_NOT_PENDING`, `CANNOT_DECIDE_OWN`.
