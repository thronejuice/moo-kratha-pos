# คู่มือติดตั้งใช้งานจริง

ติดตั้งบนเครื่องเดียวในร้าน อุปกรณ์ทุกเครื่อง (POS, จอครัว, จอร้าน, มือถือลูกค้า) เข้าผ่าน Wi-Fi/LAN ของร้านด้วย
โดเมนจริงและ HTTPS ตัวอย่างใช้ชื่อ `pos.example.com` และ IP `192.168.1.10` ให้แทนด้วยของคุณ

> ขั้นตอนใบรับรอง Let's Encrypt (ข้อ 4) ยังไม่ได้ทดลองกับโดเมนจริง ส่วนการตั้งค่า HTTPS ของ nginx ทดลองแล้วด้วย
> ใบรับรองที่ออกเอง

**ห้ามตั้ง port forwarding จากอินเทอร์เน็ตเข้าเครื่องนี้** ระบบออกแบบให้ใช้ในวง LAN ของร้าน และยังไม่ผ่านการทดสอบเจาะระบบ

## 1. สิ่งที่ต้องมี

- เครื่อง Linux (Ubuntu LTS) RAM 4 GB ขึ้นไป ดิสก์ว่าง 20 GB ขึ้นไป ต่อสาย LAN และมีเครื่องสำรองไฟ
- Docker Engine และ Docker Compose plugin, `git`, `openssl`
- โดเมนที่คุณแก้ DNS ได้ (ผู้ให้บริการ DNS ต้องมี API สำหรับต่ออายุใบรับรองอัตโนมัติ)
- Router ของร้านที่จองหมายเลข IP ให้เครื่องได้

## 2. เตรียมเครื่องและเครือข่าย

1. จอง IP ของเครื่องใน router (DHCP reservation) เช่น `192.168.1.10`
2. สร้าง DNS record ชนิด A: `pos.example.com` ชี้ไปที่ `192.168.1.10`
3. router บางรุ่นปฏิเสธชื่อโดเมนที่ชี้ไป IP ภายใน (DNS rebind protection) ให้ยกเว้นโดเมนนี้ หรือกำหนดชื่อนี้ใน DNS
   ของ router เอง การกำหนดใน router ยังทำให้ใช้งานในร้านได้ตอนอินเทอร์เน็ตล่ม
4. ให้เครื่องตั้งเวลาอัตโนมัติและ Docker เริ่มเองเมื่อเปิดเครื่อง (เวลาของโต๊ะคิดจากนาฬิกาเครื่องนี้)

```bash
sudo timedatectl set-ntp true
```

```bash
sudo systemctl enable --now docker
```

5. เปิดให้เข้าได้เฉพาะพอร์ต 80 และ 443 จากวง LAN (พอร์ตฐานข้อมูลผูกกับ `127.0.0.1` อยู่แล้ว) โปรดทราบว่าพอร์ตที่
   Docker เปิดจะข้ามกฎของ `ufw`

## 3. ติดตั้งโปรแกรมและตั้งค่า

```bash
git clone https://github.com/thronejuice/moo-kratha-pos.git
```

```bash
cd moo-kratha-pos
```

```bash
cp .env.example .env
```

```bash
chmod 600 .env
```

แก้ `.env`:

| ค่า | ตั้งเป็น |
|---|---|
| `APP_ENV` | `production` |
| `APP_URL` | `https://pos.example.com` |
| `HTTP_PORT` | `80` |
| `POSTGRES_PASSWORD` | ผลของ `openssl rand -hex 24` (ใช้เฉพาะตัวอักษรและตัวเลข เพราะอยู่ใน URL ของฐานข้อมูล) |
| `JWT_SECRET` | ผลของ `openssl rand -base64 48` |
| `COOKIE_SECURE` | `true` |
| `TIMEZONE` | `Asia/Bangkok` |

เพิ่มบรรทัดนี้ เพื่อให้ทุกคำสั่ง รวมทั้ง backup และ restore ใช้การตั้งค่า production:

```
COMPOSE_FILE=docker-compose.yml:docker-compose.prod.yml
```

`POSTGRES_PASSWORD` มีผลตอนสร้างฐานข้อมูลครั้งแรกเท่านั้น เก็บสำเนา `.env` ไว้ในที่ปลอดภัยนอกเครื่อง และห้าม commit

## 4. ใบรับรอง HTTPS (Let's Encrypt แบบ DNS-01)

DNS-01 พิสูจน์ความเป็นเจ้าของโดเมนผ่าน DNS จึงไม่ต้องเปิดเครื่องออกอินเทอร์เน็ต ตัวอย่างใช้ Cloudflare ผู้ให้บริการอื่น
ให้ใช้ plugin ของ certbot ที่ตรงกัน

```bash
sudo apt install certbot python3-certbot-dns-cloudflare
```

สร้าง API token ของ DNS ที่แก้ได้เฉพาะโซนของโดเมนนี้ แล้วเก็บใน `/root/cloudflare.ini` (สิทธิ์ `600`):

```
dns_cloudflare_api_token = <token ของคุณ>
```

สร้างสคริปต์ `/etc/letsencrypt/renewal-hooks/deploy/moo-kratha.sh` (สิทธิ์ `755`) แก้ `APP` และชื่อโดเมนให้ตรง:

```sh
#!/bin/sh
set -e
APP=/home/pos/moo-kratha-pos
LIVE=/etc/letsencrypt/live/pos.example.com
mkdir -p "$APP/infra/nginx/certs"
cp "$LIVE/fullchain.pem" "$APP/infra/nginx/certs/cert.pem"
install -m 600 "$LIVE/privkey.pem" "$APP/infra/nginx/certs/key.pem"
cd "$APP"
# ตอนออกใบรับรองครั้งแรก nginx ยังไม่ได้รัน
docker compose ps --status running nginx -q | grep -q . && docker compose exec -T nginx nginx -s reload || true
```

