import { expect, test } from "@playwright/test";

import { login, OwnerApi, RUN } from "./helpers";

const USER = `pwd${RUN}`;
const FIRST = `pw-${RUN}-first-1`;
const NEXT = `pw-${RUN}-chosen-2`;

test("a reset password is temporary and must be changed before anything else", async ({
  browser,
}) => {
  const owner = await OwnerApi.login();
  const created = (await owner.post("/admin/users", {
    username: USER,
    display_name: `ทดสอบรหัส ${RUN}`,
    password: FIRST,
    role_id: await owner.roleId("cashier"),
  })) as { id: string };
  const reset = (await owner.post(
    `/admin/users/${created.id}/reset-password`,
    {},
  )) as {
    temporary_password: string;
  };
  owner.dispose();
  const temporary = reset.temporary_password;

  // The user signs in with it and is held on the account page.
  const user = await browser.newPage();
  await login(user, USER, temporary);
  await expect(user).toHaveURL(/\/admin\/account/);
  await expect(user.getByText("ต้องเปลี่ยนรหัสผ่านก่อนใช้งานต่อ")).toBeVisible();
  await expect(
    user.getByRole("navigation", { name: "เมนูหลัก" }).getByRole("link"),
  ).toHaveCount(0);
  await user.goto("/admin/users");
  await expect(user).toHaveURL(/\/admin\/account/);

  // Changing it signs the user out; the chosen password then opens the normal admin area.
  await user.getByLabel("รหัสผ่านปัจจุบัน").fill(temporary);
  await user.getByLabel(/^รหัสผ่านใหม่/).fill(NEXT);
  await user.getByLabel("ยืนยันรหัสผ่านใหม่").fill(NEXT);
  await user.getByRole("button", { name: "เปลี่ยนรหัสผ่าน" }).click();
  await expect(user).toHaveURL(/\/login\?changed=1/);
  await expect(user.getByText("เปลี่ยนรหัสผ่านแล้ว")).toBeVisible();
  await login(user, USER, NEXT);
  await expect(user).toHaveURL(/\/admin\/pos/);
  await expect(user.getByText("ต้องเปลี่ยนรหัสผ่านก่อนใช้งานต่อ")).toHaveCount(0);
  await user.close();
});
