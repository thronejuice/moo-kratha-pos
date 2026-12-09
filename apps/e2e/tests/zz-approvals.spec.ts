import { expect, type Page, test } from "@playwright/test";

import { login, OwnerApi, RUN } from "./helpers";

// Named to sort last: the login endpoint is rate limited, so this suite keeps its sign-ins to a minimum (two).
const STAFF = `ap${RUN}`;
const MANAGER = `am${RUN}`;
const PASSWORD = `pw-${RUN}-approve-1`;
const TABLE = `A${RUN}`;

// The earlier suites may have used up this minute's sign-ins; wait for the limit to pass instead of failing.
async function patientLogin(page: Page, username: string) {
  for (let attempt = 0; attempt < 6; attempt++) {
    await login(page, username, PASSWORD);
    const limited = page.getByText("ลองบ่อยเกินไป");
    const loggedOut = page.getByRole("button", { name: "เข้าสู่ระบบ" });
    await expect(limited.or(loggedOut.and(page.locator(":disabled"))).or(page.locator("main h1, nav"))).toBeVisible({ timeout: 15_000 });
    if (!(await limited.isVisible())) return;
    await page.waitForTimeout(12_000);
  }
}

test("staff ask for more time, a manager approves it, the table gets the time", async ({
  browser,
}) => {
  test.setTimeout(180_000);
  const owner = await OwnerApi.login();
  const adult = (await owner.post("/admin/guest-types", {
    name: `ผู้ใหญ่อนุมัติ ${RUN}`,
    price_percent: 100,
  })) as { id: string };
  const pkg = (await owner.post("/admin/packages", {
    name: `แพ็กเกจอนุมัติ ${RUN}`,
    price: 299,
    duration_minutes: 90,
    warning_offsets_minutes: [30, 10, 5],
  })) as { id: string };
  const table = (await owner.post("/admin/tables", { code: TABLE, seats: 4 })) as { id: string };
  for (const [username, role] of [
    [STAFF, "staff"],
    [MANAGER, "manager"],
  ] as const) {
    await owner.post("/admin/users", {
      username,
      display_name: `${role} ${RUN}`,
      password: PASSWORD,
      role_id: await owner.roleId(role),
    });
  }
  await owner.post(`/pos/tables/${table.id}/open`, {
    package_id: pkg.id,
    guests: [{ guest_type_id: adult.id, count: 2 }],
  });
  await owner.dispose();

  const staff = await browser.newPage();
  await patientLogin(staff, STAFF);
  await staff.getByRole("button", { name: new RegExp(`โต๊ะ ${TABLE}`) }).click();
  await staff.getByRole("button", { name: "ขออนุมัติต่อเวลา" }).click();
  const ask = staff.getByRole("dialog").last();
  await ask.getByLabel("เหตุผล").fill("ครัวช้า");
  await ask.getByRole("button", { name: "ส่งคำขอ" }).click();
  await expect(ask.getByRole("status")).toHaveText("ส่งคำขอแล้ว รอผู้จัดการอนุมัติ");

  const manager = await browser.newPage();
  await patientLogin(manager, MANAGER);
  await manager.getByRole("link", { name: "รออนุมัติ" }).click();
  await expect(manager.getByText("ขอต่อเวลา 30 นาที")).toBeVisible();
  await manager.getByRole("button", { name: `อนุมัติ โต๊ะ ${TABLE}` }).click();
  await expect(manager.getByText("ไม่มีคำขอที่รออนุมัติ")).toBeVisible();

  // The staff member's table now shows the extra half hour.
  await staff.reload();
  await staff.getByRole("button", { name: new RegExp(`โต๊ะ ${TABLE}`) }).click();
  const dialog = staff.getByRole("dialog");
  await expect(dialog.getByText("30 นาที", { exact: true })).toBeVisible();
  await staff.close();
  await manager.close();
});
