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

## Realtime (parts 2 and 3)
- WebSocket (`gofiber/contrib` websocket). A client first gets a single-use ticket (30 s) with its normal credentials
  (`POST /ws/ticket`: staff Bearer or customer token), then connects to `/ws?ticket=...`, so no token reaches the access log.
  The ticket fixes the identity and the rooms: staff join their branch room, guests only their own session's room.
- Events are small signals (`table.changed`, `order.changed`, ...) and screens refetch from the existing APIs, so
  permissions and status rules stay in one place. Polling stays as a slower fallback (30 s) while connected.
- A staff member gets what their permissions allow (`sessions.read`: tables; `orders.read`: orders; the kitchen only
  orders). Guests get their session's clock, order status and "table closed". Warnings go to both the branch room and
  the session's room.
- On reconnect (exponential backoff) the screen reloads a snapshot from the API and sends the last notification id it
  saw, to receive notifications missed in the last 10 minutes; it dedupes on that id.
- Limits: 5 connections per user, 200 per branch room, ping every 30 s, drop after 90 s of silence, the client may only
  send `ack` / `last_id`. nginx needs the `Upgrade` headers and a long read timeout.
- The `/monitor` page, sound, Web Push and the history UI belong to Phase 5; Phase 4 provides the room and the events.
