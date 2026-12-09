import { render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { api } from "@/lib/api-client";

import { UsersPage } from "./users-page";

let permissions: string[] = [];
let myRole = "owner";
vi.mock("@/features/auth/auth-provider", () => ({
  useAuth: () => ({
    user: { id: "me", role: { code: myRole } },
    can: (p: string) => permissions.includes(p),
  }),
}));
vi.mock("@/lib/api-client", () => ({ api: { GET: vi.fn(), POST: vi.fn(), PATCH: vi.fn() } }));
const get = vi.mocked(api.GET);

const role = (code: string) => ({ id: `id-${code}`, code, name: code });
const users = [
  {
    id: "me",
    username: "boss",
    display_name: "Boss",
    role: role("owner"),
    is_active: true,
    created_at: "2026-12-06T00:00:00Z",
  },
  {
    id: "u2",
    username: "nok",
    display_name: "Nok",
    role: role("cashier"),
    is_active: false,
    created_at: "2026-12-06T00:00:00Z",
  },
];

beforeEach(() => {
  get.mockReset();
  get.mockImplementation((async (path: string) => {
    if (path === "/admin/users")
      return { data: { success: true, data: users, meta: { total: 2, limit: 20, offset: 0 } } };
    return {
      data: {
        success: true,
        data: ["owner", "admin", "manager", "cashier", "staff", "kitchen"].map(role),
      },
    };
  }) as never);
});

describe("UsersPage", () => {
  it("lists users and offers management to someone with users.write", async () => {
    permissions = ["users.read", "users.write", "roles.read"];
    myRole = "owner";
    render(<UsersPage />);
    expect(await screen.findByText("nok")).toBeInTheDocument();
    expect(screen.getByText("ปิดใช้งาน")).toBeInTheDocument();
    expect(await screen.findByRole("button", { name: "เพิ่มผู้ใช้" })).toBeInTheDocument();
    // Cannot reset your own password here, but can for others.
    expect(screen.getAllByRole("button", { name: "รีเซ็ตรหัสผ่าน" })).toHaveLength(1);
  });

  it("is read-only without users.write", async () => {
    permissions = ["users.read"];
    render(<UsersPage />);
    expect(await screen.findByText("nok")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "เพิ่มผู้ใช้" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "แก้ไข" })).not.toBeInTheDocument();
  });

  it("hides owner-level actions from an admin", async () => {
    permissions = ["users.read", "users.write", "roles.read"];
    myRole = "admin";
    render(<UsersPage />);
    expect(await screen.findByText("nok")).toBeInTheDocument();
    await screen.findByRole("button", { name: "เพิ่มผู้ใช้" });
    // Only the cashier row is manageable; the owner row has no buttons.
    expect(screen.getAllByRole("button", { name: "แก้ไข" })).toHaveLength(1);
  });

  it("shows a permission message and does not call the API without users.read", () => {
    permissions = [];
    render(<UsersPage />);
    expect(screen.getByRole("alert")).toHaveTextContent("ไม่มีสิทธิ์");
    expect(get).not.toHaveBeenCalled();
  });
});
