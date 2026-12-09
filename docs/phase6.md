# Phase 6: Kitchen display

## Decisions
- Item status: `pending -> preparing -> ready -> served`. "Accept" is the move to `preparing`; `ready` may be skipped.
- `orders.write` covers every step (small shops share roles; the audit log says who).
- `/kitchen`, normal login, `orders.read`. One card per order, oldest first, table code, notes and waiting time; no
  prices. A beep for each new order (QR or POS). A dish cancelled after it was started stays for 2 minutes.
- Station: a short text on the menu category (empty = shown under every station filter).
- History: today's served orders on the screen; who did what stays in the audit log.
- Not in scope: kitchen printers (the plan wants the model confirmed first).

## Parts
1. API: `ready`, station, `GET /pos/kitchen`.
2. `/kitchen` page with sound, station field in the menu screen.
3. Browser tests.

## Browser tests (part 3)
`apps/e2e/tests/screens.spec.ts`: a kitchen user signs in to `/kitchen`, a new order appears and beeps without
prices, the station filter hides other stations' dishes, and the guest's phone follows each step to served.
