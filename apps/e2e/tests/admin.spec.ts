import { expect, type Page, test } from "@playwright/test";

import {
  login,
  openFromNav,
  OWNER_USER,
  ownerPassword,
  pageAlert,
  png,
  RUN,
} from "./helpers";

// One signed-in owner session is shared by the whole flow. The refresh token rotates on use, so
// sharing a stored session between browser contexts would trip reuse detection (and the login
// endpoint is rate limited), which is why this suite signs in once and then navigates like a user.
test.describe.configure({ mode: "serial" });

const CASHIER = `cash${RUN}`;
const CASHIER_PASSWORD = `pw-${RUN}-cashier-1`;
const ZONE = `โซน ${RUN}`;
const CATEGORY = `หมวด ${RUN}`;
const INCLUDED = `หมูสามชั้น ${RUN}`;
const EXTRA = `เบียร์ ${RUN}`;
const PACKAGE = `แพ็กเกจ ${RUN}`;

let page: Page;

test.beforeAll(async ({ browser }) => {
  page = await browser.newPage();
});
test.afterAll(async () => {
  await page.close();
});

test("anonymous visitors are sent to the login page, and bad passwords are refused", async ({
  browser,
}) => {
  const anon = await browser.newPage();
  await anon.goto("/admin/users");
  await expect(anon).toHaveURL(/\/login\?next=%2Fadmin%2Fusers/);

  await anon.getByLabel("ชื่อผู้ใช้").fill(OWNER_USER);
  await anon.getByLabel("รหัสผ่าน").fill("definitely-wrong-password");
  await anon.getByRole("button", { name: "เข้าสู่ระบบ" }).click();
  await expect(pageAlert(anon)).toContainText("ชื่อผู้ใช้หรือรหัสผ่านไม่ถูกต้อง");
  await expect(anon).toHaveURL(/\/login/);
  await anon.close();
});

test("the owner signs in, lands on the table board, and keeps the session across a reload", async () => {
  await login(page, OWNER_USER, ownerPassword());
  await expect(page).toHaveURL(/\/admin\/pos/);
  await expect(
    page.getByRole("heading", { name: "โต๊ะ", level: 1 }),
  ).toBeVisible();
  await page
    .getByRole("navigation", { name: "เมนูหลัก" })
    .getByRole("link", { name: "ผู้ใช้งาน" })
    .click();
  await expect(page).toHaveURL(/\/admin\/users/);
  await expect(
    page.getByRole("heading", { name: "ผู้ใช้งาน", level: 1 }),
  ).toBeVisible();
  await expect(page.getByText("E2E Owner · เจ้าของร้าน")).toBeVisible();

  await page.reload();
  await expect(
    page.getByRole("heading", { name: "ผู้ใช้งาน", level: 1 }),
  ).toBeVisible();
  await expect(page).toHaveURL(/\/admin\/users/);
});

test("the owner creates a cashier account", async () => {
  await page.getByRole("button", { name: "เพิ่มผู้ใช้" }).click();
  const dialog = page.getByRole("dialog");
  await dialog.getByLabel("ชื่อผู้ใช้").fill(CASHIER);
  await dialog.getByLabel("ชื่อที่แสดง").fill(`แคชเชียร์ ${RUN}`);
  await dialog.getByLabel("บทบาท").selectOption({ label: "แคชเชียร์" });
  await dialog.getByLabel(/รหัสผ่านเริ่มต้น/).fill(CASHIER_PASSWORD);
  await dialog.getByRole("button", { name: "สร้างผู้ใช้" }).click();
  await expect(dialog).toBeHidden();

  const row = page.getByRole("row", { name: new RegExp(CASHIER) });
  await expect(row).toContainText("แคชเชียร์");
  await expect(row).toContainText("ใช้งาน");
});

test("a too-short password is rejected with a clear message", async () => {
  await page.getByRole("button", { name: "เพิ่มผู้ใช้" }).click();
  const dialog = page.getByRole("dialog");
  await dialog.getByLabel("ชื่อผู้ใช้").fill(`weak${RUN}`);
  await dialog.getByLabel("ชื่อที่แสดง").fill("Weak");
  await dialog.getByLabel(/รหัสผ่านเริ่มต้น/).fill("short");
  await dialog.getByRole("button", { name: "สร้างผู้ใช้" }).click();
  await expect(dialog.getByRole("alert")).toContainText("10–128 ตัวอักษร");
  await page.keyboard.press("Escape");
  await expect(dialog).toBeHidden();
});

