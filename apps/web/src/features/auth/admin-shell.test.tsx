import { render, screen } from "@testing-library/react";
import { beforeEach, expect, test, vi } from "vitest";

import { AdminShell } from "./admin-shell";

const replace = vi.fn();
let pathname = "/admin/users";
let mustChange = false;
vi.mock("next/navigation", () => ({ useRouter: () => ({ replace }), usePathname: () => pathname }));
vi.mock("./auth-provider", () => ({
  useAuth: () => ({
    status: "authenticated",
    user: {
      display_name: "Nok",
      role: { code: "cashier", name: "cashier" },
      must_change_password: mustChange,
    },
    can: () => true,
    logout: vi.fn(),
  }),
}));

beforeEach(() => {
  replace.mockReset();
  pathname = "/admin/users";
  mustChange = false;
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
