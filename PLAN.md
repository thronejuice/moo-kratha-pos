# Moo Kratha POS & Smart Restaurant Management System
## Product Requirements, System Architecture และ Implementation Plan

- **Project:** Moo Kratha POS
- **Document:** `PLAN.md`
- **Version:** 1.0
- **Status:** Initial specification for development
- **Primary stack:** Next.js + Go Fiber
- **Database:** PostgreSQL
- **Realtime / Scheduling:** WebSocket + Redis
- **Deployment target:** Docker Compose

---

## 1. Project Overview

พัฒนาระบบบริหารจัดการร้านหมูกะทะแบบครบวงจร ประกอบด้วยระบบ POS, การจัดการโต๊ะ, การสั่งอาหารผ่าน QR Code, ระบบจับเวลาการรับประทานอาหาร, การแจ้งเตือนลูกค้าและพนักงาน, Kitchen Display System (KDS), จอมอนิเตอร์ภายในร้าน และรายงานการขาย

ลูกค้าไม่จำเป็นต้องติดตั้ง Native Application สามารถสแกน QR Code ที่โต๊ะเพื่อเปิด Customer Web App/PWA และสั่งอาหารได้ ระบบจะเชื่อมโยงคำสั่งซื้อกับ Dining Session ของโต๊ะนั้น

ระบบจับเวลาต้องทำงานจากฝั่ง Server โดยใช้เวลาเริ่มต้นและเวลาสิ้นสุดที่บันทึกใน PostgreSQL เป็นแหล่งข้อมูลหลัก ไม่พึ่งพา Timer ใน Browser ของลูกค้า

### 1.1 Objectives

1. ลดภาระพนักงานในการรับออเดอร์
2. ให้ลูกค้าสั่งอาหารผ่านโทรศัพท์ได้ด้วยตนเอง
3. จัดการโต๊ะ รอบการใช้บริการ และเวลาบุฟเฟต์ได้ถูกต้อง
4. แจ้งเตือนลูกค้าก่อนหมดเวลาและเมื่อหมดเวลา
5. แจ้งเตือนพนักงานผ่านจอมอนิเตอร์และลำโพง
6. ส่งออเดอร์ไปยังครัวแบบ Real-time
7. รวมข้อมูลการขาย การชำระเงิน และการดำเนินงานไว้ในระบบเดียว
8. ออกแบบให้สามารถขยายเป็นหลายสาขาได้ในอนาคต

### 1.2 Scope

**In Scope**
- Authentication และ Role-Based Access Control (RBAC)
- Restaurant / Branch / Table Management
- Menu และ Category Management
- Dining Session และ Timer
- QR Code Ordering
- POS และ Order Management
- Payment และ Receipt
- Kitchen Display System
- Restaurant Monitor
- WebSocket Realtime Events
- Web Push Notification
- Speaker / Browser Audio Notification
- Sales Reports
- Audit Log
- System Settings
- Docker-based deployment

**Out of Scope for MVP**
- Native iOS / Android applications
- ระบบบัญชีเต็มรูปแบบ
- ระบบจัดซื้อและคลังวัตถุดิบเต็มรูปแบบ
- ระบบสมาชิกสะสมแต้มขั้นสูง
- การเชื่อมต่อ Payment Gateway โดยตรง
- การเชื่อมต่อเครื่องพิมพ์หลายยี่ห้อแบบ Universal
- Multi-branch analytics ขั้นสูง

---

## 2. Users and Roles

| Role | Responsibilities |
|---|---|
| Owner | ตั้งค่าร้าน ดูรายงาน และจัดการผู้ดูแล |
| Admin | จัดการผู้ใช้ เมนู โต๊ะ และค่าระบบ |
| Manager | เปิด/ปิดโต๊ะ อนุมัติส่วนลด/ต่อเวลา ดูรายงาน |
| Cashier | POS รับชำระเงิน ออกใบเสร็จ |
| Staff | เปิดโต๊ะ ดูโต๊ะ รับคำขอจากลูกค้า |
| Kitchen | ดูและอัปเดตสถานะออเดอร์ |
| Customer | ดูเมนู สั่งอาหาร และดูเวลาของโต๊ะ |
| Monitor Device | แสดงข้อมูลโต๊ะและเหตุการณ์ภายในร้าน |

ทุก API ที่เกี่ยวข้องกับพนักงานต้องตรวจสอบ Authentication และ Permission จาก Backend ห้ามใช้การซ่อนปุ่มบน Frontend เป็นมาตรการควบคุมสิทธิ์เพียงอย่างเดียว

---

## 3. Applications / Interfaces

ระบบใช้ Next.js Application เดียว โดยแยก Route และ Layout ตามกลุ่มผู้ใช้งาน

| Interface | Audience | Main Features |
|---|---|---|
| Admin Dashboard | Owner / Admin | ตั้งค่าร้าน ผู้ใช้ เมนู โต๊ะ และรายงาน |
| POS | Cashier / Staff | เปิดโต๊ะ ออเดอร์ ชำระเงิน ปิดโต๊ะ |
| Customer Ordering | Customer | QR Menu, Cart, Order Status, Timer |
| Kitchen Display (KDS) | Kitchen | รับออเดอร์และอัปเดตสถานะอาหาร |
| Restaurant Monitor | Staff / Customer-facing display | แสดงเวลา สถานะโต๊ะ และประกาศ |
| Manager Dashboard | Manager | ภาพรวมการดำเนินงานและอนุมัติรายการ |

### 3.1 Suggested Routes

```text
/login
/admin
/admin/users
/admin/roles
/admin/tables
/admin/menu
/admin/settings
/admin/reports

/pos
/pos/tables
/pos/orders
/pos/payments

/customer/qr/[token]
/customer/session/[sessionToken]
/customer/orders

/kitchen
/monitor
```

Customer routes ต้องตรวจสอบ QR Token และ Session Token ฝั่ง Backend ก่อนอนุญาตให้ดูหรือสร้างคำสั่งซื้อ

---

## 4. Core Business Workflows

### 4.1 Open Table Workflow

1. พนักงานเข้าสู่ POS
2. เลือกโต๊ะที่มีสถานะ `available`
3. เลือกรูปแบบการคิดเงิน / แพ็กเกจ / จำนวนผู้ใช้บริการ ตามนโยบายร้าน
4. ระบุจำนวนผู้ใหญ่ เด็ก หรือประเภทลูกค้า หากร้านต้องการ
5. ระบบสร้าง Dining Session
6. Backend กำหนด `started_at`, `duration_minutes`, `expires_at`
7. ระบบเปลี่ยนสถานะโต๊ะเป็น `occupied`
8. ระบบสร้างหรือเปิดใช้งาน QR Session สำหรับโต๊ะ
9. Timer Scheduler สร้างงานแจ้งเตือนตามกำหนด
10. POS และ Monitor ได้รับ Realtime Event

