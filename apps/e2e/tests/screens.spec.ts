import { randomUUID } from "node:crypto";

import { expect, test } from "@playwright/test";

import { OwnerApi, OWNER_USER, ownerPassword, RUN } from "./helpers";

// The restaurant's monitor and the guest's phone notifications.
test.describe.configure({ mode: "serial" });

const TABLE = `M1-${RUN}`;
let api: OwnerApi;
let qrToken: string;
let itemId: string;

test.beforeAll(async () => {
  api = await OwnerApi.login();
  const table = await api.post("/admin/tables", { code: TABLE, seats: 4 });
  const cat = await api.post("/admin/menu-categories", {
    name: `หมวดจอ ${RUN}`,
  });
  const item = await api.post("/admin/menu-items", {
    category_id: cat.id,
    name: `เห็ด ${RUN}`,
  });
  itemId = String(item.id);
  // No warnings: a subscribed browser must never be due one here (see run.sh).
  const pkg = await api.post("/admin/packages", {
    name: `แพ็กจอ ${RUN}`,
    price: 259,
    duration_minutes: 90,
    warning_offsets_minutes: [],
  });
  await api.put(`/admin/packages/${pkg.id}/items`, { item_ids: [item.id] });
  const guestType = await api.post("/admin/guest-types", {
    name: `ลูกค้าจอ ${RUN}`,
    price_percent: 100,
  });
  await api.post(`/pos/tables/${String(table.id)}/open`, {
    package_id: pkg.id,
    guests: [{ guest_type_id: guestType.id, count: 2 }],
  });
  qrToken = String(
    (await api.get(`/admin/tables/${String(table.id)}/qr`)).token,
  );
});
test.afterAll(async () => {
  await api.dispose();
});

test("the monitor lists a guest's QR order and beeps, without showing money", async ({
  page,
  request,
}) => {
  await page.addInitScript(() => {
    const w = window as unknown as { beeps: number };
    w.beeps = 0;
    const start = OscillatorNode.prototype.start;
    OscillatorNode.prototype.start = function (when?: number) {
      w.beeps++;
      start.call(this, when);
    };
  });
  const beeps = () =>
    page.evaluate(() => (window as unknown as { beeps: number }).beeps);

  // sign-in brings you back to the monitor
  await page.goto("/monitor");
  await page.getByLabel("ชื่อผู้ใช้").fill(OWNER_USER);
  await page.getByLabel("รหัสผ่าน").fill(ownerPassword());
  await page.getByRole("button", { name: "เข้าสู่ระบบ" }).click();
  await expect(page.getByRole("heading", { name: "จอมอนิเตอร์" })).toBeVisible();

  const tables = page.getByRole("list", { name: "โต๊ะทั้งหมด" });
  await expect(
    tables.getByRole("listitem").filter({ hasText: TABLE }),
  ).toContainText(/1:(29|30):\d{2}/);
  await expect(page.getByText("เชื่อมต่อสด")).toBeVisible();
  await page.getByRole("button", { name: "เปิดเสียง" }).click();
  await expect.poll(beeps).toBe(1);

  const resolved = await request.post("/api/v1/customer/resolve", {
    data: { token: qrToken },
  });
  const { data } = (await resolved.json()) as { data: { token: string } };
  const order = await request.post("/api/v1/customer/orders", {
    headers: {
      Authorization: `Bearer ${data.token}`,
      "Idempotency-Key": randomUUID(),
    },
    data: { items: [{ menu_item_id: itemId, quantity: 1 }] },
  });
  expect(order.status()).toBe(201);

  await expect(page.getByText(`โต๊ะ ${TABLE} สั่งอาหารผ่าน QR`)).toBeVisible({
    timeout: 3000,
  });
  await expect.poll(beeps).toBe(2);
  await expect(page.getByText("บาท")).toHaveCount(0);
});

test("a guest turns on notifications and the service worker shows a push", async ({
  browser,
  baseURL,
}) => {
  const context = await browser.newContext({
    permissions: ["notifications"],
  });
  const page = await context.newPage();
  // Automated Chrome has no push service to subscribe with; everything after that call is real.
  await page.addInitScript((endpoint) => {
    const bytes = (n: number, first: number) => {
      const b = new Uint8Array(n).fill(7);
      b[0] = first;
      return btoa(String.fromCharCode(...b)).replace(/=+$/, "");
    };
    Notification.requestPermission = () => Promise.resolve("granted");
    PushManager.prototype.subscribe = () =>
      Promise.resolve({
        toJSON: () => ({
          endpoint,
          keys: { p256dh: bytes(65, 4), auth: bytes(16, 7) },
        }),
      } as PushSubscription);
  }, `https://fcm.googleapis.com/fcm/send/e2e-${RUN}`);

  const cdp = await context.newCDPSession(page);
  let registrationId = "";
  cdp.on("ServiceWorker.workerRegistrationUpdated", (e) => {
    registrationId = e.registrations[0]?.registrationId ?? registrationId;
  });
  await cdp.send("ServiceWorker.enable");

  await page.goto(`/t/${qrToken}`);
  await page.getByRole("button", { name: "รับการแจ้งเตือนเวลา" }).click();
  await expect(page.getByText("เปิดการแจ้งเตือนเวลาแล้ว")).toBeVisible();

  await expect.poll(() => registrationId).not.toBe("");
  const push = {
    origin: new URL(baseURL!).origin,
    registrationId,
    data: JSON.stringify({
      id: 1,
      title: `โต๊ะ ${TABLE}`,
      body: "เหลือเวลาอีก 10 นาที",
    }),
  };
  // A message sent while the worker is still starting is dropped, so send until it shows. The tag keeps it one.
  await expect
    .poll(async () => {
      await cdp.send("ServiceWorker.deliverPushMessage", push);
      return page.evaluate(async () => {
        const reg = await navigator.serviceWorker.ready;
        return (await reg.getNotifications()).map(
          (n) => `${n.title}|${n.body}`,
        );
      });
    })
    .toEqual([`โต๊ะ ${TABLE}|เหลือเวลาอีก 10 นาที`]);
  await context.close();
});
