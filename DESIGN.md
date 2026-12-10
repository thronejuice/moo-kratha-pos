# DESIGN — Moo Kratha POS

Reference direction: clean SaaS dashboard (Linear, Stripe). The longer Stitch prompt pack describes the target multi-branch product; this file holds the tokens the web app actually uses today. Business rules marked TBD in that pack stay undecided.

## Tokens (`apps/web/src/app/globals.css`)

| Token                  | Value                                                                                              | Use                                                            |
| ---------------------- | -------------------------------------------------------------------------------------------------- | -------------------------------------------------------------- |
| Font                   | Noto Sans Thai (thai + latin), loaded in `app/layout.tsx`                                          | All text; Geist Mono for the countdown                         |
| `--primary`            | `oklch(0.553 0.195 38.4)` (orange-700, about #c2410c)                                              | One primary action per page; matches `manifest.ts` theme_color |
| `--primary-foreground` | near white                                                                                         | Text on primary (contrast above 4.5:1)                         |
| `--radius`             | 0.625rem                                                                                           | Controls and cards                                             |
| Status colours         | green available, blue occupied, amber warning, red expired, purple payment pending, slate cleaning | `features/pos/pos-types.ts`                                    |

## Type scale

h1 24px, h2 20px, h3 16px, body 16px, small 14px. Status badges may use 12px but never smaller.

## Touch targets

Below the `sm` breakpoint buttons and inputs are 40px tall (44px for `lg`); from `sm` up they shrink to the dense desktop height (32px).

## Navigation

From `md` up: a fixed left sidebar (`เมนูหลัก`) grouped into หน้าร้าน, จัดการร้าน and รายงาน, with branch, account and sign-out at its foot. Below `md`: a top bar with the branch name and a bottom tab bar (`เมนูลัด`: โต๊ะ, ครัว, อนุมัติ by permission, plus เพิ่มเติม, which opens the sidebar as a full-screen drawer). Background is warm cream (`--background`, `--sidebar`); cards stay white. Table cards are white with a 4px status-coloured top border; warning, expired and cleaning also tint the card.

## Rules

- One primary (filled) button per page or dialog; secondary is outline; destructive is red.
- No horizontal page scroll at 375px.
- Visible focus ring on every control (`focus-visible:ring`).
- Dialog close label is Thai ("ปิด").
- Page titles follow `<page> · Moo Kratha POS` via the root `title.template`.