**Business Rules**
- โต๊ะหนึ่งมี Active Dining Session ได้ไม่เกินหนึ่งรายการในเวลาเดียวกัน
- การเปิดโต๊ะต้องทำผ่าน Database Transaction
- การเปิดโต๊ะซ้ำต้องถูกปฏิเสธหรือจัดการเป็น Idempotent Operation
- เวลาเริ่มต้นและเวลาสิ้นสุดต้องมาจาก Server
- ต้องเก็บประวัติผู้เปิดโต๊ะและเวลาที่เปิด

### 4.2 QR Ordering Workflow

1. ลูกค้าสแกน QR Code ประจำโต๊ะ
2. Next.js เปิดหน้า Customer Ordering
3. Frontend ส่ง QR Token ไปยัง `POST /api/v1/qr/resolve`
4. Backend ตรวจสอบ Token, สาขา, โต๊ะ และ Active Session
5. Backend ส่งข้อมูล Session แบบจำกัดสิทธิ์กลับมา
6. ลูกค้าเลือกเมนูและเพิ่มลง Cart
7. ลูกค้ากดยืนยันออเดอร์
8. Backend ตรวจสอบ Session ยัง Active และรับออเดอร์ได้
9. Backend ตรวจสอบราคา สถานะเมนู และจำนวน
10. บันทึก Order และ Order Items ภายใน Transaction
11. สร้าง Realtime Event ส่งไป POS และ KDS
12. Customer App แสดงเลขออเดอร์และสถานะ

**Business Rules**
- ลูกค้าหลายคนสามารถสั่งอาหารในโต๊ะเดียวกันได้ โดยผูกกับ Dining Session เดียวกัน
- ลูกค้าไม่สามารถแก้ราคาใน Request เพื่อเปลี่ยนราคาสินค้าได้
- Backend ต้องคำนวณยอดรวมจากราคาปัจจุบันในฐานข้อมูล
- ใช้ Idempotency Key สำหรับป้องกันการกดส่งออเดอร์ซ้ำ
- ต้องกำหนดนโยบายว่าอนุญาตให้สั่งอาหารได้ถึงเวลาใด เช่น ก่อนหมดเวลาเท่านั้น หรือให้พนักงานเป็นผู้ควบคุม
- เมื่อ Session ถูกปิด ต้องไม่สามารถสร้าง Order ใหม่ได้
- ต้องมีนโยบายจัดการเมนูหมด / ปิดขายระหว่างที่ลูกค้าเปิดหน้าเมนู

### 4.3 Kitchen Workflow

```text
pending -> accepted -> preparing -> ready -> served
```

- ออเดอร์ใหม่ปรากฏบน KDS แบบ Real-time
- พนักงานครัวกดรับออเดอร์
- เปลี่ยนสถานะเป็นกำลังเตรียม
- เมื่อเสร็จให้เปลี่ยนเป็นพร้อมเสิร์ฟ
- พนักงานเสิร์ฟสามารถเปลี่ยนเป็นเสิร์ฟแล้ว
- เก็บผู้เปลี่ยนสถานะและ Timestamp ทุกครั้ง
- รองรับการแยก Station เช่น Meat, Vegetable, Drink ในระยะถัดไป

### 4.4 Payment and Close Table Workflow

1. พนักงานเปิดหน้าสรุปยอดของ Dining Session
2. Backend รวมรายการอาหาร ค่าบริการ ภาษี ส่วนลด และยอดที่ชำระแล้ว
3. พนักงานเลือกช่องทางชำระเงิน
4. Backend บันทึก Payment
5. เมื่อยอดชำระครบและได้รับอนุญาตให้ปิดโต๊ะ พนักงานกดปิด Session
6. Backend ปิด Session และยกเลิก Scheduled Jobs ที่ยังไม่ทำงาน
7. QR Session เดิมถูกเพิกถอน
8. โต๊ะเปลี่ยนเป็น `cleaning` หรือ `available` ตาม Workflow ร้าน
9. Monitor และ POS ได้รับ Event

**Important:** การปิดโต๊ะและการบันทึกการชำระเงินต้องทำใน Transaction ที่เหมาะสม ป้องกันยอดค้างหรือ Session ถูกปิดโดยไม่มีการชำระเงินตามนโยบาย

---

## 5. Table and Dining Session

### 5.1 Table Status

| Status | Meaning |
|---|---|
| `available` | โต๊ะว่าง |
| `occupied` | มีลูกค้า |
| `warning` | ใกล้หมดเวลา |
| `expired` | หมดเวลาตามแพ็กเกจ |
| `payment_pending` | รอชำระเงิน |
| `cleaning` | กำลังทำความสะอาด |
| `disabled` | ปิดใช้งานโต๊ะ |

สถานะที่แสดงบนหน้าจอสามารถคำนวณจาก Session และเวลาได้ ไม่จำเป็นต้องบันทึกทุกสถานะเป็นค่าถาวรในตารางโต๊ะ

### 5.2 Dining Session Fields

ข้อมูลสำคัญ:
- `id`
- `restaurant_id`
- `branch_id`
- `table_id`
- `session_number`
- `started_at`
- `duration_minutes`
- `warning_offsets_minutes`
- `expires_at`
- `closed_at`
- `status`
- `opened_by`
- `closed_by`
- `created_at`
- `updated_at`

สถานะ Session:
- `active`
- `expired`
- `payment_pending`
- `completed`
- `cancelled`

### 5.3 Timer Rules

ค่าเริ่มต้น:
- ระยะเวลารับประทาน: 90 นาที
- แจ้งเตือนก่อนหมดเวลา: 30, 10 และ 5 นาที
- เมื่อหมดเวลา: แจ้งเตือนลูกค้าและร้าน

ตัวอย่าง:
- เริ่ม 18:00
- เตือน 30 นาที: 19:00
- เตือน 10 นาที: 19:20
- เตือน 5 นาที: 19:25
- หมดเวลา: 19:30

ค่าทั้งหมดต้องปรับได้จาก System Settings หรือ Package Settings

**หลักการสำคัญ**
- PostgreSQL เป็น Source of Truth
- เก็บเวลาเป็น `TIMESTAMPTZ` และใช้ UTC ภายในระบบ
- แสดงเวลาเป็น `Asia/Bangkok` บน UI
- คำนวณ `remaining_seconds = expires_at - server_time`
- Browser แสดง Countdown จากเวลาสิ้นสุด ไม่ใช่เป็นผู้ตัดสินว่า Session หมดเวลา
- หาก Refresh หรือปิด Browser แล้วกลับมา ต้องได้เวลาคงเหลือที่ถูกต้องจาก API
- การต่อเวลาต้องบันทึกประวัติและคำนวณ `expires_at` ใหม่ตามกฎที่กำหนด
- เมื่อปิด Session ต้องยกเลิกงานแจ้งเตือนที่ยังค้าง

