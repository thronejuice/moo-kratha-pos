# Phase 2: POS and Dining Session

Decisions agreed before implementation (planning session, 2026-12-06). PLAN.md section 18 lists the scope; this
file records the choices made for the open questions in PLAN.md sections 4, 5, 7 and 20.

## Sessions and the timer
- A table has at most one open session (`active` or `payment_pending`), enforced by a partial unique index.
- One session has one package, fixed at opening. Head counts per guest type can be changed while the session is
  open; a type that stays keeps its original price percent. Changing head count never changes the time.
- `started_at`, `duration_minutes`, `warning_offsets_minutes` and `expires_at` are set by the server from the package.
- Extend by 15, 30 or 60 minutes, no extra charge, unlimited times, history in `session_extensions`. The new end is
  `max(expires_at, now) + minutes`. Permission `sessions.extend`.
- Table status is derived on read, never stored: `available`, `occupied`, `warning`, `expired`, `payment_pending`,
  `cleaning`, `disabled`. `dining_sessions.status` stores only `active | payment_pending | completed | cancelled`.
  The dashboard polls every 5 seconds until Phase 4 adds WebSocket.
- Closing or moving a session puts the old table in `cleaning` (`tables.cleaning_since`) when
  `restaurants.require_cleaning` is true (default). Staff press "ready" to clear it. Cancelling frees the table at once.
- Moving a table is in Phase 2 (history in `session_table_moves`). Merging tables is after the MVP.

## Orders (PR 2)
- Statuses `pending -> preparing -> served`, or `cancelled`. Cancelling a `pending` item needs only `orders.write`;
  after that it needs `orders.cancel` (manager and up) and a reason.
- `included` items must belong to the session's package (`ITEM_NOT_IN_PACKAGE`); `extra` items can be ordered with any package.
- No new orders after expiry unless a manager places them.
- Name and price are snapshotted on the order item.

## Payment, receipt and closing (PR 3)
- Methods: `cash` and `transfer` (optional reference). One full payment in the UI; the schema allows several per session.
- Cash records the amount received and shows change.
- One discount per bill (amount or percent), needs `payments.discount` and a reason.
- Void needs `payments.void` and a reason, only while the session is open. No refunds in Phase 2.
- Closing requires `remaining = 0`. A manager can cancel a session that has no payments (wrong table).
- Receipt is a printable HTML page (80 mm, `@media print`), built from stored snapshots. It is not a tax invoice.
- Orders, payments and sessions are never deleted.

## Document numbers
`S-20261206-0001`, `O-...`, `R-...`: per branch, per kind, restarting each day in the restaurant's time zone.
Issued from `document_counters` inside the same transaction as the document.

## Permissions

| Permission | Roles |
|---|---|
| `sessions.read` | owner, admin, manager, cashier, staff |
| `sessions.write` (open, change head count, move, mark ready) | owner, admin, manager, cashier, staff |
| `sessions.extend` | owner, admin, manager, cashier |
| `sessions.cancel` | owner, admin, manager |
| `orders.read` | all roles |
| `orders.write` | all roles (kitchen: status changes only) |
| `orders.cancel` | owner, admin, manager |
| `payments.read`, `payments.write` | owner, admin, manager, cashier |
| `payments.discount`, `payments.void` | owner, admin, manager |

## Pull requests
1. Dining session, timer, extend, move, cancel, table board (this PR)
2. Orders and session bill summary
3. Payment, receipt, closing, cleaning
4. Browser e2e for open -> order -> pay -> close
