# Phase 4: Realtime and Timer

Decisions agreed before implementation (planning session, 2026-12-06). PLAN.md section 5.4 and 6 describe the
design; this file records the choices. Four PRs: (1) alert schedule, notification events and the timer worker,
(2) WebSocket hub, tickets and rooms, signals from every change, nginx, (3) POS and guest pages on WebSocket with
reconnect and snapshot, (4) e2e.

## Scheduling: PostgreSQL only (no Redis yet)

- `session_timer_jobs` holds one row per alert of a session: a warning for each package offset (30/10/5 min) and the
  end. Written when a session opens. Extending cancels the pending rows and writes a new generation
  (`{session_id}:warning_30:g2`); cancelling or closing cancels them. Moving a table does not touch the clock.
  Offsets that already lie in the past when scheduled (a short extension) are not written.
- One loop in the API process (default every 1 s; `TIMER_WORKER_ENABLED`, `TIMER_WORKER_INTERVAL`) takes due rows with
  `FOR UPDATE SKIP LOCKED`. There is no goroutine or sleep per table. Several instances may run it: a row is taken by
  one of them, and `event_key` is unique, so an alert is stored once.
- The session is read again when a job fires. The job is skipped, with a note, if the session is no longer `active`,
  if its end moved ("superseded"), if a warning comes after the end, or if a warning is more than 5 minutes late
  ("stale"). The end of the session is announced however late the worker is.
- Reconciling after a restart needs no extra step: the first pass picks up whatever came due while the process was down.
  Redis can be added behind the same worker later if more than one instance ever needs it; PostgreSQL stays the truth.

## Notification events

- `notification_events` (`id` is a sequence, so a screen can ask for "everything after id N"). Kinds:
  `session.warning`, `session.expired`, and `order.created` for orders placed by guests through the QR code.
  Orders placed by staff raise none. Opening/closing tables, item status changes and bills are plain state-change
  signals (part 2), not stored here.
- The unique `event_key` makes raising the same event twice harmless: `{session}:warning_N:gG`, `{session}:expired:gG`,
  `order:{order_id}`.

## Realtime

Parts 2 (API) and 3 (web) are built. The POS board, the table dialog, its order list and the guest page share one
socket per tab (`apps/web/src/lib/live.ts`): any message reloads from the API, reconnects back off from 1 s to 30 s,
and polling drops from 5 s to 30 s while connected. The web does not send `last_id` yet: no screen lists
notifications until Phase 5, and the reload already restores the state.

- WebSocket (`gofiber/contrib/v3/websocket`) at `GET /api/v1/ws?ticket=...&last_id=N`. A client first gets a
  single-use ticket (30 s, in memory) with its normal credentials (`POST /pos/ws-ticket` with a staff Bearer,
  `POST /customer/ws-ticket` with the customer token), so no long-lived token reaches an access log. The ticket
  fixes the identity and the room: staff join their branch room, guests only their own session's room. Nothing the
  client sends can change that.
- Messages are JSON: `hello`, then (only when `last_id` is given) the missed notifications, then live `signal`
  (`table.changed`, `order.changed`, `config.changed`, with the `session_id` when there is one) and `notification`
  (`session.warning`, `session.expired`, `order.created`, with an increasing `id`). Screens refetch from the existing
  APIs on a signal, so permissions and status rules stay in one place. Polling stays as a 30 s fallback.
- Every successful non-GET under `/pos` signals the branch (and the guests of the session it touched) from one
  middleware, so a mutation added later signals too. `/admin` writes send `config.changed`. A guest placing or
  cancelling an order signals the branch and the guest's room, and a placed order also sends its `order.created`
  notification. The timer worker publishes its warnings and endings through the same hub after the transaction commits.
- Who gets what: staff by permission (`sessions.read`: `table.changed` and the time notifications; `orders.read`:
  `order.changed` and `order.created`, so the kitchen sees orders only). Guests get both signals for their session
  and its time notifications, never `order.created`.
- Reconnect: exponential backoff, reload a snapshot from the API, then connect with `last_id` (the newest
  notification id seen) to receive what was missed in the last 10 minutes (`GET /pos/notifications?after=ID` returns
  the same list over HTTP). Clients dedupe on the id. A first connection has no `last_id` and replays nothing.
- Limits: 5 connections per user (or per guest session), 200 per branch room, ping every 30 s, drop after 90 s of
  silence, a 512-byte read limit, the client may only send `ack` and `ping`. A client whose queue is full is dropped
  (it reloads when it reconnects). Explicit deadlines are set on every read and write: Fiber's 10 s Read/Write
  timeouts do not apply to the upgraded connection (a test holds a socket for 12 s). nginx passes the `Upgrade`
  headers for `/api/v1/ws` and reads for up to an hour.
- The `/monitor` page, sound, Web Push and the history UI belong to Phase 5; Phase 4 provides the room and the events.

## Browser tests
`apps/e2e/tests/realtime.spec.ts` runs against the real stack: the table board updates through the socket (within
3 s, while polling is at 30 s), falls back to the 5 s poll when the socket is cut, takes it up again; the guest page
follows an order the same way, and both receive the time warning (a 15 minute package warned at 14 minutes left).