### 5.4 Timer Worker Design

ห้ามสร้าง Goroutine หรือ `time.Sleep(90 * time.Minute)` แยกต่อหนึ่งโต๊ะเป็นกลไกหลัก

แนวทาง:
1. เก็บ Session และเวลาที่ต้องแจ้งเตือนใน PostgreSQL
2. ใช้ Redis Sorted Set หรือ Job Queue เพื่อช่วยค้นหางานที่ถึงกำหนด
3. Timer Worker ดึงงานที่ถึงเวลา
4. ตรวจสอบสถานะ Session จาก PostgreSQL อีกครั้ง
5. สร้าง Notification Event ด้วย Unique Event Key
6. ส่งงานไป Notification Worker / WebSocket Hub
7. บันทึกผลการส่ง
8. เมื่อ Worker เริ่มทำงานใหม่ ให้ Reconcile Scheduled Jobs จาก PostgreSQL

ตัวอย่าง Event Key:
```text
{session_id}:warning_30
{session_id}:warning_10
{session_id}:warning_5
{session_id}:expired
```

ต้องมี Unique Constraint หรือกลไก Idempotency เพื่อไม่ให้ส่ง Event ซ้ำเมื่อ Worker Restart หรือมีหลาย Instance ทำงานพร้อมกัน

Redis เป็นเพียงตัวช่วย Scheduling ไม่ใช่ฐานข้อมูลหลัก หาก Redis สูญหายต้องสร้างงานกลับจาก PostgreSQL ได้

---

## 6. Notification Design

ระบบแจ้งเตือนแบ่งเป็น 3 กลุ่มหลัก

### 6.1 Customer Web Push

Technology:
- Next.js PWA
- Service Worker
- Web Push API
- VAPID
- Push Subscription Storage

Flow:
1. ลูกค้าเปิดหน้าเว็บและกดอนุญาต Notification
2. Browser สร้าง Push Subscription
3. Frontend ส่ง Subscription ไป Backend
4. Backend บันทึก Subscription โดยผูกกับ Dining Session / Customer Device ตามนโยบาย
5. เมื่อถึงเวลา Notification Worker ส่ง Web Push
6. Service Worker แสดง Notification

ข้อจำกัด:
- ลูกค้าต้องอนุญาต Notification
- ต้องใช้งานผ่าน HTTPS
- การรองรับและพฤติกรรมต่างกันตาม Browser / OS
- iOS/iPadOS ต้องเพิ่ม Web App ลง Home Screen และใช้เวอร์ชันที่รองรับ Web Push
- ลูกค้าปิด Notification หรือถอนสิทธิ์แล้วอาจไม่ได้รับแจ้งเตือน

ดังนั้น Customer Web App ต้องแสดงเวลาคงเหลือในหน้าเว็บเสมอ และต้องมีช่องทางแจ้งพนักงาน/จอมอนิเตอร์เป็น fallback

### 6.2 Restaurant Monitor and Speaker

- ใช้หน้า `/monitor` เปิดบน Mini PC หรือเครื่องคอมพิวเตอร์ของร้าน
- เชื่อมต่อ WebSocket กับ Backend
- แสดงสถานะโต๊ะและ Notification Events
- ใช้ Browser Audio เล่นไฟล์เสียงตามประเภท Event
- มีปุ่ม Enable Audio เพื่อให้ผู้ใช้อนุญาตการเล่นเสียงก่อนเริ่มทำงาน
- ตั้งค่าเครื่องไม่ให้ Sleep และตรวจสอบระดับเสียง
- หาก WebSocket หลุดต้อง Reconnect และโหลด Snapshot ใหม่
- ต้องไม่เล่นเสียงซ้ำจาก Event เดิม

ตัวอย่างเสียง:
- ออเดอร์ใหม่
- โต๊ะใกล้หมดเวลา
- โต๊ะหมดเวลา
- ลูกค้าขอเรียกพนักงาน
- แจ้งเตือนระบบ

### 6.3 Notification Matrix

| Event | Customer Push | Customer Web | POS | Monitor | Speaker |
|---|---:|---:|---:|---:|---:|
| Order Submitted | Optional | Yes | Yes | Yes | Optional |
| Timer 30 min | Optional | Yes | Optional | Yes | Optional |
| Timer 10 min | Yes | Yes | Yes | Yes | Yes |
| Timer 5 min | Yes | Yes | Yes | Yes | Yes |
| Timer Expired | Yes | Yes | Yes | Yes | Yes |
| Staff Call | No | Yes | Yes | Yes | Yes |
| Order Ready | Optional | Yes | Optional | Optional | Optional |

Notification ต้องเก็บ `event_type`, `recipient`, `channel`, `status`, `attempt_count`, `sent_at`, `error_message` และเวลาที่สร้าง

---

## 7. POS Requirements

### 7.1 Table Management
- แสดงโต๊ะทั้งหมดแบบ Grid / Floor Plan
- Filter ตามโซนและสถานะ
- เปิดโต๊ะ
- ย้ายโต๊ะ (ต้องกำหนดผลต่อ Session และ QR)
- รวมโต๊ะ (ถ้าร้านต้องการ)
- ปิดโต๊ะ
- ต่อเวลา
- ดูประวัติ Session

### 7.2 Order Management
- สร้างออเดอร์โดยพนักงาน
- ดูออเดอร์จาก QR
- เพิ่มรายการอาหาร
- ยกเลิกรายการตามสิทธิ์
- แก้ไขจำนวนตามเงื่อนไข
- บันทึกหมายเหตุ
- แสดงสถานะการเตรียมอาหาร
- แสดงยอดรวมตาม Session

### 7.3 Menu Management
- Category
- Menu Item
- รูปภาพ
- ราคา
- สถานะเปิด/ปิดขาย
- ตัวเลือกอาหาร / Add-ons
- หมายเหตุ
- ลำดับการแสดงผล
- ประเภทครัว / Station

### 7.4 Payment
MVP ควรรองรับ:
- เงินสด
- โอนเงิน / QR Payment แบบบันทึกผลโดยพนักงาน
- บัตรหรือช่องทางอื่นในอนาคต
- ชำระเต็มจำนวน
- แบ่งชำระ (ต้องยืนยันว่าอยู่ใน Scope)
- บันทึกเลขอ้างอิง
- ออกใบเสร็จอย่างง่าย
- Void / Refund ตามสิทธิ์และ Audit Log

ห้ามเก็บข้อมูลบัตรเครดิตที่เป็นข้อมูลอ่อนไหวในระบบเอง

### 7.5 Pricing Models

ต้องยืนยันรูปแบบธุรกิจก่อนออกแบบรายละเอียด Payment:
- Buffet per person
- A La Carte ตามรายการที่สั่ง
- Hybrid: Buffet + รายการพิเศษ / เครื่องดื่ม / Add-on

