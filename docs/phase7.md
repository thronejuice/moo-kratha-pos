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
