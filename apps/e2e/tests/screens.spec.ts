import { randomBytes, randomUUID } from "node:crypto";

import { expect, type Page, test } from "@playwright/test";

import { OwnerApi, OWNER_USER, ownerPassword, RUN } from "./helpers";

// The restaurant's monitor, the guest's phone notifications and the kitchen display.
test.describe.configure({ mode: "serial" });

const TABLE = `M1-${RUN}`;
let api: OwnerApi;
let qrToken: string;
let itemId: string;
let sessionId: string;

/** Counts the beeps a page plays; call before it loads. */
async function countBeeps(page: Page) {
  await page.addInitScript(() => {
    const w = window as unknown as { beeps: number };
    w.beeps = 0;
    const start = OscillatorNode.prototype.start;
    OscillatorNode.prototype.start = function (when?: number) {
      w.beeps++;
      start.call(this, when);
    };
  });
  return () =>
    page.evaluate(() => (window as unknown as { beeps: number }).beeps);
}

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
  const session = await api.post(`/pos/tables/${String(table.id)}/open`, {
    package_id: pkg.id,
    guests: [{ guest_type_id: guestType.id, count: 2 }],
  });
  sessionId = String(session.id);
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
  const beeps = await countBeeps(page);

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

test("a guest calls for the bill, the monitor rings, and the guest sees when the staff answer", async ({
  browser,
  page,
}) => {
  const beeps = await countBeeps(page);
  await page.goto("/monitor");
  await page.getByLabel("ชื่อผู้ใช้").fill(OWNER_USER);
  await page.getByLabel("รหัสผ่าน").fill(ownerPassword());
  await page.getByRole("button", { name: "เข้าสู่ระบบ" }).click();
  await expect(page.getByRole("heading", { name: "จอมอนิเตอร์" })).toBeVisible();
  await page.getByRole("button", { name: "เปิดเสียง" }).click();
  await expect.poll(beeps).toBe(1);

  const guest = await browser.newPage();
  await guest.goto(`/t/${qrToken}`);
  await guest.getByRole("button", { name: "ขอเช็คบิล" }).click();
  await expect(
    guest.getByRole("button", { name: "ขอบิลแล้ว รอพนักงาน…" }),
  ).toBeDisabled();

  const calls = page.getByLabel("ลูกค้าเรียก");
  await expect(calls).toContainText(`โต๊ะ ${TABLE} ขอเช็คบิล`, {
    timeout: 3000,
  });
  await expect.poll(beeps).toBe(4);

  await calls.getByRole("button", { name: "รับทราบ" }).click();
  await expect(calls).toHaveCount(0);
  await expect(
    guest.getByRole("button", { name: "พนักงานรับทราบแล้ว" }),
  ).toBeVisible({ timeout: 3000 });
  await guest.close();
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

test("the kitchen takes an order to the table and the guest follows each step", async ({
  browser,
}) => {
  const COOK = `cook${RUN}`;
  const password = `Pw-${randomBytes(12).toString("hex")}`;
  await api.post("/admin/users", {
    username: COOK,
    display_name: "ครัว E2E",
    password,
    role_id: await api.roleId("kitchen"),
  });
  // one dish per station; they are not part of the package, so they are priced extras
  const dish = async (station: string, name: string) => {
    const cat = await api.post("/admin/menu-categories", {
      name: `หมวด${station} ${RUN}`,
      station,
    });
    const item = await api.post("/admin/menu-items", {
      category_id: cat.id,
      name,
      pricing_type: "extra",
      price: 40,
    });
    return { menu_item_id: item.id, quantity: 1 };
  };
  const hot = `ซุป ${RUN}`;
  const cold = `โซดา ${RUN}`;
  const lines = [await dish(`ครัว${RUN}`, hot), await dish(`บาร์${RUN}`, cold)];

  const cook = await browser.newPage();
  const beeps = await countBeeps(cook);
  await cook.goto("/kitchen");
  await cook.getByLabel("ชื่อผู้ใช้").fill(COOK);
  await cook.getByLabel("รหัสผ่าน").fill(password);
  await cook.getByRole("button", { name: "เข้าสู่ระบบ" }).click();
  await expect(cook.getByRole("heading", { name: "จอครัว" })).toBeVisible();
  await expect(cook.getByText("เชื่อมต่อสด")).toBeVisible();
  await cook.getByRole("button", { name: "เปิดเสียง" }).click();
  await expect.poll(beeps).toBe(1);

  const guest = await browser.newPage();
  await guest.goto(`/t/${qrToken}`);
  await guest.getByRole("tab", { name: "ออเดอร์" }).click();

  const order = await api.post(`/pos/sessions/${sessionId}/orders`, {
    items: lines,
  });
  const number = String(order.order_number);
  const card = cook.getByRole("listitem", { name: `โต๊ะ ${TABLE} ${number}` });
  await expect(card).toBeVisible({ timeout: 3000 });
  await expect.poll(beeps).toBe(2);
  await expect(cook.getByText("บาท")).toHaveCount(0);

  await cook.getByRole("button", { name: `บาร์${RUN}` }).click();
  await expect(card.getByText(`${cold} × 1`)).toBeVisible();
  await expect(card.getByText(`${hot} × 1`)).toHaveCount(0);
  await cook.getByRole("button", { name: "ทุกสถานี" }).click();

  const onPhone = guest.getByRole("listitem", { name: `ออเดอร์ ${number}` });
  for (const [button, label] of [
    ["รับทั้งออเดอร์", "กำลังทำ"],
    ["พร้อมเสิร์ฟทั้งออเดอร์", "พร้อมเสิร์ฟ"],
    ["เสิร์ฟทั้งออเดอร์", "เสิร์ฟแล้ว"],
  ]) {
    await card.getByRole("button", { name: button }).click();
    await expect(onPhone.getByText(label, { exact: true })).toHaveCount(2);
  }
  await expect(card).toHaveCount(0);
  await cook.getByText(/^เสิร์ฟแล้ววันนี้/).click();
  await expect(cook.getByText(new RegExp(number))).toBeVisible();

  await guest.close();
  await cook.close();
});