ระบบควรแยก `menu_price` ออกจาก `session_package_price` และเก็บ Snapshot ราคาใน Order Item เพื่อรักษาประวัติราคาเดิม

---

## 8. Kitchen Display System (KDS)

### 8.1 Features
- แสดงออเดอร์ใหม่แบบ Real-time
- แสดงเลขออเดอร์และโต๊ะ
- แสดงเวลาเปิดออเดอร์
- แสดงรายการและจำนวน
- แสดงหมายเหตุ
- รับออเดอร์
- เริ่มเตรียม
- ทำเสร็จ / พร้อมเสิร์ฟ
- ระบุผู้ดำเนินการและ Timestamp
- Filter ตาม Station
- แจ้งเตือนเมื่อมีออเดอร์ใหม่

### 8.2 Order Status

```text
pending -> accepted -> preparing -> ready -> served
```

สถานะเพิ่มเติม:
- `cancelled`
- `rejected` (หากร้านอนุญาตให้ครัวปฏิเสธ)

การเปลี่ยนสถานะต้องผ่าน Backend และตรวจสอบ Transition ที่อนุญาต

---

## 9. Database Design

ใช้ PostgreSQL และ UUID เป็น Primary Key โดยตารางธุรกิจหลักควรมี `restaurant_id` และ `branch_id` ตามความเหมาะสม เพื่อรองรับ Multi-branch ในอนาคต

### 9.1 Proposed Tables

| Table | Purpose |
|---|---|
| restaurants | ข้อมูลร้าน |
| branches | สาขา |
| users | ผู้ใช้งาน |
| roles | บทบาท |
| permissions | สิทธิ์ |
| user_roles | ความสัมพันธ์ผู้ใช้กับบทบาท |
| role_permissions | ความสัมพันธ์บทบาทกับสิทธิ์ |
| dining_tables | โต๊ะ |
| table_zones | โซนโต๊ะ |
| qr_tokens | QR Token ประจำโต๊ะ |
| dining_sessions | รอบการใช้บริการ |
| session_extensions | ประวัติการต่อเวลา |
| menu_categories | หมวดหมู่เมนู |
| menu_items | รายการอาหาร |
| menu_item_options | ตัวเลือก / Add-ons |
| menu_stations | สถานีครัว |
| orders | หัวออเดอร์ |
| order_items | รายการอาหารในออเดอร์ |
| order_status_histories | ประวัติสถานะออเดอร์ |
| payments | การชำระเงิน |
| payment_items | รายการจัดสรรยอดชำระ (กรณีแบ่งชำระ) |
| receipts | ใบเสร็จ |
| push_subscriptions | Browser Push Subscriptions |
| notification_events | เหตุการณ์แจ้งเตือน |
| notification_deliveries | ผลการส่งแต่ละช่องทาง |
| timer_jobs | งานแจ้งเตือนตามเวลา (ถ้าใช้ DB-backed scheduler) |
| restaurant_settings | การตั้งค่าร้าน |
| audit_logs | ประวัติการเปลี่ยนแปลงสำคัญ |

### 9.2 Example: dining_sessions

```sql
CREATE TABLE dining_sessions (
    id UUID PRIMARY KEY,
    restaurant_id UUID NOT NULL,
    branch_id UUID NOT NULL,
    table_id UUID NOT NULL,
    session_number VARCHAR(50) NOT NULL,
    started_at TIMESTAMPTZ NOT NULL,
    duration_minutes INTEGER NOT NULL DEFAULT 90,
    warning_offsets_minutes INTEGER[] NOT NULL DEFAULT ARRAY[30, 10, 5],
    expires_at TIMESTAMPTZ NOT NULL,
    closed_at TIMESTAMPTZ,
    status VARCHAR(30) NOT NULL DEFAULT 'active',
    opened_by UUID,
    closed_by UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_dining_sessions_branch_status
    ON dining_sessions (branch_id, status);

CREATE INDEX idx_dining_sessions_expires_at
    ON dining_sessions (expires_at)
    WHERE status = 'active';
```

เพิ่ม Foreign Keys, Check Constraints และ Unique Constraints ตาม Schema จริง เช่น ป้องกันโต๊ะเดียวกันมี Active Session ซ้อนกัน โดยใช้ Partial Unique Index เมื่อเหมาะสม

### 9.3 Example: orders and order_items

```sql
CREATE TABLE orders (
    id UUID PRIMARY KEY,
    restaurant_id UUID NOT NULL,
    branch_id UUID NOT NULL,
    dining_session_id UUID NOT NULL,
    order_number VARCHAR(50) NOT NULL,
    source VARCHAR(20) NOT NULL, -- qr, pos
    status VARCHAR(30) NOT NULL DEFAULT 'pending',
    subtotal NUMERIC(12,2) NOT NULL DEFAULT 0,
    discount_total NUMERIC(12,2) NOT NULL DEFAULT 0,
    total NUMERIC(12,2) NOT NULL DEFAULT 0,
    note TEXT,
    created_by UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE order_items (
    id UUID PRIMARY KEY,
    order_id UUID NOT NULL REFERENCES orders(id),
    menu_item_id UUID NOT NULL,
    item_name_snapshot VARCHAR(255) NOT NULL,
    unit_price_snapshot NUMERIC(12,2) NOT NULL,
    quantity NUMERIC(12,2) NOT NULL,
    line_total NUMERIC(12,2) NOT NULL,
    note TEXT,
    status VARCHAR(30) NOT NULL DEFAULT 'pending',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
```

### 9.4 Example: notification_events

```sql
CREATE TABLE notification_events (
    id UUID PRIMARY KEY,
    restaurant_id UUID NOT NULL,
    branch_id UUID NOT NULL,
    dining_session_id UUID,
    event_key VARCHAR(255) NOT NULL UNIQUE,
    event_type VARCHAR(50) NOT NULL,
    payload JSONB NOT NULL,
    occurred_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
```

### 9.5 Database Rules
- ใช้ `NUMERIC(12,2)` สำหรับจำนวนเงิน ห้ามใช้ Float
- ใช้ Timestamp แบบมี Time Zone
- ใช้ Snapshot ของชื่อและราคาสินค้าใน Order Item
- เพิ่ม Index ให้ Foreign Keys และ Query ที่ใช้บ่อย
- ใช้ Transaction กับการสร้าง Order, Payment และการปิด Session
- กำหนด Unique Constraint ให้เลขออเดอร์ภายในสาขา
- ใช้ Soft Delete เฉพาะข้อมูลที่ต้องเก็บประวัติ
- ไม่ลบ Order หรือ Payment ที่มีผลต่อบัญชี/การตรวจสอบ
- สร้าง Migration ทุกครั้งที่เปลี่ยน Schema

---

## 10. Backend Architecture (Go Fiber)

### 10.1 Architecture Style

ใช้ **Modular Monolith** ในช่วง MVP ไม่ต้องเริ่มจาก Microservices