ออกใบรับรอง:

```bash
sudo certbot certonly --dns-cloudflare --dns-cloudflare-credentials /root/cloudflare.ini -d pos.example.com
```

ครั้งแรกให้รันสคริปต์เองหนึ่งครั้ง:

```bash
sudo /etc/letsencrypt/renewal-hooks/deploy/moo-kratha.sh
```

certbot ต่ออายุเองและเรียกสคริปต์นี้ ตรวจได้ด้วย `sudo certbot renew --dry-run` การต่ออายุต้องมีอินเทอร์เน็ต
ใบรับรองมีอายุจำกัด ถ้าต่ออายุไม่สำเร็จนาน มือถือลูกค้าจะเปิดหน้าไม่ได้

## 5. เปิดระบบครั้งแรก

```bash
docker compose up -d --build --wait
```

สร้างบัญชีเจ้าของร้าน (ระบบถามรหัสผ่านแบบซ่อน อย่างน้อย 10 ตัวอักษร):

```bash
docker compose run --rm --entrypoint /usr/local/bin/seed-admin api -username owner -display-name "เจ้าของร้าน"
```

อย่ารัน `seed-demo` บนเครื่องจริง ให้สร้างแพ็กเกจและเมนูจากหน้าเว็บตาม [คู่มือใช้งาน](manual.md)

### การแจ้งเตือนบนมือถือลูกค้า (ไม่บังคับ)

```bash
docker compose run --rm -T --entrypoint /usr/local/bin/vapid-keys api
```

คัดลอกสองบรรทัดที่ได้ลง `.env` เพิ่ม `VAPID_SUBJECT=mailto:<อีเมลของร้าน>` แล้วรัน `docker compose up -d` อีกครั้ง
การแจ้งเตือนส่งผ่านบริการของเบราว์เซอร์ จึงต้องมีอินเทอร์เน็ต

## 6. ตั้งเวลา backup

เปิด `crontab -e` แล้วใส่ (แก้ path):

```
15 4 * * * cd /home/pos/moo-kratha-pos && BACKUP_DIR=/mnt/backup infra/backup/backup.sh >> /home/pos/backup.log 2>&1
```

`/mnt/backup` ควรเป็นดิสก์อีกลูกหรือ USB drive ผู้ใช้ที่ตั้ง cron ต้องเรียก `docker` ได้ ตรวจ `backup.log` เป็นระยะ
เพราะระบบไม่แจ้งเตือนเมื่อ backup ล้มเหลว

กู้คืน (**ข้อมูลหลังเวลา backup จะหายทั้งหมด** สคริปต์ถามยืนยันก่อน):

```bash
infra/backup/restore.sh /mnt/backup/<เวลา>
```

กู้คืนบนเครื่องใหม่: ทำข้อ 2–4 โดยใช้ `.env` เดิม รัน `docker compose up -d --build --wait` แล้วรัน `restore.sh`

## 7. ตรวจหลังติดตั้ง

- [ ] `https://pos.example.com` เปิดได้จากมือถือที่ต่อ Wi-Fi ร้าน โดยไม่มีคำเตือนใบรับรอง
- [ ] `http://pos.example.com` เด้งไป HTTPS
- [ ] `https://pos.example.com/api/v1/ready` ตอบ `"status":"ready"`
- [ ] เปิดโต๊ะ สแกน QR สั่งอาหาร ออเดอร์ขึ้นที่ `/kitchen` และมีเสียง (ต้องกด "เปิดเสียง" ก่อน)
- [ ] รับเงิน ปิดโต๊ะ พิมพ์ใบเสร็จ และเห็นยอดใน `/admin/reports`
- [ ] รีสตาร์ตเครื่อง แล้วระบบกลับมาเอง
- [ ] backup หนึ่งครั้ง และลองกู้คืนบนเครื่องสำรอง

QR ที่พิมพ์ติดโต๊ะชี้ไปที่ที่อยู่ซึ่งใช้เปิดหน้าพิมพ์ ให้พิมพ์ QR ขณะเปิดผ่าน `https://pos.example.com` เท่านั้น

## 8. อัปเดตเวอร์ชัน

ทำนอกเวลาเปิดร้าน

```bash
infra/backup/backup.sh
```

```bash
git pull
```

```bash
docker compose up -d --build --wait
```

ถ้าเวอร์ชันใหม่มีปัญหา ให้ `git checkout` กลับเวอร์ชันเดิม รัน `docker compose up -d --build` และกู้คืนจาก backup
ที่ทำก่อนอัปเดต เพราะโครงสร้างฐานข้อมูลอาจเปลี่ยนไปแล้ว

## 9. เมื่อมีปัญหา

| อาการ | ตรวจ |
|---|---|
| เปิดหน้าเว็บไม่ได้ | `docker compose ps` และ `docker compose logs --tail=50 nginx api web` |
| มือถือเตือนใบรับรอง | วันหมดอายุ: `sudo certbot certificates` |
| ชื่อโดเมนเปิดไม่ได้ในร้าน | DNS rebind protection ของ router (ข้อ 2) |
| พนักงานเข้าระบบไม่ได้หลังรหัสผิดหลายครั้ง | บัญชีล็อก 5 นาที หรือผู้ดูแลตั้งรหัสใหม่ |
| ดิสก์ใกล้เต็ม | `docker system df` และโฟลเดอร์ backup |
