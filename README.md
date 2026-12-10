# Moo Kratha POS

ระบบ POS และบริหารจัดการร้านหมูกะทะ (Next.js + Go Fiber + PostgreSQL) รายละเอียดทั้งหมดอยู่ใน [PLAN.md](PLAN.md)

**สถานะ:** Phase 0–7 เสร็จตามแผน ยังไม่ได้ทดลองใช้ในร้านจริง · [คู่มือติดตั้ง](docs/deploy.md) · [คู่มือใช้งาน](docs/manual.md)

## โครงสร้าง

```text
apps/api      Go Fiber API (GORM, goose migrations, UUID v7)
apps/web      Next.js App Router + TypeScript + Tailwind + shadcn/ui
infra/nginx   Reverse proxy: /api/* -> api, ที่เหลือ -> web (same-origin)
ci/           Jenkins + SonarQube + ci-postgres (Docker Compose)
.githooks/    pre-commit, commit-msg, pre-push
```

## เครื่องมือที่ต้องมี

Go 1.27+, Node.js 26+, pnpm 12+, golangci-lint 2.x, Docker + Docker Compose

ถ้าติดตั้งไว้ใน `~/.local` ให้เพิ่มใน `~/.bashrc`:

```bash
export PATH="$HOME/.local/go/bin:$HOME/go/bin:$HOME/.local/node/bin:$HOME/.local/bin:$PATH"
```

## เริ่มต้นครั้งแรก

```bash
cp .env.example .env              # แล้วแก้รหัสผ่าน
git config core.hooksPath .githooks
pnpm install
```

แล้วตั้ง `JWT_SECRET` ใน `.env` (จำเป็น, สร้างด้วย `openssl rand -base64 48`)
และ `COOKIE_SECURE` (ค่าเริ่มต้น `true`; ตั้งเป็น `false` เฉพาะเมื่อเข้าผ่าน HTTP จากเครื่องอื่นจนกว่าจะมี HTTPS ใน Phase 5)

## ผู้ใช้และสิทธิ์ (Auth / RBAC / Audit)

- Access token (JWT, 15 นาที) เก็บในหน่วยความจำของเบราว์เซอร์เท่านั้น; refresh token (7 วัน) อยู่ใน cookie
  `HttpOnly; SameSite=Strict; Path=/api/v1/auth` และหมุนเวียนทุกครั้งที่ใช้ — ใช้ token เก่าซ้ำจะยกเลิกทั้งชุด
- รหัสผ่าน Argon2id (10–128 ตัวอักษร), ล็อก 5 นาทีหลังผิด 5 ครั้ง
- 6 บทบาท: owner, admin, manager, cashier, staff, kitchen (1 คน 1 บทบาท; จัดการได้เฉพาะบทบาทที่ต่ำกว่า)
- บันทึกการใช้งาน (audit log) ที่ `/admin/audit`
- การป้องกันหน้า `/admin` ฝั่งเว็บทำใน client (`AdminShell`) เพราะ refresh cookie จำกัดอยู่ที่ `/api/v1/auth`
  จึงไม่ถูกส่งให้ Next ตรวจ; backend ยังเป็นผู้ตัดสินสิทธิ์จริงทุกคำขอ

สร้างเจ้าของร้านคนแรก (รหัสผ่านถามแบบซ่อน ไม่รับผ่าน flag/env):

```bash
docker compose run --rm --entrypoint /usr/local/bin/seed-admin api -username owner -display-name "เจ้าของร้าน"
# หรือเมื่อรันบนเครื่อง:  cd apps/api && go run ./cmd/seed-admin -username owner -display-name "เจ้าของร้าน"
```

## ตั้งค่าร้าน โต๊ะ และโซน