แยก API Server และ Worker เป็น Process แยกกัน แต่ใช้ Codebase และ Domain Modules ร่วมกัน

### 10.2 Suggested Structure

```text
apps/api/
├── cmd/
│   ├── api/
│   │   └── main.go
│   ├── timer-worker/
│   │   └── main.go
│   └── notification-worker/
│       └── main.go
├── internal/
│   ├── config/
│   ├── database/
│   ├── cache/
│   ├── middleware/
│   ├── auth/
│   ├── users/
│   ├── restaurants/
│   ├── branches/
│   ├── tables/
│   ├── qr/
│   ├── sessions/
│   ├── menus/
│   ├── orders/
│   ├── kitchen/
│   ├── payments/
│   ├── receipts/
│   ├── timer/
│   ├── notifications/
│   ├── websocket/
│   ├── reports/
│   ├── settings/
│   └── audit/
├── migrations/
├── pkg/
├── tests/
├── go.mod
└── Dockerfile
```

แต่ละ Module ควรแยก Handler, Service, Repository, DTO และ Domain Rules ตามความซับซ้อน

### 10.3 Backend Responsibilities
- Authentication / Authorization
- Validation
- Business Rules
- Database Transactions
- Price Calculation
- QR / Session Validation
- Timer Scheduling
- Notification Dispatch
- WebSocket Authentication and Authorization
- Audit Logging
- API Error Handling

### 10.4 API Response Convention

ตัวอย่าง Success:
```json
{
  "success": true,
  "data": {},
  "meta": {}
}
```

ตัวอย่าง Error:
```json
{
  "success": false,
  "error": {
    "code": "SESSION_EXPIRED",
    "message": "Dining session has expired"
  }
}
```

ใช้ HTTP Status Code ให้เหมาะสม และอย่าส่ง Stack Trace หรือข้อมูลภายในระบบกลับไปยัง Client

---

## 11. API Specification (Initial)

Base URL:
```text
/api/v1
```

### 11.1 Authentication

| Method | Endpoint | Purpose |
|---|---|---|
| POST | `/auth/login` | Login |
| POST | `/auth/refresh` | Refresh token |
| POST | `/auth/logout` | Logout |
| GET | `/auth/me` | Current user |

### 11.2 Tables and Sessions

| Method | Endpoint | Purpose |
|---|---|---|
| GET | `/tables` | List tables |
| POST | `/tables` | Create table |
| PATCH | `/tables/:id` | Update table |
| POST | `/tables/:id/open` | Open table |
| POST | `/tables/:id/close` | Close table |
| GET | `/tables/:id/session` | Get active session |
| GET | `/sessions/:id` | Session detail |
| GET | `/sessions/:id/timer` | Timer state |
| POST | `/sessions/:id/extend` | Extend session |
| GET | `/sessions/:id/orders` | Session orders |

### 11.3 QR and Customer

| Method | Endpoint | Purpose |
|---|---|---|
| POST | `/qr/resolve` | Resolve QR token |
| GET | `/customer/menu` | Get available menu |
| POST | `/customer/orders` | Submit order |
| GET | `/customer/orders` | Get session orders |
| GET | `/customer/session` | Get current session |
| POST | `/customer/push/subscribe` | Register push subscription |
| DELETE | `/customer/push/subscribe` | Remove push subscription |
| POST | `/customer/call-staff` | Request staff assistance |

### 11.4 Orders and Kitchen

| Method | Endpoint | Purpose |
|---|---|---|
| GET | `/orders` | List orders |
| GET | `/orders/:id` | Order detail |
| POST | `/orders` | Create POS order |
| PATCH | `/orders/:id/status` | Update order status |
| POST | `/orders/:id/cancel` | Cancel order |
| GET | `/kitchen/orders` | Kitchen queue |
| PATCH | `/kitchen/orders/:id/status` | Update kitchen status |

### 11.5 Payments

| Method | Endpoint | Purpose |
|---|---|---|
| POST | `/sessions/:id/payments` | Create payment |
| GET | `/sessions/:id/payments` | Payment history |
| GET | `/payments/:id` | Payment detail |
| POST | `/payments/:id/void` | Void payment |
| GET | `/sessions/:id/receipt` | Receipt data |

### 11.6 Admin and Reports

| Method | Endpoint | Purpose |
|---|---|---|
| CRUD | `/admin/menu-categories` | Manage categories |
| CRUD | `/admin/menu-items` | Manage menu |
| CRUD | `/admin/users` | Manage users |
| CRUD | `/admin/roles` | Manage roles |
| GET | `/admin/settings` | Get settings |
| PATCH | `/admin/settings` | Update settings |
| GET | `/reports/sales` | Sales report |
| GET | `/reports/menu-performance` | Menu performance |
| GET | `/reports/table-usage` | Table utilization |

ทุก Endpoint ต้องกำหนด Authentication, Permission, Validation, Error Code และ Test Cases ก่อนนำขึ้น Production

---

## 12. Realtime Architecture

ใช้ WebSocket สำหรับข้อมูลที่ต้องอัปเดตทันที

### 12.1 Suggested Channels

```text
/ws/pos
/ws/kitchen
/ws/monitor
/ws/customer
```

การ Subscribe ต้องผูกกับ User Role, Branch และ Dining Session ตามสิทธิ์ ห้ามให้ Client เลือก Channel ของโต๊ะอื่นได้โดยไม่มีการตรวจสอบ

### 12.2 Event Envelope

```json
{
  "event_id": "uuid",
  "event": "TIMER_WARNING",
  "version": 1,
  "occurred_at": "2026-11-24T12:20:00Z",
  "branch_id": "uuid",
  "data": {
    "table_code": "T01",
    "session_id": "uuid",
    "remaining_seconds": 600,
    "message": "เหลือเวลารับประทานอาหารอีก 10 นาที"
  }
}
```

### 12.3 Event Types

```text
TABLE_OPENED
TABLE_CLOSED
SESSION_EXTENDED
TIMER_WARNING
TIMER_EXPIRED
ORDER_CREATED
ORDER_ACCEPTED
ORDER_PREPARING
ORDER_READY
ORDER_SERVED
PAYMENT_COMPLETED
STAFF_CALL_REQUESTED
```

WebSocket ต้องมี:
- Authentication
- Authorization
- Heartbeat / Ping-Pong
- Reconnect
- Event ID
- Duplicate handling
- Snapshot API หลัง Reconnect
- จำกัดจำนวน Connection
- Logging และ Monitoring

หาก Client หลุดการเชื่อมต่อ ต้องเรียก REST API เพื่อโหลดสถานะล่าสุด ไม่ควรถือว่า WebSocket ส่ง Event ครบทุกครั้ง

---

## 13. Frontend Architecture (Next.js)

### 13.1 Suggested Structure

