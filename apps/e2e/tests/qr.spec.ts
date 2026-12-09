import { expect, type Page, test } from "@playwright/test";

import { login, OwnerApi, OWNER_USER, ownerPassword, RUN } from "./helpers";

// Guests scan the code on their table and order from their phone; the floor sees it, the kitchen advances it,
// and the table's token stops working once the table is paid. Setup goes through the API; the flows run in browsers.
test.describe.configure({ mode: "serial" });

const TABLE = `Q1-${RUN}`;
const TABLE_2 = `Q2-${RUN}`;
const ADULT = `ผู้ใหญ่คิวอาร์ ${RUN}`;
const PACKAGE = `บุฟเฟต์คิวอาร์ ${RUN}`;
const INCLUDED = `ผักสด ${RUN}`;
const EXTRA = `ชานมไข่มุก ${RUN}`;

type Ids = {
  sessionId: string;
  tableId: string;
  table2Id: string;
  token: string;
};
const ids = {} as Ids;
let api: OwnerApi;
let staff: Page;
let guest: Page;

test.beforeAll(async ({ browser }) => {
  api = await OwnerApi.login();
  await api.patch("/admin/settings/restaurant", {
    service_charge_rate: 0,
    rounding_mode: "none",
    vat_rate: 7,
    qr_max_item_quantity: 10,
    qr_max_pending_items: 30,
    qr_cancel_window_seconds: 60,
  });
  const table = await api.post("/admin/tables", { code: TABLE, seats: 4 });
  const table2 = await api.post("/admin/tables", { code: TABLE_2, seats: 4 });
  ids.tableId = String(table.id);
  ids.table2Id = String(table2.id);
  const cat = await api.post("/admin/menu-categories", {
    name: `หมวดคิวอาร์ ${RUN}`,
  });
  const included = await api.post("/admin/menu-items", {
    category_id: cat.id,
    name: INCLUDED,
  });
  await api.post("/admin/menu-items", {
    category_id: cat.id,
    name: EXTRA,
    pricing_type: "extra",
    price: 65,
  });
  const pkg = await api.post("/admin/packages", {
    name: PACKAGE,
    price: 299,
    duration_minutes: 90,
    warning_offsets_minutes: [30, 10, 5],
  });
  await api.put(`/admin/packages/${pkg.id}/items`, { item_ids: [included.id] });
  const adult = await api.post("/admin/guest-types", {
    name: ADULT,
    price_percent: 100,
  });
  const session = await api.post(`/pos/tables/${ids.tableId}/open`, {
    package_id: pkg.id,
    guests: [{ guest_type_id: adult.id, count: 2 }],
  });
  ids.sessionId = String(session.id);
  ids.token = String((await api.get(`/admin/tables/${ids.tableId}/qr`)).token);

  staff = await browser.newPage();
  // A guest is a phone with no account: a fresh context, a phone-sized screen.
  const phone = await browser.newContext({
    viewport: { width: 390, height: 844 },
    hasTouch: true,
  });
  guest = await phone.newPage();
});
test.afterAll(async () => {
  await guest.context().close();
  await staff.close();
  await api.dispose();
});

const guestUrl = (token: string) => `/t/${token}`;

test("a manager opens the QR sign for a table", async () => {
  await login(staff, OWNER_USER, ownerPassword());
  await staff
    .getByRole("navigation", { name: "เมนูหลัก" })
    .getByRole("link", { name: "โต๊ะและโซน" })
    .click();
  await staff
    .getByRole("link", { name: `ป้าย QR ${TABLE}`, exact: true })
    .click();

  await expect(
    staff.getByRole("heading", { name: `โต๊ะ ${TABLE}` }),
  ).toBeVisible();
  await expect(
    staff.getByRole("img", { name: `QR code ของโต๊ะ ${TABLE}` }).locator("svg"),
  ).toBeVisible();
  await expect(
    staff.getByText(new URL(guestUrl(ids.token), staff.url()).href),
  ).toBeVisible();
  await expect(staff.getByRole("button", { name: "พิมพ์" })).toBeEnabled();
});

test("a guest scans the code and sees the table, the clock and the menu", async () => {
  await guest.goto(guestUrl(ids.token));
  await expect(
    guest.getByRole("heading", { name: `โต๊ะ ${TABLE}` }),
  ).toBeVisible();
  await expect(guest.getByText(PACKAGE)).toBeVisible();
  await expect(guest.getByLabel("เวลาที่เหลือ")).toHaveText(
    /^เหลือ 1:(29|30):\d{2}$/,
  );

  const included = guest.getByRole("listitem").filter({ hasText: INCLUDED });
  await expect(included.getByText("รวมในแพ็กเกจ")).toBeVisible();
  const extra = guest.getByRole("listitem").filter({ hasText: EXTRA });
  await expect(extra.getByText("65.00 บาท")).toBeVisible();
  // the guest page needs no account: no staff navigation, no sign-in
  await expect(guest.getByRole("link", { name: "ผู้ใช้งาน" })).toHaveCount(0);
});

