# Phase 5: Notification and Monitor

## Decisions
- Order: `/monitor` with sound and history first, then Web Push (needs HTTPS only for real phones).
- `/monitor` uses the normal staff login and `sessions.read`. It may face customers: table code, status, countdown
  and announcements only, no prices or bills.
- Sounds are Web Audio beeps (no files): new QR order, time running out, time up. The user presses "เปิดเสียง"
  first (browser autoplay rule).
- Missed notifications are all listed; only those under 1 minute old make a sound, each id once.
- History: today's `notification_events` on `/monitor`. Nothing is deleted.
- Web Push goes to guests only: every time warning and the end. Android and desktop are the target; iOS gets a short
  "add to Home Screen" hint and keeps the on-page countdown.
- HTTPS: optional mkcert certificate in nginx. `webpush-go`, VAPID keys from env (none means push is off), up to 3
  attempts, subscriptions answering 404/410 are deleted. Delivery log for push only.
- Not in scope: kitchen display sounds (there is no KDS page).

## Parts
1. `/monitor`, sound, today's history.
2. API: push subscriptions, delivery with retry, delivery log.
3. PWA manifest, service worker, subscribe button on the guest page, HTTPS in nginx.
4. Browser tests.

## Web Push (part 2)
- Guests: `GET /customer/push` (enabled + VAPID public key), `POST /customer/push` (the browser's subscription,
  bound to the dining session; at most 20 per session).
- The endpoint comes from an anonymous guest and the server POSTs to it, so only FCM, Mozilla, Apple and Windows
  push hosts over HTTPS are accepted, and redirects are not followed (SSRF).
- `notification_deliveries` is the queue and the log. A loop in the API queues the last 5 minutes of time
  notifications for subscribed browsers, claims due rows (`SKIP LOCKED`), sends outside any transaction, retries
  after 30 s and 60 s, gives up after 3 attempts, and deletes browsers that answer 404/410. The loop shares
  `TIMER_WORKER_INTERVAL` and runs only when the three `VAPID_*` variables are set
  (keys: `cd apps/api && go run ./cmd/vapid-keys`).

## PWA and HTTPS (part 3)
- `app/manifest.ts` (no `start_url`, so "Add to Home Screen" keeps the table page), icons, `public/sw.js` (shows the
  push; a tap focuses the open table page).
- The guest page offers "รับการแจ้งเตือนเวลา" only when the server has VAPID keys and the browser can do push.
  iPhone/iPad outside the Home Screen get a hint instead.
- HTTPS is `docker-compose.https.yml`; certificates go in `infra/nginx/certs/` (not committed).

## Browser tests (part 4)
`apps/e2e/tests/screens.spec.ts`: sign-in returns to `/monitor`, a QR order is listed and beeps, no prices shown; the
guest page subscribes (the browser's push service is stubbed, the API and service worker are real) and the service
worker shows a pushed message. Delivery to a real push service is covered only by the API's tests with a fake one.