- `/admin/settings`: ชื่อร้าน, VAT (%), ค่าบริการ (%), การปัดเศษยอดสุทธิ (`none`/`baht`), ข้อมูลสาขา — ราคาในระบบรวม VAT แล้ว
- `/admin/tables`: โซน และโต๊ะ (รหัสโต๊ะไม่ซ้ำภายในสาขา ไม่สนตัวพิมพ์เล็กใหญ่) แสดงแบบ Grid แยกตามโซน
- สิทธิ์: owner/admin ทำได้ทุกอย่าง, manager ดูตั้งค่า + จัดการโต๊ะ, cashier/staff ดูโต๊ะ, kitchen ไม่มีสิทธิ์
- โซนที่ยังมีโต๊ะลบไม่ได้; โต๊ะที่ถูกอ้างอิงภายหลัง (ออเดอร์) จะลบไม่ได้และต้องปิดใช้งานแทน

## เมนูอาหาร

- `/admin/menu`: หมวดหมู่ + เมนู ชื่อภาษาไทยอย่างเดียว; `pricing_type` เป็น `included` (รวมในแพ็กเกจ ราคา 0) หรือ `extra` (คิดเพิ่ม ราคารวม VAT ทศนิยมไม่เกิน 2 ตำแหน่ง)
- รูปภาพ: JPEG/PNG/WebP ไม่เกิน 2 MB ตรวจชนิดจากเนื้อไฟล์ แล้วแปลงเป็น JPEG กว้างไม่เกิน 800 px (ตัด EXIF) เก็บใน Docker volume `uploads` (`UPLOAD_DIR`) และเสิร์ฟสาธารณะที่ `/api/v1/media/menu/<uuid>.jpg`
- สิทธิ์: owner/admin/manager แก้ไขได้, cashier/staff/kitchen ดูได้
- ลบเมนูเป็น hard delete (ลบรูปด้วย); ถ้าภายหลังมีออเดอร์อ้างอิงจะลบไม่ได้และต้องปิดขายแทน

## แพ็กเกจ ประเภทลูกค้า และการคิดราคา

- `/admin/packages`: แพ็กเกจบุฟเฟ่ต์หลายแบบ แต่ละแบบมีราคาต่อหัว (ผู้ใหญ่ รวม VAT) ระยะเวลา เวลาแจ้งเตือนก่อนหมดเวลา (เช่น `15, 5` นาที) และเมนูแบบ `included` ที่สั่งได้
- ประเภทลูกค้า: จ่ายเป็น % ของราคาแพ็กเกจ (100 = เต็ม, 50 = ครึ่ง, 0 = ฟรี) กำหนดช่วงความสูงได้ (ต่ำสุดรวม สูงสุดไม่รวม) ช่วงที่เปิดใช้งานห้ามทับกัน
- `/admin/pricing` และ `POST /admin/pricing/quote`: คำนวณบิลโดยไม่บันทึกอะไร กฎอยู่ใน `internal/pricing` (ไม่ผูกกับ DB/HTTP):
  ราคารวม VAT แล้ว (รายงาน VAT ไม่บวกเพิ่ม) · ปัดแต่ละบรรทัดเป็น 2 ตำแหน่ง · ค่าบริการ % บวกบนยอดรวม (และมี VAT ด้วย) · ปัดเศษเป็นบาทเฉพาะยอดสุทธิสุดท้ายเมื่อเปิด `rounding_mode=baht`
- ข้อมูล DEMO (เฉพาะ `APP_ENV=development` และต้องมีร้านแล้ว): Standard 299 / Premium 399, เด็ก 100–130 ซม. ครึ่งราคา, ต่ำกว่า 100 ซม. ฟรี

```bash
# บนเครื่อง (ต้องรัน seed-admin ก่อน)
cd apps/api && APP_ENV=development go run ./cmd/seed-demo
# ใน Docker (ต้องตั้ง APP_ENV=development ใน .env)
docker compose run --rm --entrypoint /usr/local/bin/seed-demo api
```

## โต๊ะและ Dining Session (POS)

