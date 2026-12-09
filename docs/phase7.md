# Phase 7: reports and production readiness

## Decisions

| Topic | Decision |
|---|---|
| Delivery | Four stacked parts: report API, report screen, security/load/backup, guides and browser tests |
| Business day | 04:00 to 04:00 in the restaurant time zone (fixed) |
| Sales | Completed sessions only, by the time the bill was closed, from the stored bill |
| Menu performance | Quantity ordered without cancelled items; revenue only for items charged on top of the package |
| Table use | Sittings, average/min/max minutes, overtime and extended counts. No occupancy percentage (opening hours are not recorded) |
| Report screen | One page `/admin/reports`, at most 92 days, tables only, CSV download |
| Access | New permission `reports.read`: owner, admin, manager |
| Audit review | Date and user filters on the existing audit page |
| Security | Check against the plan's security requirements, `govulncheck`, `pnpm audit`. No penetration test |
| Load | k6 in Docker against a local stack: 30 tables, 120 guests, p95 under 500 ms |
| Backup | Database and uploaded images, cron, kept 14 days, restore proven by a test. Copy off the machine |
| Deployment | One machine in the shop, real domain with Let's Encrypt (DNS-01) |
| User manual | Thai Markdown in `docs/`, by role, no screenshots |

## Part 1: report API

`GET /api/v1/reports/{sales,menu-performance,table-usage}?from=YYYY-MM-DD&to=YYYY-MM-DD`

- Sales: one row per business day plus totals (bills, guests, subtotal, discount, service charge, rounding,
  total, cash, transfer) and the payments voided in the period.
- Menu performance: one row per dish and pricing type, most ordered first.
- Table usage: one row per table plus totals. A moved party counts at its last table. Minutes run from
  opening the table to closing the bill.
- `GET /api/v1/admin/audit-logs` also takes `from` and `to` (calendar days, not business days).

## Part 2: report screen and audit review

- `/admin/reports` (permission `reports.read`): four tables (daily sales, voided payments, dishes ordered, table
  use) for a range that starts as the current business day. Each table downloads as CSV (UTF-8 with a byte order
  mark for Excel; text that looks like a formula is prefixed with an apostrophe). Nothing refreshes by itself:
  change a date or reload the page.
- `/admin/audit` shows who did each action and filters by day; selecting a name shows that person's records.
  The audit API returns `actor_name`, so a manager does not need `users.read` for this.

## Part 3: security, load and backup

### Security check (2026-12-09)

`govulncheck ./...` and `pnpm audit` reported no known vulnerabilities. This was a code review against the
plan's 20 requirements, not a penetration test.

Fixed in this part:

| Finding | Fix |
|---|---|
| A staff order sent twice (lost answer, second tap) was placed twice | `POST /pos/sessions/{id}/orders` takes an optional `Idempotency-Key`; the order screen sends one |
| Guest order and push subscription had no request rate limit | 20 a minute per table session (per IP would block the whole shop) |
| The table token in `/t/<token>` was written to the nginx access log and could leave in a `Referer` header | Access log off for `/t/`, `Referrer-Policy: no-referrer` |
| No `X-Content-Type-Options` or `X-Frame-Options` | Added in nginx |
| Failed requests were logged with status 200 | The request log now records the status sent |
| `crypto.randomUUID` does not exist on plain-HTTP pages, so guests could not order there | Key made with `getRandomValues` |

Accepted as they are:

- QR tokens are stored readable, so a table sign can be printed again. They can be rotated.
- A repeated payment is refused by the balance check under a row lock, without an idempotency key.
- HTTPS is optional in the stack as shipped, and there is no HSTS header. Both belong to the production setup
  (part 4). Until then do not expose the system to the internet.

### Load test

```bash
infra/load/run.sh
```

30 open tables, 120 guests arriving over 3 minutes and polling every 5 s, one kitchen screen and two staff
screens, on a throwaway stack. Pass marks: p95 under 500 ms, under 1 % failed requests.

Result on the development PC, 2026-12-09: 7,580 requests, p95 10.7 ms, slowest 186 ms, none failed. Not
measured: WebSocket connections, reports over months of data, the shop's own hardware and Wi-Fi.

### Backup and restore

```bash
infra/backup/backup.sh                          # to backups/<time>/, removes folders older than 14 days
```

```bash
infra/backup/restore.sh backups/<time>          # replaces all current data; asks first
```

```bash
infra/backup/test-restore.sh                    # proves the round trip on a throwaway stack
```

Daily at 04:15, after the business day ends (`crontab -e`, with the real path):

```
15 4 * * * cd /path/to/moo-kratha-pos && infra/backup/backup.sh >> backups/backup.log 2>&1
```

The backup does not include `.env`; keep a copy apart from it. Backups on the same disk do not survive a disk
failure: copy them to another machine or a USB drive, and protect them, because they hold customer data and
password hashes.

## Part 4: guides and browser tests

- [deploy.md](deploy.md): installing on one machine in the shop. `docker-compose.prod.yml` makes the stack HTTPS
  only (redirect from port 80, HSTS) and caps container logs; `COMPOSE_FILE` in `.env` keeps every command on it.
  The API image now includes `vapid-keys`, so the shop machine needs only Docker.
- [manual.md](manual.md): Thai user manual by role.
- Browser test: the sale made in the POS flow appears in the reports and the CSV, and the audit log filters by person.

Not tried: issuing and renewing a real Let's Encrypt certificate, and an installation on a separate machine.
