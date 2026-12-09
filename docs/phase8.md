# Calling the staff

PLAN.md sections 6.3, 11.3 and 12.3 list a staff call that Phase 3 left out. Decisions:

- Reasons: `staff` ("เรียกพนักงาน") and `bill` ("ขอเช็คบิล"), fixed.
- One open call per session and reason. Pressing again while it waits changes nothing and rings nothing.
  Enforced by a partial unique index on `staff_calls (dining_session_id, reason) WHERE acknowledged_at IS NULL`.
- A call is announced as a `staff.call` notification (`event_key` `call:<id>`), so it appears in the monitor history
  and is replayed after a reconnect. Staff with `sessions.read` get it, guests do not. No Web Push.
- Staff see waiting calls (`GET /pos/staff-calls`) on the POS board and on `/monitor`, with its own three-tone beep.
  Acknowledging (`POST /pos/staff-calls/{id}/acknowledge`, `sessions.write`) records who and when, signals the
  guest's page, and is harmless to repeat. Kitchen accounts see nothing.
- The guest sees the call as waiting, then as acknowledged for one minute (`calls` in `GET /customer/session`).
- Allowed while the session is `active` or `payment_pending`. Calls of a session that ended are not listed and
  need no clean-up. Rate limit: the 20 per minute per session that orders use.