test("settings: service charge and baht rounding are saved and survive a reload", async () => {
  await openFromNav(page, "ตั้งค่าร้าน", "ตั้งค่าร้าน");
  const restaurant = page.getByRole("form", { name: "ตั้งค่าร้าน" });
  await restaurant.getByLabel("ค่าบริการ (%)").fill("10");
  await restaurant.getByLabel("การปัดเศษยอดสุทธิ").selectOption("baht");
  await restaurant.getByRole("button", { name: "บันทึก" }).click();
  await expect(restaurant.getByRole("status")).toHaveText("บันทึกแล้ว");

  const branch = page.getByRole("form", { name: "ข้อมูลสาขา" });
  await branch.getByLabel("ที่อยู่").fill(`1 ถนนทดสอบ ${RUN}`);
  await branch.getByRole("button", { name: "บันทึก" }).click();
  await expect(branch.getByRole("status")).toHaveText("บันทึกแล้ว");

  await page.reload();
  await expect(
    page.getByRole("form", { name: "ตั้งค่าร้าน" }).getByLabel("ค่าบริการ (%)"),
  ).toHaveValue("10");
  await expect(
    page.getByRole("form", { name: "ตั้งค่าร้าน" }).getByLabel("การปัดเศษยอดสุทธิ"),
  ).toHaveValue("baht");
  await expect(
    page.getByRole("form", { name: "ข้อมูลสาขา" }).getByLabel("ที่อยู่"),
  ).toHaveValue(`1 ถนนทดสอบ ${RUN}`);
});

test("settings: an invalid rate is refused before it reaches the server", async () => {
  const restaurant = page.getByRole("form", { name: "ตั้งค่าร้าน" });
  await restaurant.getByLabel(/VAT/).fill("abc");
  await restaurant.getByRole("button", { name: "บันทึก" }).click();
  await expect(restaurant.getByRole("alert")).toContainText("ตัวเลข");
  await page.reload(); // discard the bad edit
});

test("tables: create a zone and tables, hit the duplicate-code rule, edit and delete", async () => {
  await openFromNav(page, "โต๊ะและโซน", "โต๊ะและโซน");

  await page.getByRole("button", { name: "เพิ่มโซน" }).click();
  let dialog = page.getByRole("dialog");
  await dialog.getByLabel("ชื่อโซน").fill(ZONE);
  await dialog.getByRole("button", { name: "บันทึก" }).click();
  await expect(dialog).toBeHidden();
  const zone = page.getByRole("region", { name: ZONE });
  await expect(zone).toContainText("ยังไม่มีโต๊ะในโซนนี้");

  const addTable = async (code: string, seats: string) => {
    await page.getByRole("button", { name: "เพิ่มโต๊ะ" }).click();
    dialog = page.getByRole("dialog");
    await dialog.getByLabel("รหัสโต๊ะ").fill(code);
    await dialog.getByLabel("จำนวนที่นั่ง").fill(seats);
    await dialog.getByLabel("โซน").selectOption({ label: ZONE });
    await dialog.getByRole("button", { name: "บันทึก" }).click();
  };
  await addTable(`A${RUN}`, "4");
  await expect(dialog).toBeHidden();
  await expect(zone.getByLabel(`โต๊ะ A${RUN}`)).toContainText("4 ที่นั่ง");

  // The same code in a different case is a duplicate.
  await addTable(`a${RUN}`.toLowerCase(), "2");
  await expect(dialog.getByRole("alert")).toContainText("มีโต๊ะรหัสนี้อยู่แล้ว");
  await page.keyboard.press("Escape");

  // A zone that still has tables cannot be deleted.
  await zone.getByRole("button", { name: "ลบโซน" }).click();
  await page
    .getByRole("dialog")
    .getByRole("button", { name: "ลบ", exact: true })
    .click();
  await expect(page.getByRole("dialog").getByRole("alert")).toContainText(
    "ยังมีโต๊ะอยู่",
  );
  await page.getByRole("dialog").getByRole("button", { name: "ยกเลิก" }).click();

  // Edit the seat count.
  await zone
    .getByLabel(`โต๊ะ A${RUN}`)
    .getByRole("button", { name: "แก้ไข" })
    .click();
  dialog = page.getByRole("dialog");
  await dialog.getByLabel("จำนวนที่นั่ง").fill("6");
  await dialog.getByRole("button", { name: "บันทึก" }).click();
  await expect(dialog).toBeHidden();
  await expect(zone.getByLabel(`โต๊ะ A${RUN}`)).toContainText("6 ที่นั่ง");

  // Delete the table, then the now-empty zone.
  await zone
    .getByLabel(`โต๊ะ A${RUN}`)
    .getByRole("button", { name: "ลบ" })
    .click();
  await page
    .getByRole("dialog")
    .getByRole("button", { name: "ลบ", exact: true })
    .click();
  await expect(zone.getByLabel(`โต๊ะ A${RUN}`)).toHaveCount(0);
  await zone.getByRole("button", { name: "ลบโซน" }).click();
  await page
    .getByRole("dialog")
    .getByRole("button", { name: "ลบ", exact: true })
    .click();
  await expect(page.getByRole("region", { name: ZONE })).toHaveCount(0);
});

