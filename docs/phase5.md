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
