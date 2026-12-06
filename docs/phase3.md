# Phase 3: QR Customer Ordering

Decisions agreed before implementation (planning session, 2026-12-06). PLAN.md lists the scope; this file records
the choices. Work is split into four PRs: (1) QR token and read-only customer API, (2) placing orders with
idempotency, (3) customer web UI and the QR print page, (4) browser e2e.

## QR code and customer token
- One QR per table, printed once. It encodes `/t/<token>`. The token is 128 random bits (32 hex), stored in
  `tables.qr_token`, created on first use, replaceable ("rotate") by a manager (`tables.write`). Rotating is a manual
  action: the token is not rotated when a session closes, so a printed code stays valid between parties.
- `POST /customer/resolve` exchanges the QR token for a **customer token** (JWT, own issuer, 12 h at most) bound to the
  table's current dining session. It works only while that session is `active`.
- Every other customer call sends `Authorization: Bearer <customer token>`. The token stops working the moment its
  session is completed or cancelled, so a guest from an earlier party cannot reach the next one at the same table.
  While the bill is being paid (`payment_pending`) the guest can still read, but not order.
- Staff tokens and customer tokens use different issuers and are rejected by each other's endpoints.
- `/customer/resolve` is rate limited to 60 requests a minute per IP (a restaurant's guests share one Wi-Fi address).

## What a guest sees (PR 1)
- Session summary and the server's clock (`remaining_seconds`), polled every 5 seconds; browsers never decide expiry.
- Menu: active extra items, plus the included items of the session's package (shown at price 0, "included").
  Categories with nothing to order are hidden.
- Order history of the whole table, whoever ordered. Staff ids, cancel reasons and internal ids are not exposed.

## Ordering rules (PR 2)
- A guest order goes straight to `pending`, the same as a staff order, with `source = qr`; there is no approval step.
- Limits are restaurant settings: `qr_max_item_quantity` (default 10 of one item per order), `qr_max_pending_items` (30 live `pending` items per table), `qr_cancel_window_seconds` (60).
- Idempotency: the client sends an `Idempotency-Key` (UUID) per submit. A repeat returns the first order (200, header `Idempotent-Replayed`); the same key with another basket is 422. Keys live in `order_requests`, per session, and are checked after the session row lock so concurrent retries make one order. It applies to the guest endpoint only.
- A guest may cancel a `pending` item of a QR order within the window; anything later, or any staff order, needs staff.
- No ordering after the session expires (a manager can still order for the table).
- The cart lives in the browser (localStorage) per device; the order history is shared by the table.

## Customer UI (PR 3)
- `/t/<token>`, Thai only, mobile first: menu by category, cart, the table's orders, countdown.
- Not in this phase: calling staff, asking for the bill.
- Managers print the QR from the table management page and can create a new one (with confirmation).