test("menu: categories, an included item with a photo, and an extra item with a price", async () => {
  await openFromNav(page, "เมนูอาหาร", "เมนูอาหาร");

  await page.getByRole("button", { name: "เพิ่มหมวดหมู่" }).click();
  let dialog = page.getByRole("dialog");
  await dialog.getByLabel("ชื่อหมวดหมู่").fill(CATEGORY);
  await dialog.getByRole("button", { name: "บันทึก" }).click();
  await expect(dialog).toBeHidden();
  await page.getByLabel("กรองตามหมวดหมู่").selectOption({ label: CATEGORY });

  // Included item with a photo larger than the 800 px limit.
  await page.getByRole("button", { name: "เพิ่มเมนู" }).click();
  dialog = page.getByRole("dialog");
  await dialog.getByLabel("ชื่อเมนู").fill(INCLUDED);
  await dialog.getByLabel("หมวดหมู่").selectOption({ label: CATEGORY });
  await dialog.getByLabel(/รูปภาพ/).setInputFiles({
    name: "pork.png",
    mimeType: "image/png",
    buffer: png(1200, 600),
  });
  await dialog.getByRole("button", { name: "บันทึก" }).click();
  await expect(dialog).toBeHidden();

  const row = page.getByRole("row", { name: new RegExp(INCLUDED) });
  await expect(row).toContainText("รวมในแพ็กเกจ");
  const img = row.getByRole("img", { name: INCLUDED });
  await expect(img).toBeVisible();
  // The browser really decoded the image the API served, and it was scaled down to 800 px wide.
  await expect
    .poll(() => img.evaluate((el: HTMLImageElement) => el.naturalWidth))
    .toBe(800);
  await expect
    .poll(() => img.evaluate((el: HTMLImageElement) => el.naturalHeight))
    .toBe(400);

  // Extra item: choosing "คิดเพิ่ม" reveals the price field, and bad prices are refused.
  await page.getByRole("button", { name: "เพิ่มเมนู" }).click();
  dialog = page.getByRole("dialog");
  await dialog.getByLabel("ชื่อเมนู").fill(EXTRA);
  await dialog.getByLabel("การคิดราคา").selectOption("extra");
  await dialog.getByLabel(/^ราคา/).fill("65.123");
  await dialog.getByRole("button", { name: "บันทึก" }).click();
  await expect(dialog.getByRole("alert")).toContainText("ทศนิยมไม่เกิน 2 ตำแหน่ง");
  await dialog.getByLabel(/^ราคา/).fill("65");
  await dialog.getByRole("button", { name: "บันทึก" }).click();
  await expect(dialog).toBeHidden();
  await expect(
    page.getByRole("row", { name: new RegExp(EXTRA) }),
  ).toContainText("฿65.00");
});

test("menu: a file that is not an image is rejected but the item is kept", async () => {
  await page
    .getByRole("row", { name: new RegExp(EXTRA) })
    .getByRole("button", { name: "แก้ไข" })
    .click();
  const dialog = page.getByRole("dialog");
  await dialog.getByLabel(/รูปภาพ/).setInputFiles({
    name: "evil.png",
    mimeType: "image/png",
    buffer: Buffer.from("<html><script>alert(1)</script></html>"),
  });
  await dialog.getByRole("button", { name: "บันทึก" }).click();
  await expect(dialog.getByRole("alert")).toContainText("JPEG, PNG และ WebP");
  await page.keyboard.press("Escape");
  await expect(
    page.getByRole("row", { name: new RegExp(EXTRA) }).getByRole("img"),
  ).toHaveCount(0);
});