```text
apps/web/
├── app/
│   ├── (auth)/
│   ├── (admin)/
│   ├── (pos)/
│   ├── (customer)/
│   ├── (kitchen)/
│   └── (monitor)/
├── components/
│   ├── ui/
│   ├── tables/
│   ├── orders/
│   ├── menu/
│   ├── timer/
│   └── notifications/
├── features/
│   ├── auth/
│   ├── table-management/
│   ├── qr-ordering/
│   ├── pos/
│   ├── kitchen/
│   ├── monitor/
│   └── reports/
├── lib/
│   ├── api-client.ts
│   ├── websocket.ts
│   ├── auth.ts
│   └── utils.ts
├── public/
│   ├── icons/
│   ├── sounds/
│   └── manifest.json
└── ...
```

### 13.2 UI Requirements

**POS**
- ใช้งานง่ายบน Desktop และ Tablet
- ปุ่มใหญ่และเข้าถึงเมนูหลักได้เร็ว
- สีสถานะโต๊ะชัดเจน
- รองรับการค้นหาโต๊ะและเมนู

**Customer**
- Mobile-first
- เมนูรูปภาพโหลดเร็ว
- Cart ใช้งานง่าย
- แสดงเวลาคงเหลือ
- แสดง Order Status
- แสดงสถานะการเชื่อมต่อ
- ขออนุญาต Push อย่างมีคำอธิบาย

**KDS**
- ตัวอักษรอ่านง่ายจากระยะไกล
- เรียงตามเวลาออเดอร์
- มีเสียงแจ้งออเดอร์ใหม่
- ปุ่มเปลี่ยนสถานะขนาดใหญ่

**Monitor**
- Full-screen layout
- แสดงโต๊ะทั้งหมด
- Countdown และสถานะ Warning / Expired
- Notification History
- Enable Audio control
- Reconnect status

---

## 14. Security Requirements

1. ใช้ HTTPS ทุก Environment ที่เข้าถึงผ่านเครือข่าย
2. Password ต้อง Hash ด้วย Argon2id หรือ bcrypt ที่ตั้งค่าปลอดภัย
3. ใช้ Secure, HttpOnly, SameSite Cookie หากใช้ Cookie-based Session
4. ป้องกัน CSRF ตามรูปแบบ Authentication
5. ใช้ RBAC ตรวจสอบสิทธิ์ฝั่ง Backend
6. QR Token ต้องสุ่มด้วย Cryptographically Secure Random
7. เก็บ Token ในรูปแบบ Hash หากไม่จำเป็นต้องอ่านค่าเดิม
8. QR Token ต้องเพิกถอนได้และผูกกับโต๊ะ/สาขา
9. Session Token ของลูกค้าต้องมี Scope จำกัด
10. Rate Limit Login, QR Resolve, Order Submission และ Push Subscription
11. ตรวจสอบราคาและยอดรวมที่ Backend เท่านั้น
12. ใช้ Idempotency Key สำหรับการสร้าง Order และ Payment
13. ใช้ Database Transaction ในธุรกรรมสำคัญ
14. ป้องกัน SQL Injection ด้วย Parameterized Query / ORM ที่ใช้อย่างถูกต้อง
15. Validate และจำกัดขนาดไฟล์ Upload
16. Audit Log การ Void, Refund, Discount, Extend Time และการแก้ไขข้อมูลสำคัญ
17. ไม่บันทึก Password, Access Token หรือ Push Private Key ลง Log
18. แยก Secret ตาม Environment
19. จำกัด CORS ให้เฉพาะ Origin ที่กำหนด
20. สำรองข้อมูลและทดสอบ Restore เป็นระยะ

---

## 15. Deployment and Infrastructure

### 15.1 Docker Compose Services

```text
docker-compose.yml
├── web              # Next.js
├── api              # Go Fiber API
├── timer-worker     # Timer scheduler worker
├── notification     # Notification worker
├── postgres         # PostgreSQL
├── redis            # Redis
└── nginx            # Reverse proxy (optional)
```

### 15.2 Environment Variables (Example Names)

```env
APP_ENV=
APP_URL=
API_PORT=
WEB_PORT=

DATABASE_URL=
REDIS_URL=

JWT_SECRET=
COOKIE_SECRET=

VAPID_PUBLIC_KEY=
VAPID_PRIVATE_KEY=
VAPID_SUBJECT=

TIMEZONE=Asia/Bangkok
```

ห้าม Commit ค่า Secret จริงลง Git Repository ให้ใช้ `.env.example` สำหรับตัวอย่างและ Secret Manager / Environment Variables ใน Production

### 15.3 Deployment Considerations

- ใช้ Docker Compose สำหรับเริ่มต้นและติดตั้งในร้าน
- เปิด HTTPS ผ่าน Reverse Proxy
- PostgreSQL ต้องมี Persistent Volume
- Redis ควรมี Persistence ตามความจำเป็น แต่ต้องสร้าง Timer Jobs กลับจาก PostgreSQL ได้
- ตั้งค่า Database Backup อัตโนมัติ
- แยก Development, Staging และ Production
- ตั้ง Health Check ให้ทุก Service
- ตั้ง Restart Policy
- เก็บ Application Logs
- Monitor CPU, Memory, Disk และ Database Connections
- ทดสอบกรณี Internet หลุดและ Server Restart

### 15.4 Network Failure Strategy

สำหรับร้านที่ Internet ไม่เสถียร ควรพิจารณาติดตั้งระบบภายในร้าน (On-premise) และให้ POS, KDS, Monitor เชื่อมต่อผ่าน LAN เดียวกัน

อย่างไรก็ตาม Customer Push Notification ผ่าน Internet อาจไม่ทำงานเมื่อเครือข่ายภายนอกขัดข้อง แต่ Customer Web App ที่อยู่ในเครือข่ายร้านอาจยังใช้งานได้ หากออกแบบระบบและ DNS/HTTPS ให้เหมาะสม

MVP ควรระบุชัดเจนว่า Internet outage แล้วระบบส่วนใดทำงานต่อได้บ้าง และไม่ควรโฆษณาว่า Offline-first จนกว่าจะมีการออกแบบและทดสอบจริง

---

## 16. Non-Functional Requirements

| Category | Initial Target |
|---|---|
| Availability | เหมาะกับการใช้งานร้านเดียว โดยมีแผนกู้คืนเมื่อ Service ล่ม |
| API Response | API ทั่วไปควรตอบสนองภายใน 500 ms ในสภาพแวดล้อมปกติ |
| Realtime | Event ภายใน LAN ควรแสดงภายใน 1-2 วินาทีในสภาพแวดล้อมปกติ |
| Timer Accuracy | อ้างอิง Server Timestamp และตรวจสอบความคลาดเคลื่อน |
| Data Integrity | Order / Payment ต้องไม่สูญหายหรือบันทึกซ้ำ |
| Security | RBAC, HTTPS, Audit Log, Rate Limit |
| Scalability | รองรับการเพิ่มโต๊ะและสาขาโดยไม่ต้องเปลี่ยน Domain Model หลัก |
| Maintainability | Modular Monolith, Migration, Automated Tests |
| Recovery | Backup และทดสอบ Restore ได้ |

