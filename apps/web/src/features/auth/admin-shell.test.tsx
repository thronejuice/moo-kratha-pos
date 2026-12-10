import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, expect, test, vi } from "vitest";

import { AdminShell } from "./admin-shell";

const replace = vi.fn();
let pathname = "/admin/users";
let mustChange = false;
let branches = [{ id: "b1", name: "สาขาสยาม" }];
vi.mock("next/navigation", () => ({ useRouter: () => ({ replace }), usePathname: () => pathname }));
vi.mock("./auth-provider", () => ({
  useAuth: () => ({
    status: "authenticated",
    user: {
      display_name: "Nok",
      role: { code: "cashier", name: "cashier" },
      must_change_password: mustChange,
      branch: branches[0],
      branches,
    },
    can: () => true,
    logout: vi.fn(),
  }),
}));

beforeEach(() => {
  replace.mockReset();
  pathname = "/admin/users";
  mustChange = false;
  branches = [{ id: "b1", name: "สาขาสยาม" }];
  sessionStorage.clear();
});

test("a user who must change the password is sent to the account page with no navigation", () => {
  mustChange = true;
  render(<AdminShell>page</AdminShell>);
  expect(replace).toHaveBeenCalledWith("/admin/account");
  expect(screen.getByText("ต้องเปลี่ยนรหัสผ่านก่อนใช้งานต่อ")).toBeInTheDocument();
  expect(screen.queryByRole("link", { name: "ผู้ใช้งาน" })).not.toBeInTheDocument();
  expect(screen.queryByText("page")).not.toBeInTheDocument();
});

test("the account page itself is shown to that user", () => {
  mustChange = true;
  pathname = "/admin/account";
  render(<AdminShell>page</AdminShell>);
  expect(replace).not.toHaveBeenCalled();
  expect(screen.getByText("page")).toBeInTheDocument();
});

test("others keep the normal navigation", () => {
  render(<AdminShell>page</AdminShell>);
  expect(replace).not.toHaveBeenCalled();
  expect(screen.getByRole("link", { name: "ผู้ใช้งาน" })).toBeInTheDocument();
});

test("the menu is grouped and phones get bottom tabs with a more button", async () => {
  render(<AdminShell>page</AdminShell>);
  const main = screen.getByRole("navigation", { name: "เมนูหลัก" });
  expect(within(main).getByText("จัดการร้าน")).toBeInTheDocument();
  const tabs = screen.getByRole("navigation", { name: "เมนูลัด" });
  expect(within(tabs).getByRole("link", { name: "โต๊ะ" })).toHaveAttribute("href", "/admin/pos");
  const more = within(tabs).getByRole("button", { name: "เพิ่มเติม" });
  expect(more).toHaveAttribute("aria-expanded", "false");
  await userEvent.click(more);
  expect(more).toHaveAttribute("aria-expanded", "true");
  await userEvent.click(screen.getByRole("button", { name: "ปิดเมนู" }));
  expect(more).toHaveAttribute("aria-expanded", "false");
});

test("no bottom tabs while the password must be changed", () => {
  mustChange = true;
  render(<AdminShell>page</AdminShell>);
  expect(screen.queryByRole("link", { name: "โต๊ะ" })).not.toBeInTheDocument();
});

const two = [
  { id: "b1", name: "สาขาสยาม" },
  { id: "b2", name: "สาขาอารีย์" },
];

test("a user with several branches picks one first, once per browser session", () => {
  branches = two;
  render(<AdminShell>page</AdminShell>);
  expect(screen.getByRole("button", { name: "สาขาอารีย์" })).toBeInTheDocument();
  expect(screen.queryByText("page")).not.toBeInTheDocument();
});

test("after choosing, the page shows with a branch switcher", () => {
  branches = two;
  sessionStorage.setItem("mkp-branch-chosen", "1");
  render(<AdminShell>page</AdminShell>);
  expect(screen.getByText("page")).toBeInTheDocument();
  expect(screen.getByLabelText("สาขา")).toHaveValue("b1");
});

test("a user with one branch sees no picker and no switcher", () => {
  render(<AdminShell>page</AdminShell>);
  expect(screen.getByText("page")).toBeInTheDocument();
  expect(screen.queryByLabelText("สาขา")).not.toBeInTheDocument();
});