test("packages: create a package, pick its menu, and add guest types (overlaps are refused)", async () => {
  await openFromNav(page, "แพ็กเกจ", "แพ็กเกจบุฟเฟ่ต์");

  // The demo seed created Standard and Premium; add our own package on top.
  await expect(page.getByRole("region", { name: "แพ็กเกจ" })).toContainText(
    "Premium",
  );
  await page.getByRole("button", { name: "เพิ่มแพ็กเกจ" }).click();
  let dialog = page.getByRole("dialog");
  await dialog.getByLabel("ชื่อแพ็กเกจ").fill(PACKAGE);
  await dialog.getByLabel(/ราคา/).fill("299");
  await dialog.getByLabel("ระยะเวลา (นาที)").fill("90");
  await dialog.getByLabel(/แจ้งเตือนก่อนหมดเวลา/).fill("5, 15");
  await dialog.getByRole("button", { name: "บันทึก" }).click();
  // Warnings must go from earliest to latest ("15, 5"); the server refuses the reverse order.
  await expect(dialog.getByRole("alert")).toContainText("ข้อมูลไม่ถูกต้อง");
  await dialog.getByLabel(/แจ้งเตือนก่อนหมดเวลา/).fill("15, 5");
  await dialog.getByRole("button", { name: "บันทึก" }).click();
  await expect(dialog).toBeHidden();

  const row = page.getByRole("row", { name: new RegExp(PACKAGE) });
  await expect(row).toContainText("90 นาที");
  await expect(row).toContainText("15 นาที, 5 นาที");
  await expect(row).toContainText("0 รายการ");

  await row.getByRole("button", { name: "เลือกเมนู" }).click();
  dialog = page.getByRole("dialog");
  await dialog.getByLabel(new RegExp(INCLUDED)).check();
  await dialog.getByRole("button", { name: "บันทึก" }).click();
  await expect(dialog).toBeHidden();
  await expect(row).toContainText("1 รายการ");

  // Guest types: the demo child range is 100–130 cm, so 110–120 overlaps and 130–150 does not.
  const guests = page.getByRole("region", { name: "ประเภทลูกค้า" });
  await expect(guests).toContainText("100–130 ซม.");
  await page.getByRole("button", { name: "เพิ่มประเภทลูกค้า" }).click();
  dialog = page.getByRole("dialog");
  await dialog.getByLabel("ชื่อประเภท").fill(`ซ้อน ${RUN}`);
  await dialog.getByLabel(/ราคา/).fill("70");
  await dialog.getByLabel(/ความสูงต่ำสุด/).fill("110");
  await dialog.getByLabel(/ความสูงสูงสุด/).fill("120");
  await dialog.getByRole("button", { name: "บันทึก" }).click();
  await expect(dialog.getByRole("alert")).toContainText("ช่วงความสูงทับซ้อน");
  await dialog.getByLabel(/ความสูงต่ำสุด/).fill("130");
  await dialog.getByLabel(/ความสูงสูงสุด/).fill("150");
  await dialog.getByRole("button", { name: "บันทึก" }).click();
  await expect(dialog).toBeHidden();
  await expect(
    guests.getByRole("row", { name: new RegExp(`ซ้อน ${RUN}`) }),
  ).toContainText("130–150 ซม.");
});