ตัวเลขเป็นเป้าหมายเริ่มต้น ต้องวัดด้วย Load Test และปรับตาม Hardware / Network จริงของร้าน

---

## 17. Testing Strategy

### 17.1 Unit Tests
- Price Calculation
- Session Expiration Calculation
- Timer Warning Calculation
- Permission Rules
- Order Status Transition
- Payment Validation
- QR Token Validation

### 17.2 Integration Tests
- Open Table + Create Session
- QR Resolve
- Submit Order
- Multiple Customers Ordering Same Session
- Payment + Close Session
- Extend Session + Reschedule Timer
- Timer Worker + Notification Event
- Redis Restart + Job Reconciliation

### 17.3 End-to-End Tests
- พนักงาน Login
- เปิดโต๊ะ
- ลูกค้าสแกน QR
- ลูกค้าสั่งอาหาร
- KDS รับออเดอร์
- ครัวทำอาหารเสร็จ
- พนักงานรับชำระเงิน
- ปิดโต๊ะ
- ตรวจสอบว่า QR Session เดิมใช้สั่งอาหารไม่ได้

### 17.4 Failure Scenarios
- ลูกค้า Refresh หน้าเว็บ
- ลูกค้าปิด Browser
- Push Permission ถูกปฏิเสธ
- WebSocket หลุด
- Redis Restart
- API Restart
- Timer Worker ทำงานซ้ำ
- ลูกค้ากดสั่งซ้ำ
- พนักงานสองคนเปิดโต๊ะเดียวกันพร้อมกัน
- Payment Request ซ้ำ
- Session ถูกปิดขณะมี Order Request
- Internet หลุด
- เครื่อง Monitor Sleep หรือ Audio ถูกปิด

---

## 18. Implementation Roadmap

พัฒนาเป็นลำดับ โดยแต่ละ Phase ต้องมี Acceptance Criteria และ Test ก่อนเริ่ม Phase ถัดไป

### Phase 0: Foundation
- [ ] สร้าง Monorepo
- [ ] ตั้งค่า Next.js + TypeScript
- [ ] ตั้งค่า Go Fiber
- [ ] ตั้งค่า PostgreSQL
- [ ] ตั้งค่า Redis
- [ ] ตั้งค่า Docker Compose
- [ ] ตั้งค่า Lint / Format
- [ ] ตั้งค่า Migration
- [ ] สร้าง Health Check
- [ ] สร้าง API Response Convention
- [ ] จัดทำ `.env.example`

**Deliverable:** Development Environment พร้อมใช้งาน

### Phase 1: Authentication and Master Data
- [ ] Login / Logout
- [ ] User Management
- [ ] RBAC
- [ ] Restaurant / Branch
- [ ] Table / Zone Management
- [ ] Menu Category
- [ ] Menu Item
- [ ] Restaurant Settings

**Deliverable:** Admin สามารถจัดการข้อมูลพื้นฐานได้

### Phase 2: POS and Dining Session
- [ ] Table Dashboard
- [ ] Open Table
- [ ] Dining Session
- [ ] Timer State API
- [ ] Extend Session
- [ ] POS Order Creation
- [ ] Order Summary
- [ ] Payment
- [ ] Receipt
- [ ] Close Table
- [ ] Audit Log

**Deliverable:** ร้านสามารถเปิดโต๊ะ รับออเดอร์ และชำระเงินผ่าน POS ได้

### Phase 3: QR Customer Ordering
- [ ] QR Token Generation
- [ ] QR Resolve API
- [ ] Customer Mobile UI
- [ ] Menu Catalog
- [ ] Cart
- [ ] Submit Order
- [ ] Idempotency
- [ ] Customer Order History
- [ ] Customer Timer Display
- [ ] Multi-device Ordering

**Deliverable:** ลูกค้าสแกน QR และสั่งอาหารได้

### Phase 4: Realtime and Timer
- [ ] WebSocket Hub
- [ ] Authentication / Authorization for WebSocket
- [ ] Timer Worker
- [ ] Redis Scheduling
- [ ] Job Reconciliation
- [ ] Notification Event
- [ ] Duplicate Event Protection
- [ ] POS Realtime Updates
- [ ] Customer Realtime Updates
- [ ] Monitor Realtime Updates

**Deliverable:** ทุกหน้าจอเห็นสถานะโต๊ะและออเดอร์แบบ Real-time

### Phase 5: Notification and Monitor
- [ ] PWA Manifest
- [ ] Service Worker
- [ ] Web Push Subscription
- [ ] Web Push Delivery
- [ ] Monitor Dashboard
- [ ] Browser Audio
- [ ] Audio Enable Workflow
- [ ] Notification History
- [ ] Reconnect and Snapshot
- [ ] Notification Delivery Logs

**Deliverable:** แจ้งเตือนลูกค้าและร้านผ่านช่องทางที่รองรับ

### Phase 6: Kitchen Display
- [ ] KDS Dashboard
- [ ] New Order Alert
- [ ] Order Acceptance
- [ ] Preparing / Ready / Served
- [ ] Station Filter
- [ ] Order Status History

**Deliverable:** ครัวรับและจัดการออเดอร์ได้

### Phase 7: Reports and Production Readiness
- [ ] Daily Sales Report
- [ ] Payment Summary
- [ ] Menu Performance
- [ ] Table Utilization
- [ ] Session Duration Report
- [ ] Audit Review
- [ ] Security Testing
- [ ] Load Testing
- [ ] Backup / Restore Test
- [ ] Production Deployment Guide
- [ ] User Manual

**Deliverable:** ระบบพร้อมทดลองใช้จริงในร้าน

---

## 19. MVP Acceptance Criteria

MVP ถือว่าผ่านเมื่อสามารถทำ Workflow ต่อไปนี้ได้ครบ:

1. Admin สร้างโต๊ะและเมนูได้
2. พนักงาน Login และเปิดโต๊ะได้
3. ระบบสร้าง Dining Session พร้อมเวลาเริ่มและเวลาสิ้นสุด
4. ลูกค้าสแกน QR และเข้าสู่ Session ที่ถูกต้องได้
5. ลูกค้าหลายคนในโต๊ะเดียวกันสั่งอาหารได้
6. Backend ตรวจสอบราคาและ Session ก่อนสร้าง Order
7. POS และ KDS ได้รับออเดอร์แบบ Real-time
8. ระบบจับเวลาได้แม้ลูกค้าปิด Browser
9. ระบบแจ้งเตือนตามเวลาที่กำหนดโดยไม่ส่งซ้ำ
10. Monitor แสดงเวลาคงเหลือและสถานะโต๊ะ
11. Speaker เล่นเสียงได้หลังเปิดใช้งาน Audio
12. Web Push ทำงานเมื่ออุปกรณ์และ Browser รองรับและได้รับอนุญาต
13. พนักงานบันทึกการชำระเงินและปิดโต๊ะได้
14. QR Token / Session เดิมไม่สามารถสร้างออเดอร์หลังปิดโต๊ะได้
15. ระบบกู้ Scheduled Jobs กลับได้หลัง Redis หรือ Worker Restart