หน้า `/admin/pos` แสดงโต๊ะทั้งหมดพร้อมสถานะที่คำนวณจากเวลาเซิร์ฟเวอร์ (ว่าง / มีลูกค้า / ใกล้หมดเวลา / หมดเวลา / รอทำความสะอาด) กดโต๊ะว่างเพื่อเปิดโต๊ะ เลือกแพ็กเกจและจำนวนลูกค้าแต่ละประเภท เวลาเริ่มและหมดเวลาถูกกำหนดโดย API ต่อเวลาได้ครั้งละ 15/30/60 นาที ย้ายโต๊ะ แก้จำนวนคน หรือยกเลิกโต๊ะ (พร้อมเหตุผล) ได้ตามสิทธิ์ ใน dialog ของโต๊ะกด "สั่งอาหาร" เพื่อส่งออเดอร์ (เมนูที่รวมในแพ็กเกจต้องอยู่ในแพ็กเกจของโต๊ะนั้น ส่วนเมนูพิเศษคิดเงินเพิ่ม) เปลี่ยนสถานะรายการ (รอทำ → กำลังทำ → เสิร์ฟแล้ว) ยกเลิกรายการ และดูบิลปัจจุบัน ชื่อและราคาของรายการถูกบันทึกไว้ตอนสั่ง เมื่อลูกค้าขอเช็คบิลกด "เรียกเก็บเงิน" (หยุดรับออเดอร์) ใส่ส่วนลดได้ 1 รายการต่อบิล (ต้องมีสิทธิ์และเหตุผล) รับเงินสด (คำนวณเงินทอน) หรือโอนเงิน (เลขอ้างอิง) ยกเลิกการชำระได้พร้อมเหตุผลก่อนปิดโต๊ะ แล้วกด "ปิดโต๊ะ" เมื่อยอดค้างเป็นศูนย์ ระบบออกเลขใบเสร็จและเก็บบิลที่ชำระจริงไว้ พิมพ์ใบเสร็จขนาด 80 มม. ที่ `/admin/pos/receipt/<session>` (ไม่ใช่ใบกำกับภาษี) โต๊ะจะเข้าสถานะรอทำความสะอาดจนกว่าพนักงานกดว่าพร้อม (ปิดขั้นตอนนี้ได้ในตั้งค่าร้าน) รายละเอียดการตัดสินใจของ Phase 2 อยู่ใน [docs/phase2.md](docs/phase2.md)

**Phase 3 (กำลังทำ):** QR สั่งอาหารเอง แต่ละโต๊ะมี QR ถาวร (`GET /admin/tables/{id}/qr`, หมุนใหม่ได้) ลูกค้าสแกนแล้วได้ token ผูกกับ session ของโต๊ะนั้น ใช้ดูเมนู เวลาที่เหลือ และออเดอร์ของโต๊ะผ่าน `/customer/*` โดยไม่ต้องล็อกอิน สั่งอาหารได้ที่ `POST /customer/orders` (ต้องมี `Idempotency-Key` กันส่งซ้ำ จำกัดจำนวนตามตั้งค่าร้าน) และยกเลิกรายการที่ยังรอทำได้ภายใน 60 วินาที ฝั่งเว็บ: ลูกค้าเปิด `/t/<token>` (มือถือ มี เมนู / ตะกร้า / ออเดอร์ / เวลาถอยหลัง) ส่วน manager กด "QR" ที่โต๊ะในหน้าโต๊ะและโซนเพื่อพิมพ์ป้าย QR (`/admin/tables/<id>/qr`) หรือสร้าง QR ใหม่ และตั้งขีดจำกัดการสั่งได้ในหน้าตั้งค่าร้าน การตัดสินใจอยู่ใน [docs/phase3.md](docs/phase3.md)

**Phase 4 (กำลังทำ):** เตือนเวลาแบบ real-time ตารางงานแจ้งเตือนอยู่ใน PostgreSQL (`session_timer_jobs`) worker เดียวในโปรเซส API ดึงงานที่ถึงเวลาด้วย `SKIP LOCKED` (รันหลาย instance ได้ ไม่ส่งซ้ำ) แล้วเก็บเป็น `notification_events` (เตือน 30/10/5 นาที, หมดเวลา, ออเดอร์จาก QR) ตั้งค่าได้ด้วย `TIMER_WORKER_ENABLED` และ `TIMER_WORKER_INTERVAL` ส่งต่อแบบ real-time ผ่าน WebSocket (`/api/v1/ws`) ด้วย ticket ใช้ครั้งเดียวอายุ 30 วินาที แยกห้องตามสาขา/โต๊ะของลูกค้า กรองตามสิทธิ์ และส่งข้อความที่พลาดย้อนหลัง 10 นาทีเมื่อเชื่อมต่อใหม่ การตัดสินใจอยู่ใน [docs/phase4.md](docs/phase4.md)

