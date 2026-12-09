import { expect, test } from "@playwright/test";

import { login, OwnerApi, RUN } from "./helpers";

// Named to sort last: the login endpoint is rate limited, so this suite keeps its sign-ins to a minimum.
const USER = `br${RUN}`;
const PASSWORD = `pw-${RUN}-branch-1`;
const HOME_TABLE = `H${RUN}`;
const SECOND_TABLE = `S${RUN}`;
const SECOND_BRANCH = `สาขา ${RUN}`;

test("a user with two branches picks one, sees only its tables and can switch back", async ({
  browser,
}) => {
  const owner = await OwnerApi.login();
  const me = (await owner.get("/auth/me")) as { branch: { id: string } };
  const home = me.branch.id;
  const second = (await owner.post("/admin/branches", { name: SECOND_BRANCH })) as { id: string };
  await owner.post("/admin/users", {
    username: USER,
    display_name: `หลายสาขา ${RUN}`,
    password: PASSWORD,
    role_id: await owner.roleId("cashier"),
    branch_ids: [home, second.id],
  });
  await owner.post("/admin/tables", { code: HOME_TABLE, seats: 4 });
  await owner.selectBranch(second.id);
  await owner.post("/admin/tables", { code: SECOND_TABLE, seats: 4 });
  await owner.dispose();

  const page = await browser.newPage();
  await login(page, USER, PASSWORD);
  await expect(page.getByRole("heading", { name: "เลือกสาขา" })).toBeVisible();
  await page.getByRole("button", { name: SECOND_BRANCH }).click();

  // After the choice the board shows only the second branch's table.
  await expect(page.getByText(SECOND_TABLE, { exact: true })).toBeVisible();
  await expect(page.getByText(HOME_TABLE, { exact: true })).toHaveCount(0);
  await expect(page.getByLabel("สาขา")).toHaveValue(second.id);

  // The choice survives a reload, and switching back shows the home branch's table.
  await page.reload();
  await expect(page.getByText(SECOND_TABLE, { exact: true })).toBeVisible();
  await page.getByLabel("สาขา").selectOption(home);
  await expect(page.getByText(HOME_TABLE, { exact: true })).toBeVisible();
  await expect(page.getByText(SECOND_TABLE, { exact: true })).toHaveCount(0);
  await page.close();
});