---

## 20. Decisions Required Before Development

ประเด็นต่อไปนี้เป็น Business Decisions ที่ต้องให้เจ้าของร้านยืนยันก่อนล็อก Database และ Workflow

| No. | Decision | Recommended Default |
|---|---|---|
| 1 | รูปแบบราคา | รองรับ Buffet และ A La Carte แบบ Hybrid หากร้านใช้จริง |
| 2 | เวลารับประทาน | 90 นาทีต่อ Dining Session |
| 3 | จุดเริ่มจับเวลา | เริ่มเมื่อพนักงานกดเปิดโต๊ะ |
| 4 | เวลาเตือน | 30, 10, 5 นาที และหมดเวลา |
| 5 | การต่อเวลา | Manager / Staff ที่ได้รับสิทธิ์ ต่อได้ครั้งละ 30 นาที |
| 6 | ลูกค้าหลายคน | ใช้ Session เดียวกันต่อโต๊ะ |
| 7 | การสั่งหลังหมดเวลา | ปฏิเสธออเดอร์ใหม่จนกว่าพนักงานอนุมัติ |
| 8 | การปิดโต๊ะ | ปิดหลังชำระเงินครบและพนักงานยืนยัน |
| 9 | การแบ่งชำระ | ยังไม่รวมใน MVP เว้นแต่ร้านต้องการ |
| 10 | ช่องทางชำระเงิน | เงินสดและบันทึกการโอนเงินใน MVP |
| 11 | QR Code | QR ประจำโต๊ะ + Session Token ที่เพิกถอนได้ |
| 12 | การแจ้งเตือนลูกค้า | Web Push พร้อม Countdown บนหน้าเว็บ |
| 13 | Speaker | Browser Audio จาก Monitor Device |
| 14 | จำนวนสาขา | ออกแบบ Schema รองรับหลายสาขา แต่เริ่มใช้งานสาขาเดียว |
| 15 | เครื่องพิมพ์ | ยืนยันรุ่นและวิธีเชื่อมต่อก่อนพัฒนา |

หากเจ้าของร้านต้องการกฎต่างจากค่าแนะนำ ให้บันทึกเป็น Business Rule และปรับ Schema / API / Test ก่อนเริ่มพัฒนา Module ที่เกี่ยวข้อง

---

## 21. Recommended Development Rules for AI Coding Agents

ใช้เอกสารนี้เป็น Specification หลักสำหรับการพัฒนาด้วย Claude Code หรือ AI Coding Agent

1. อ่าน `PLAN.md` ก่อนเริ่มงานทุกครั้ง
2. ห้ามสร้าง Business Rule ใหม่เอง หากไม่มีในเอกสาร ให้ระบุเป็น Open Question
3. พัฒนาเป็น Phase และ Module ไม่สร้างระบบทั้งหมดในครั้งเดียว
4. ก่อนเขียน Code ให้สรุปไฟล์ที่จะสร้าง/แก้ไขและ Acceptance Criteria
5. Backend เป็น Source of Truth สำหรับราคา สิทธิ์ Session และ Timer
6. ทุก Database Change ต้องมี Migration
7. ทุก Business Logic สำคัญต้องมี Unit Test
8. ทุก API ต้องมี Validation และ Error Handling
9. ทุก Endpoint ต้องตรวจสอบ Authentication / Authorization ตามความเหมาะสม
10. ห้ามใช้ Mock Data เป็นข้อมูลจริงใน Production
11. ห้าม Hardcode Secret
12. ห้ามใช้ Browser Timer เป็นแหล่งข้อมูลหลัก
13. Timer / Notification ต้องรองรับ Idempotency และ Recovery
14. ห้ามถือว่า WebSocket ส่งข้อมูลสำเร็จเสมอ ต้องมี Reconnect และ Snapshot API
15. ต้องอัปเดตเอกสาร API, Database และ README เมื่อมีการเปลี่ยนแปลง
16. ห้ามทำ Refactor ขนาดใหญ่โดยไม่จำเป็นต่อ Task ปัจจุบัน
17. หลังจบแต่ละ Task ให้รัน Format, Lint, Unit Tests และ Integration Tests ที่เกี่ยวข้อง
18. รายงานสิ่งที่ทำ ไฟล์ที่เปลี่ยน ผลทดสอบ และ Known Issues

### Suggested Task Format

```text
Task:
Implement [module / feature]

Context:
Follow PLAN.md and the existing project architecture.

Requirements:
- [Requirement 1]
- [Requirement 2]

Business Rules:
- [Rule 1]
- [Rule 2]

Acceptance Criteria:
- [Criterion 1]
- [Criterion 2]

Tests:
- Unit tests
- Integration tests where applicable

Constraints:
- Do not change unrelated modules.
- Do not invent unspecified business rules.
- Update documentation when contracts or schema change.

Output:
- Summary
- Files changed
- Tests executed and results
- Known issues
- Recommended next task
```

---

## 22. Final Technical Recommendations

1. เริ่มจาก Modular Monolith ด้วย Go Fiber ไม่ต้องแยก Microservices ใน MVP
2. ใช้ PostgreSQL เป็นแหล่งข้อมูลหลักของ Order, Payment, Session และ Timer
3. ใช้ Redis เพื่อ Scheduling / Cache / Coordination เท่านั้น
4. ใช้ WebSocket สำหรับ POS, KDS, Monitor และ Customer UI
5. ใช้ Web Push เป็นช่องทางเสริม ไม่รับประกันว่าลูกค้าทุกคนจะได้รับ
6. ใช้ Browser Audio บน Monitor โดยต้อง Enable Audio ก่อน
7. ใช้ QR Token ที่สุ่ม ปลอดภัย และเพิกถอนได้
8. รองรับหลายอุปกรณ์ต่อ Dining Session เดียว
9. ใช้ Transaction และ Idempotency กับ Order / Payment / Session
10. ทดสอบ Worker Restart, Redis Failure, Browser Disconnect และ Network Failure ก่อนใช้งานจริง

**Recommended MVP Order:** Foundation → Master Data / RBAC → POS / Dining Session → QR Ordering → Realtime / Timer → Monitor / Push / Speaker → KDS → Reports.

เอกสารนี้เป็น Initial System Specification ควรยืนยัน Business Decisions ในหัวข้อ 20 กับเจ้าของร้านก่อนเริ่ม Database Migration และ Implementation จริง