**Phase 5:** จอร้าน `/monitor` (สถานะโต๊ะ เวลาถอยหลัง การแจ้งเตือนของวันนี้ เสียงเตือน), Web Push เตือนเวลาให้ลูกค้า (ต้องตั้ง `VAPID_*`), PWA และ HTTPS แบบเลือกเปิด การตัดสินใจอยู่ใน [docs/phase5.md](docs/phase5.md)

**Phase 6:** จอครัว `/kitchen` (การ์ดต่อออเดอร์ รับ/พร้อมเสิร์ฟ/เสิร์ฟแล้ว กรองตามสถานี เสียงออเดอร์ใหม่) การตัดสินใจอยู่ใน [docs/phase6.md](docs/phase6.md)

**Phase 7:** รายงานที่ `/admin/reports`, ตรวจความปลอดภัย, load test (`infra/load/run.sh`), backup/restore (`infra/backup/`) และการติดตั้งแบบ production ([docs/deploy.md](docs/deploy.md)) การตัดสินใจอยู่ใน [docs/phase7.md](docs/phase7.md)

## พัฒนาบนเครื่อง (ประหยัด RAM: รันแค่ Postgres ใน Docker)

```bash
docker compose up -d postgres
set -a && . ./.env && set +a

cd apps/api
go run ./cmd/migrate up           # apply migrations
go run ./cmd/api                  # http://localhost:8081/api/v1/health

cd ../web
pnpm dev                          # http://localhost:3000 (proxy /api -> :8081)
```

## รันแบบ production-like

```bash
docker compose up -d --build      # http://localhost
```

## HTTPS สำหรับมือถือ (Web Push)

Web Push ใช้ได้บน `http://localhost` หรือ HTTPS เท่านั้น มือถือในวง LAN จึงต้องใช้ HTTPS:

1. ติดตั้ง [mkcert](https://github.com/FiloSottile/mkcert) รัน `mkcert -install` แล้วติดตั้ง CA (`mkcert -CAROOT`) บนมือถือ
2. สร้างใบรับรอง (แทน IP ด้วยของเครื่องคุณ): `mkcert -cert-file infra/nginx/certs/cert.pem -key-file infra/nginx/certs/key.pem 192.168.1.10 localhost`
3. ตั้ง `VAPID_*` ใน `.env` (สร้าง key: `cd apps/api && go run ./cmd/vapid-keys`)
4. `docker compose -f docker-compose.yml -f docker-compose.https.yml up -d --build`

## คำสั่งตรวจคุณภาพ

| งาน | API (`apps/api`) | Web (`apps/web`) |
|---|---|---|
| Format | `gofmt -w .` | `pnpm format` |
| Lint | `golangci-lint run ./...` | `pnpm lint` |
| Typecheck | `go vet ./...` | `pnpm typecheck` |
| Unit test | `go test ./...` | `pnpm test` |
| Integration | `DATABASE_URL=postgres://.../moo_kratha_test go test -tags=integration ./tests/integration/...` (ชื่อ DB ต้องลงท้าย `_test` เพราะเทสต์ล้างตารางทั้งหมด) | — |
| Coverage | `go test ./internal/... -coverpkg=./internal/... -coverprofile=coverage.out` | `pnpm test:coverage` |

## E2E ผ่านเบราว์เซอร์ (Playwright)

ทดสอบ flow จริงทุกหน้า admin ผ่าน nginx → web + api → postgres ด้วย Google Chrome ที่ติดตั้งในเครื่อง (ไม่ต้องโหลดเบราว์เซอร์เพิ่ม):
login/ล็อกเอาต์, สร้างผู้ใช้, ตั้งค่าร้าน, โซน/โต๊ะ, เมนู + อัปโหลดรูป (รวมไฟล์ปลอม), แพ็กเกจ + ประเภทลูกค้า (ช่วงความสูงทับกัน),
คำนวณราคา (ค่าบริการ 10% + ปัดเป็นบาท = 965.00), audit log และสิทธิ์ของ cashier

```bash
apps/e2e/run.sh              # สร้าง stack ชั่วคราว (project mkp-e2e, พอร์ต 8088/55432) → seed → รัน → ลบทิ้ง
E2E_KEEP=1 apps/e2e/run.sh   # เก็บ stack ไว้ดูต่อที่ http://localhost:8088
```

ต้องมี Docker, pnpm, Chrome และไฟล์ `.env` (ตั้ง `JWT_SECRET`) รหัสผ่าน owner สุ่มใหม่ทุกครั้งและส่งผ่าน environment เท่านั้น
ใช้ RAM เพิ่มราว 1 GB ระหว่างรัน จึงยังไม่ได้ใส่ใน Jenkins pipeline

## Migration

- ใช้ `goose` แบบไฟล์ SQL ใน `apps/api/migrations/` เท่านั้น **ห้ามใช้ GORM AutoMigrate**
- สร้างไฟล์ใหม่: `NNNNN_description.sql` มีทั้ง `-- +goose Up` และ `-- +goose Down`
- คำสั่ง: `go run ./cmd/migrate [up|down|status|redo|reset]`

## API Contract

`apps/api/openapi.yaml` คือ contract หลัก แก้ไฟล์นี้ใน PR เดียวกับที่แก้ endpoint แล้วรัน:

```bash
pnpm --filter web gen:api         # สร้าง src/lib/api/schema.d.ts
```

## Git workflow

- Branch: `feat/...`, `fix/...`, `chore/...` → Pull Request เข้า `main`
- Commit: [Conventional Commits](https://www.conventionalcommits.org/) เช่น `feat(api): add readiness endpoint`
- Hooks: `pre-commit` (format + lint), `commit-msg` (ตรวจรูปแบบ), `pre-push` (test + typecheck)
- `main` ตั้ง branch protection ให้ต้องผ่าน Jenkins ก่อน merge

## CI: Jenkins + SonarQube

```bash
cd ci
echo "SONAR_DB_PASSWORD=<ตั้งรหัสเอง>" > .env
sudo sysctl -w vm.max_map_count=262144   # SonarQube ต้องใช้ (ทำทุกครั้งหลังบูต)
docker compose --profile sonar up -d --build
```

**SonarQube** (`http://localhost:9000`)
1. Login `admin/admin` แล้วเปลี่ยนรหัส
2. สร้าง Quality Gate 2 ตัว (Quality Gates → Create):
   - `api-phase0`: Coverage on New Code ≥ 60%, Reliability/Security Rating on New Code = A, Duplicated Lines on New Code ≤ 3%
   - `web-phase0`: เหมือนกันแต่ **ไม่มีเงื่อนไข Coverage**
3. สร้าง project `moo-kratha-pos-api` ผูกกับ `api-phase0` และ `moo-kratha-pos-web` ผูกกับ `web-phase0`
4. My Account → Security → สร้าง Global Analysis Token

**Jenkins** (`http://localhost:8080`, รหัสปลดล็อก: `docker logs jenkins`)
1. Manage Jenkins → Credentials → เพิ่ม
   - `sonar-token`: Secret text = token จาก SonarQube
   - `github-token`: Username with password = GitHub username + fine-grained token
     (สิทธิ์ของ repo นี้: Contents: Read, Commit statuses: Read and write, Pull requests: Read, Metadata: Read)
2. New Item → **Multibranch Pipeline** → Branch Source: GitHub, credential `github-token`, URL ของ repo
3. Scan Multibranch Pipeline Triggers → Periodically if not otherwise run: 2 minutes

> Jenkins อยู่ในเครื่อง GitHub เรียก webhook เข้ามาไม่ได้ จึงใช้การสแกนทุก 2 นาที แต่สถานะ ✓/✗ ส่งกลับไป GitHub ได้ (ขาออก)

> SonarQube Community ไม่รองรับการวิเคราะห์แยก branch/PR ทุก build จะอัปเดต project เดียวกัน Quality Gate ยังตรวจ "New Code" ได้ตามปกติ

## License

[MIT](LICENSE)