test("pricing: the calculator applies VAT-inclusive prices, 10% service charge and baht rounding", async () => {
  await openFromNav(page, "คำนวณราคา", "คำนวณราคา");

  const optionValue = await page
    .locator("#q-package option", { hasText: PACKAGE })
    .getAttribute("value");
  // (by id: the packages page keeps a region with the same accessible name in the page cache)
  await page.locator("#q-package").selectOption(optionValue!);
  await page.getByLabel("ผู้ใหญ่", { exact: true }).fill("2");
  await page.getByLabel(/^เด็ก 100–130/).fill("1");
  await page.getByLabel(new RegExp(`^${EXTRA}`)).fill("2");
  await page.getByRole("button", { name: "คำนวณ" }).click();

  // 2 x 299 + 1 x 149.50 + 2 x 65 = 877.50; service 10% = 87.75; 965.25 rounds to 965.
  const bill = page.getByRole("region", { name: "ผลการคำนวณ" });
  await expect(bill.getByRole("row", { name: /ผู้ใหญ่/ })).toContainText(
    "฿598.00",
  );
  await expect(bill.getByRole("row", { name: /เด็ก 100–130/ })).toContainText(
    "฿149.50",
  );
  await expect(
    bill.getByRole("row", { name: new RegExp(EXTRA) }),
  ).toContainText("฿130.00");
  await expect(bill).toContainText("฿877.50");
  await expect(bill.getByText("ค่าบริการ 10%")).toBeVisible();
  await expect(bill).toContainText("฿87.75");
  await expect(bill.getByText("ปัดเศษ")).toBeVisible();
  await expect(bill.getByText("ยอดสุทธิ")).toBeVisible();
  await expect(bill).toContainText("฿965.00");
  await expect(bill).toContainText("รวม VAT 7% แล้ว");

  // Without any guest the form explains the problem and sends nothing.
  await page.getByLabel("ผู้ใหญ่", { exact: true }).fill("0");
  await page.getByLabel(/^เด็ก 100–130/).fill("0");
  await page.getByRole("button", { name: "คำนวณ" }).click();
  await expect(pageAlert(page)).toContainText("อย่างน้อย 1 คน");
});

test("the audit log recorded the changes made above", async () => {
  await openFromNav(page, "บันทึกการใช้งาน", "บันทึกการใช้งาน");
  for (const action of [
    "user.create",
    "settings.restaurant.update",
    "table.create",
    "menu.item.create",
    "menu.item.image.set",
    "package.create",
    "package.items.set",
    "guest_type.create",
  ]) {
    await page.getByLabel("กรองตามการกระทำ").fill(action);
    await expect(
      page.getByRole("cell", { name: action, exact: true }).first(),
    ).toBeVisible();
  }
  // Secrets never appear in the audit log.
  await page.getByLabel("กรองตามการกระทำ").fill("user.create");
  await expect(page.getByText(CASHIER_PASSWORD)).toHaveCount(0);
});

test("the owner signs out and the admin area is closed again", async () => {
  await page.getByRole("button", { name: "ออกจากระบบ" }).click();
  await expect(page).toHaveURL(/\/login/);
  await page.goto("/admin/menu");
  await expect(page).toHaveURL(/\/login\?next=/);
});

test("a cashier sees only what the role allows", async ({ browser }) => {
  const cashier = await browser.newPage();
  await login(cashier, CASHIER, CASHIER_PASSWORD);
  await expect(cashier).toHaveURL(/\/admin/);

  const nav = cashier.getByRole("navigation", { name: "เมนูหลัก" });
  for (const allowed of [
    "โต๊ะ (POS)",
    "เมนูอาหาร",
    "แพ็กเกจ",
    "คำนวณราคา",
    "โต๊ะและโซน",
  ]) {
    await expect(nav.getByRole("link", { name: allowed })).toBeVisible();
  }
  for (const hidden of ["ผู้ใช้งาน", "ตั้งค่าร้าน", "บันทึกการใช้งาน"]) {
    await expect(nav.getByRole("link", { name: hidden })).toHaveCount(0);
  }

  // Read-only: no management buttons on the tables page.
  await nav.getByRole("link", { name: "โต๊ะและโซน" }).click();
  await expect(
    cashier.getByRole("heading", { name: "โต๊ะและโซน", level: 1 }),
  ).toBeVisible();
  await expect(cashier.getByRole("button", { name: "เพิ่มโต๊ะ" })).toHaveCount(0);

  // Typing the URL of a page they cannot use shows a refusal; the API refuses too.
  await cashier.goto("/admin/users");
  await expect(pageAlert(cashier)).toContainText("ไม่มีสิทธิ์");
  const status = await cashier.evaluate(async () => {
    const res = await fetch("/api/v1/admin/users");
    return res.status;
  });
  expect(status).toBe(401); // no bearer token from a bare fetch; the UI's own calls are covered above

  // The cashier can calculate prices.
  await cashier
    .getByRole("navigation", { name: "เมนูหลัก" })
    .getByRole("link", { name: "คำนวณราคา" })
    .click();
  await expect(
    cashier.getByRole("heading", { name: "คำนวณราคา", level: 1 }),
  ).toBeVisible();

  await cashier.getByRole("button", { name: "ออกจากระบบ" }).click();
  await expect(cashier).toHaveURL(/\/login/);
  await cashier.close();
});