test("the guest fills the basket and sends the order", async () => {
  await guest
    .getByRole("button", { name: `เพิ่ม ${INCLUDED}`, exact: true })
    .click();
  await guest
    .getByRole("button", { name: `เพิ่ม ${EXTRA}`, exact: true })
    .click();
  await guest
    .getByRole("button", { name: `เพิ่ม ${EXTRA}`, exact: true })
    .click();

  await guest.getByRole("tab", { name: "ตะกร้า (3)" }).click();
  await expect(guest.getByText("ส่วนที่คิดเงินเพิ่ม 130.00 บาท")).toBeVisible();
  await guest.getByLabel("หมายเหตุถึงครัว").fill("ไม่หวานมาก");
  await guest.getByRole("button", { name: /ส่งออเดอร์/ }).click();

  await expect(guest.getByText("ส่งออเดอร์ให้ครัวแล้ว")).toBeVisible();
  const order = guest.getByRole("listitem", { name: /^ออเดอร์ O-\d{8}-\d{4}$/ });
  await expect(order).toHaveCount(1);
  await expect(order.getByText(`${EXTRA} × 2`)).toBeVisible();
  await expect(order.getByText("สั่งผ่าน QR")).toBeVisible();
  await expect(order.getByText("หมายเหตุ: ไม่หวานมาก")).toBeVisible();
  await expect(order.getByText("รอทำ")).toHaveCount(2);
});

test("a basket survives a reload", async () => {
  await guest.getByRole("tab", { name: "เมนู" }).click();
  await guest
    .getByRole("button", { name: `เพิ่ม ${INCLUDED}`, exact: true })
    .click();
  await guest.reload();
  await expect(guest.getByRole("tab", { name: "ตะกร้า (1)" })).toBeVisible();
  // empty it again so the bill below only holds what was sent
  await guest.getByRole("tab", { name: "ตะกร้า (1)" }).click();
  await guest
    .getByRole("button", { name: `ลด ${INCLUDED}`, exact: true })
    .click();
  await expect(guest.getByText("ตะกร้ายังว่าง")).toBeVisible();
});

test("the floor sees the guest's order and the kitchen can start it", async () => {
  await staff.goto("/admin/pos");
  await staff
    .getByRole("button", { name: new RegExp(`^โต๊ะ ${TABLE} `) })
    .click();
  const dialog = staff.getByRole("dialog");
  await expect(dialog.getByText(/^O-\d{8}-\d{4}$/)).toBeVisible();
  await expect(dialog.getByText(`${EXTRA} × 2`, { exact: true })).toBeVisible();
  // 2 adults x 299 + 2 x 65
  await expect(dialog.getByTestId("bill-total")).toHaveText("728.00");
  await dialog.getByRole("button", { name: `เริ่มทำ ${INCLUDED}` }).click();
  await expect(dialog.getByText("กำลังทำ")).toBeVisible();
  await staff.keyboard.press("Escape");
});

test("the guest page follows the kitchen without a reload", async () => {
  await guest.getByRole("tab", { name: "ออเดอร์" }).click();
  const order = guest.getByRole("listitem", { name: /^ออเดอร์ O-/ });
  // polled every 5 seconds
  await expect(order.getByText("กำลังทำ")).toBeVisible({ timeout: 15_000 });
  await expect(
    order.getByRole("button", { name: `ยกเลิก ${INCLUDED}` }),
  ).toHaveCount(0);
});

test("a guest can take back a fresh dish, and the bill follows", async () => {
  await guest.getByRole("tab", { name: "เมนู" }).click();
  await guest
    .getByRole("button", { name: `เพิ่ม ${EXTRA}`, exact: true })
    .click();
  await guest.getByRole("tab", { name: "ตะกร้า (1)" }).click();
  await guest.getByRole("button", { name: /ส่งออเดอร์/ }).click();
  await expect(guest.getByText("ส่งออเดอร์ให้ครัวแล้ว")).toBeVisible();

  const newest = guest.getByRole("listitem", { name: /^ออเดอร์ O-/ }).first();
  await expect(newest.getByText(`${EXTRA} × 1`)).toBeVisible();
  await newest.getByRole("button", { name: `ยกเลิก ${EXTRA}` }).click();
  await expect(guest.getByText(`ยกเลิก ${EXTRA} แล้ว`)).toBeVisible();
  await expect(
    newest.getByRole("button", { name: `ยกเลิก ${EXTRA}` }),
  ).toHaveCount(0);

  const bill = (await api.get(`/pos/sessions/${ids.sessionId}/bill`)) as {
    total: number;
  };
  expect(bill.total).toBe(728);
});

