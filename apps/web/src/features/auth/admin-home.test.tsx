import { render } from "@testing-library/react";
import { beforeEach, expect, test, vi } from "vitest";

import { AdminHome } from "./admin-home";

const replace = vi.fn();
let permissions: string[] = [];
const router = { replace };
vi.mock("next/navigation", () => ({ useRouter: () => router }));
vi.mock("./auth-provider", () => ({
  useAuth: () => ({ status: "authenticated", can: (p: string) => permissions.includes(p) }),
}));

beforeEach(() => replace.mockReset());

test.each([
  ["floor staff", ["sessions.read", "orders.read"], "/admin/pos"],
  ["kitchen", ["orders.read", "orders.write", "menu.read"], "/kitchen"],
  ["anyone else", ["users.read"], "/admin/users"],
])("%s lands on %s", (_, granted, path) => {
  permissions = granted;
  render(<AdminHome />);
  expect(replace).toHaveBeenCalledWith(path);
});
