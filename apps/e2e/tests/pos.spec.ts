import { readFile } from "node:fs/promises";

import { expect, type Page, test } from "@playwright/test";

import {
  login,
  openFromNav,
  OwnerApi,
  OWNER_USER,
  ownerPassword,
  pageAlert,
  RUN,
} from "./helpers";

// The whole service of one table, as floor staff would do it: open, order, ask for the bill, discount, take cash,
// close, print the receipt, and clean the table. Data is prepared through the API; the flow itself runs in the browser.
test.describe.configure({ mode: "serial" });

const T1 = `P1-${RUN}`;
const T2 = `P2-${RUN}`;
const ADULT = `ผู้ใหญ่ ${RUN}`;
const PACKAGE = `บุฟเฟต์ ${RUN}`;
const INCLUDED = `หมูสไลซ์ ${RUN}`;
const EXTRA = `เบียร์สด ${RUN}`;
const STAFF = `floor${RUN}`;
const STAFF_PASSWORD = `pw-${RUN}-floor-1`;

let page: Page;

test.beforeAll(async ({ browser }) => {
  const api = await OwnerApi.login();
  try {
    // Plain money rules so the totals below are easy to check: no service charge, no rounding.
    await api.patch("/admin/settings/restaurant", {
      service_charge_rate: 0,
      rounding_mode: "none",
      vat_rate: 7,
      require_cleaning: true,
    });
    await api.post("/admin/tables", { code: T1, seats: 4 });
    await api.post("/admin/tables", { code: T2, seats: 4 });
    const cat = await api.post("/admin/menu-categories", {
      name: `หมวดสั่ง ${RUN}`,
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
    await api.put(`/admin/packages/${pkg.id}/items`, {
      item_ids: [included.id],
    });
    await api.post("/admin/guest-types", { name: ADULT, price_percent: 100 });
    await api.post("/admin/users", {
      username: STAFF,
      display_name: `พนักงาน ${RUN}`,
      password: STAFF_PASSWORD,
      role_id: await api.roleId("staff"),
    });
  } finally {
    await api.dispose();
  }
  page = await browser.newPage();
});
test.afterAll(async () => {
  await page.close();
});

const card = (p: Page, code: string, status: string) =>
  p.getByRole("button", { name: `โต๊ะ ${code} ${status}` });

async function openTable(p: Page, code: string, adults: string) {
  await card(p, code, "ว่าง").click();
  const dialog = p.getByRole("dialog");
  await expect(
    dialog.getByRole("heading", { name: `เปิดโต๊ะ ${code}` }),
  ).toBeVisible();
  const option = dialog.locator("#open-package option", { hasText: PACKAGE });
  await dialog
    .locator("#open-package")
    .selectOption((await option.getAttribute("value")) ?? "");
  await dialog.getByLabel(ADULT).fill(adults);
  await dialog.getByRole("button", { name: "เปิดโต๊ะ" }).click();
  await expect(
    dialog.getByRole("heading", { name: new RegExp(`โต๊ะ ${code}`) }),
  ).toBeVisible();
  return dialog;
}

test("floor staff sign in and land on the table board", async () => {
  await login(page, OWNER_USER, ownerPassword());
  await expect(page).toHaveURL(/\/admin\/pos/);
  await expect(
    page.getByRole("heading", { name: "โต๊ะ", level: 1 }),
  ).toBeVisible();
  await expect(card(page, T1, "ว่าง")).toBeVisible();
  await expect(card(page, T2, "ว่าง")).toBeVisible();
});

test("open a table with two adults: the server starts a 90 minute timer", async () => {
  const dialog = await openTable(page, T1, "2");
  await expect(dialog.getByText(/^S-\d{8}-\d{4}$/)).toBeVisible();
  await expect(dialog.getByLabel("เวลาที่เหลือ")).toHaveText(/^1:(29|30):\d{2}$/);
  await expect(dialog.getByText(`${PACKAGE}`).first()).toBeVisible();
  await expect(
    dialog.getByText(new RegExp(`2 คน \\(${ADULT} 2\\)`)),
  ).toBeVisible();
});

test("extend the session by 30 minutes", async () => {
  const dialog = page.getByRole("dialog");
  await dialog
    .getByRole("group", { name: "ต่อเวลา" })
    .getByRole("button", { name: "+30 นาที" })
    .click();
  await expect(dialog.getByLabel("เวลาที่เหลือ")).toHaveText(
    /^(1:59|2:00):\d{2}$/,
  );
  await expect(dialog.getByText("30 นาที", { exact: true })).toBeVisible();
});

test("order an included dish and two extra beers; the bill follows", async () => {
  const dialog = page.getByRole("dialog");
  await dialog.getByRole("button", { name: "สั่งอาหาร" }).click();
  await dialog.getByRole("button", { name: `เพิ่ม ${INCLUDED}` }).click();
  await dialog.getByRole("button", { name: `เพิ่ม ${EXTRA}` }).click();
  await dialog.getByRole("button", { name: `เพิ่ม ${EXTRA}` }).click();
  await dialog.getByRole("button", { name: "ส่งออเดอร์" }).click();

  const order = dialog.getByRole("list").filter({ hasText: INCLUDED }).first();
  await expect(order).toBeVisible();
  await expect(dialog.getByText(`${EXTRA} × 2`, { exact: true })).toBeVisible();
  // 2 adults x 299 + 2 beers x 65
  await expect(dialog.getByTestId("bill-total")).toHaveText("728.00");
});

test("the kitchen status can be advanced, and a pending beer can be cancelled", async () => {
  const dialog = page.getByRole("dialog");
  await dialog.getByRole("button", { name: `เริ่มทำ ${INCLUDED}` }).click();
  await expect(dialog.getByText("กำลังทำ")).toBeVisible();
  await expect(
    dialog.getByRole("button", { name: `เสิร์ฟแล้ว ${INCLUDED}` }),
  ).toBeVisible();

  await dialog.getByRole("button", { name: `ยกเลิก ${EXTRA}` }).click();
  await expect(dialog.getByTestId("bill-total")).toHaveText("598.00");
  // Order the beers again so the rest of the flow has an extra on the bill.
  await dialog.getByRole("button", { name: "สั่งอาหาร" }).click();
  await dialog.getByRole("button", { name: `เพิ่ม ${EXTRA}` }).click();
  await dialog.getByRole("button", { name: `เพิ่ม ${EXTRA}` }).click();
  await dialog.getByRole("button", { name: "ส่งออเดอร์" }).click();
  await expect(dialog.getByTestId("bill-total")).toHaveText("728.00");
});

test("ask for the bill, give 10% off, take cash and see the change", async () => {
  const dialog = page.getByRole("dialog");
  await dialog.getByRole("button", { name: "เรียกเก็บเงิน" }).click();
  await expect(dialog.getByRole("button", { name: "สั่งอาหาร" })).toHaveCount(0);

  await dialog.getByLabel("ค่าส่วนลด").fill("10");
  await dialog.getByLabel("เหตุผลส่วนลด").fill("ลูกค้าประจำ");
  await dialog.getByRole("button", { name: "ใช้ส่วนลด" }).click();
  // 728.00 - 72.80
  await expect(dialog.getByTestId("bill-total")).toHaveText("655.20");

  await expect(dialog.getByRole("button", { name: "ปิดโต๊ะ" })).toHaveCount(0); // still owes money
  await dialog.getByLabel("รับเงินมา (บาท)").fill("1000");
  await expect(dialog.getByText("เงินทอน 344.80 บาท")).toBeVisible();
  await dialog.getByRole("button", { name: /รับชำระ 655\.20/ }).click();
  await expect(dialog.getByText("ชำระแล้ว")).toBeVisible();
});

test("close the table and print the receipt", async () => {
  const dialog = page.getByRole("dialog");
  await dialog.getByRole("button", { name: "ปิดโต๊ะ" }).click();
  await dialog.getByRole("link", { name: "ดูและพิมพ์ใบเสร็จ" }).click();

  await expect(page).toHaveURL(/\/admin\/pos\/receipt\//);
  const receipt = page.getByRole("article", { name: /^ใบเสร็จ R-\d{8}-\d{4}$/ });
  await expect(receipt).toBeVisible();
  await expect(receipt.getByTestId("receipt-total")).toHaveText("655.20");
  await expect(receipt.getByText(T1, { exact: true })).toBeVisible();
  await expect(receipt.getByText(/ส่วนลด \(ลูกค้าประจำ\)/)).toBeVisible();
  await expect(receipt.getByText("เงินทอน")).toBeVisible();
  await expect(receipt.getByText("ใบเสร็จรับเงิน ไม่ใช่ใบกำกับภาษี")).toBeVisible();
  await expect(page.getByRole("button", { name: "พิมพ์ใบเสร็จ" })).toBeEnabled();
});

test("the closed table waits for cleaning until staff mark it ready", async () => {
  // Going back to the board keeps the session dialog open (the route state is preserved).
  await page
    .getByRole("navigation", { name: "เมนูหลัก" })
    .getByRole("link", { name: "โต๊ะ (POS)" })
    .click();
  // Wait for the restored dialog, or Escape can arrive before it and close nothing.
  await expect(page.getByRole("dialog")).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await expect(
    page.getByRole("heading", { name: "โต๊ะ", level: 1 }),
  ).toBeVisible();
  await expect(card(page, T1, "รอทำความสะอาด")).toBeVisible();
  await card(page, T1, "รอทำความสะอาด").click();
  await expect(page.getByText(`โต๊ะ ${T1} พร้อมใช้งานแล้ว`)).toBeVisible();
  await expect(card(page, T1, "ว่าง")).toBeVisible();
});

test("a staff member can open a table and order but sees no payment or extend controls", async ({
  browser,
}) => {
  const staff = await browser.newPage();
  try {
    await login(staff, STAFF, STAFF_PASSWORD);
    await expect(staff).toHaveURL(/\/admin\/pos/);
    await expect(staff.getByRole("link", { name: "ผู้ใช้งาน" })).toHaveCount(0);

    const dialog = await openTable(staff, T2, "1");
    await expect(dialog.getByRole("button", { name: "สั่งอาหาร" })).toBeVisible();
    await expect(
      dialog.getByRole("button", { name: "แก้จำนวนคน" }),
    ).toBeVisible();
    await expect(dialog.getByRole("group", { name: "ต่อเวลา" })).toHaveCount(0);
    await expect(
      dialog.getByRole("button", { name: "เรียกเก็บเงิน" }),
    ).toHaveCount(0);
    await expect(dialog.getByRole("button", { name: "ยกเลิกโต๊ะ" })).toHaveCount(
      0,
    );
    await expect(pageAlert(staff)).toHaveCount(0);
  } finally {
    await staff.close();
  }
});

test("a cancelled session frees the table at once", async () => {
  // The owner cancels the staff member's session (opened at the wrong table); no orders yet, so it is allowed.
  await page.reload();
  await expect(card(page, T2, "มีลูกค้า")).toBeVisible();
  await card(page, T2, "มีลูกค้า").click();
  const dialog = page.getByRole("dialog");
  await dialog.getByRole("button", { name: "ยกเลิกโต๊ะ" }).click();
  await dialog.getByLabel("เหตุผลที่ยกเลิก").fill("เปิดผิดโต๊ะ");
  await dialog.getByRole("button", { name: "ยืนยันยกเลิกโต๊ะ" }).click();
  await expect(card(page, T2, "ว่าง")).toBeVisible();
});

test("the owner sees that sale in the reports and who did what in the audit log", async () => {
  // Only the table closed above counts; the cancelled one does not.
  await openFromNav(page, "รายงาน", "รายงาน");
  const sales = page.getByRole("region", { name: "ยอดขายรายวัน" });
  await expect(sales.getByRole("row", { name: /^รวม/ })).toContainText(
    "655.20",
  );
  await expect(sales.getByRole("row", { name: /^รวม/ })).toContainText("72.80");

  const menu = page.getByRole("region", { name: "เมนูที่สั่ง" });
  await expect(
    menu.getByRole("row", { name: new RegExp(EXTRA) }),
  ).toContainText("130.00");
  const tables = page.getByRole("region", { name: "การใช้โต๊ะและระยะเวลานั่ง" });
  await expect(tables.getByRole("row", { name: new RegExp(T1) })).toBeVisible();
  await expect(tables.getByText(T2)).toHaveCount(0);

  const download = page.waitForEvent("download");
  await page.getByRole("button", { name: "ดาวน์โหลด CSV ยอดขายรายวัน" }).click();
  const file = await download;
  expect(file.suggestedFilename()).toMatch(
    /^sales_\d{4}-\d{2}-\d{2}_\d{4}-\d{2}-\d{2}\.csv$/,
  );
  expect(await readFile(await file.path(), "utf8")).toContain("655.2");

  await openFromNav(page, "บันทึกการใช้งาน", "บันทึกการใช้งาน");
  await page.getByLabel("กรองตามการกระทำ").fill("session.cancel");
  await page.getByRole("button", { name: "E2E Owner" }).first().click();
  await expect(
    page.getByRole("button", { name: /ผู้ใช้: E2E Owner/ }),
  ).toBeVisible();
  await expect(
    page.getByRole("cell", { name: "session.cancel", exact: true }),
  ).toBeVisible();
});
