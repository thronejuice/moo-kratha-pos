# Testing from other devices with a Cloudflare Tunnel

A tunnel gives the app on your computer a public `https://` address, so phones and other people can try it
without opening a router port. HTTPS also makes Web Push and the install-as-app prompt work.

## Quick test (no Cloudflare account)

1. Start the stack with the tunnel override (adds `CF-Connecting-IP` handling):

   ```bash
   docker compose -f docker-compose.yml -f docker-compose.tunnel.yml up -d --build
   ```

2. Install `cloudflared` from Cloudflare's download page, then point a quick tunnel at the stack
   (use your `HTTP_PORT`, default 80):

   ```bash
   cloudflared tunnel --url http://localhost:80
   ```

3. It prints an address like `https://random-words.trycloudflare.com`. Open it on a phone.
   The address changes every time you restart the tunnel, so print new QR codes after a restart.

## What to check

- Staff sign in at `/login`; a guest opens a table's QR (`/t/<token>`) on a phone.
- The WebSocket works through Cloudflare (the table board updates without reload).
- Web Push: the guest taps "รับการแจ้งเตือนเวลา" and allows notifications.
- Audit log (`/admin/audit`) shows the visitor's own IP, not `172.x`.

## Notes

- Keep `COOKIE_SECURE=true` (default); the browser sees HTTPS.
- A quick tunnel is public: anyone with the address can reach the sign-in page. Use test accounts and demo
  data only, use a strong owner password, and stop the tunnel when you are done.
- Do not use `docker-compose.tunnel.yml` without a tunnel: it trusts `CF-Connecting-IP`, which any client could forge.
- For a fixed address use a named tunnel with your own domain (needs a Cloudflare account); the nginx setup is the same.