test("the quantity limit is the restaurant's setting", async () => {
  await api.patch("/admin/settings/restaurant", { qr_max_item_quantity: 2 });
  await guest.reload();
  const add = guest.getByRole("button", { name: `เพิ่ม ${EXTRA}`, exact: true });
  for (let i = 0; i < 4; i++) await add.click();
  await guest.getByRole("tab", { name: "ตะกร้า (2)" }).click();
  await expect(guest.getByLabel(`จำนวน ${EXTRA}`)).toHaveText("2");
  await expect(
    guest.getByRole("button", { name: `เพิ่ม ${EXTRA}`, exact: true }),
  ).toBeDisabled();
  await guest.getByRole("button", { name: `ลด ${EXTRA}`, exact: true }).click();
  await guest.getByRole("button", { name: `ลด ${EXTRA}`, exact: true }).click();
});

test("replacing the QR kills the old code but not a table that is not open", async ({
  browser,
}) => {
  await staff.goto(`/admin/tables/${ids.tableId}/qr`);
  await expect(
    staff.getByRole("heading", { name: `โต๊ะ ${TABLE}` }),
  ).toBeVisible();
  await staff.getByRole("button", { name: "สร้าง QR ใหม่" }).click();
  await staff.getByRole("button", { name: "สร้างใหม่" }).click();
  const fresh = (await api.get(`/admin/tables/${ids.tableId}/qr`))
    .token as string;
  expect(fresh).not.toBe(ids.token);
  await expect(staff.getByText(new RegExp(`/t/${fresh}$`))).toBeVisible();

  const other = await (
    await browser.newContext({ viewport: { width: 390, height: 844 } })
  ).newPage();
  await other.goto(guestUrl(ids.token));
  await expect(other.locator("[data-slot=alert]")).toContainText(
    "QR code นี้ใช้งานไม่ได้",
  );
  await other.context().close();
  ids.token = fresh;

  // a table nobody is sitting at explains itself
  const empty = (await api.get(`/admin/tables/${ids.table2Id}/qr`))
    .token as string;
  const third = await (
    await browser.newContext({ viewport: { width: 390, height: 844 } })
  ).newPage();
  await third.goto(guestUrl(empty));
  await expect(third.locator("[data-slot=alert]")).toContainText(
    "ยังไม่เปิดให้บริการ",
  );
  await third.context().close();
});

test("while the bill is being paid the guest can look but not order", async () => {
  await api.post(`/pos/sessions/${ids.sessionId}/request-payment`, {});
  await guest.getByRole("tab", { name: "เมนู" }).click();
  await expect(guest.getByText("โต๊ะกำลังเช็คบิล สั่งอาหารเพิ่มไม่ได้")).toBeVisible({
    timeout: 15_000,
  });
  await expect(
    guest.getByRole("button", { name: `เพิ่ม ${EXTRA}`, exact: true }),
  ).toBeDisabled();
  await guest.getByRole("tab", { name: "ออเดอร์" }).click();
  await expect(
    guest.getByRole("listitem", { name: /^ออเดอร์ O-/ }).first(),
  ).toBeVisible();
});

test("reloading the page while the bill is being paid still shows the menu and orders", async () => {
  // The QR was replaced earlier, so reload by scanning the current code.
  await guest.goto(guestUrl(ids.token));
  await guest.getByRole("tab", { name: "เมนู" }).click();
  await expect(guest.getByText("โต๊ะกำลังเช็คบิล สั่งอาหารเพิ่มไม่ได้")).toBeVisible({
    timeout: 15_000,
  });
  await expect(guest.getByText("ตอนนี้สั่งอาหารไม่ได้ กรุณาแจ้งพนักงาน")).toHaveCount(0);
  await guest.getByRole("tab", { name: "ออเดอร์" }).click();
  await expect(
    guest.getByRole("listitem", { name: /^ออเดอร์ O-/ }).first(),
  ).toBeVisible();
});

test("once the table is paid and closed the guest's page says so", async () => {
  await api.post(`/pos/sessions/${ids.sessionId}/payments`, {
    method: "cash",
    received: 1000,
  });
  await api.post(`/pos/sessions/${ids.sessionId}/close`, {});
  await expect(
    guest.getByRole("status").filter({ hasText: "ขอบคุณที่ใช้บริการ" }),
  ).toBeVisible({
    timeout: 15_000,
  });
});
