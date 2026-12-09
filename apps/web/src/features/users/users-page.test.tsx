import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { api } from "@/lib/api-client";

import { UsersPage } from "./users-page";

let permissions: string[] = [];
let myRole = "owner";
vi.mock("@/features/auth/auth-provider", () => ({
  useAuth: () => ({
    user: { id: "me", role: { code: myRole }, branch: { id: "b1", name: "สาขาสยาม" } },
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
    branches: [{ id: "b1", name: "สาขาสยาม" }],
  },
  {
    id: "u2",
    username: "nok",
    display_name: "Nok",
    role: role("cashier"),
    is_active: false,
    created_at: "2026-12-06T00:00:00Z",
    branches: [
      { id: "b2", name: "สาขาอารีย์" },
      { id: "b1", name: "สาขาสยาม" },
    ],
  },
];

beforeEach(() => {
  get.mockReset();
  get.mockImplementation((async (path: string) => {
    if (path === "/admin/users")
      return { data: { success: true, data: users, meta: { total: 2, limit: 20, offset: 0 } } };
    if (path === "/admin/branches")
      return {
        data: {
          success: true,
          data: [
            { id: "b1", name: "สาขาสยาม", created_at: "2026-12-01T00:00:00Z" },
            { id: "b2", name: "สาขาอารีย์", created_at: "2026-12-02T00:00:00Z" },
          ],
        },
      };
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

  it("shows the temporary password once after a reset", async () => {
    permissions = ["users.read", "users.write", "roles.read"];
    myRole = "owner";
    vi.mocked(api.POST).mockResolvedValue({
      data: { success: true, data: { temporary_password: "Tmp-pass-1234" } },
    } as never);
    render(<UsersPage />);
    await userEvent.click(await screen.findByRole("button", { name: "รีเซ็ตรหัสผ่าน" }));
    expect(screen.queryByLabelText(/รหัสผ่านใหม่/)).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "สร้างรหัสผ่านชั่วคราว" }));
    expect(await screen.findByDisplayValue("Tmp-pass-1234")).toBeInTheDocument();
    expect(screen.getByText("ให้ผู้ใช้เปลี่ยนรหัสผ่านทันทีหลังเข้าสู่ระบบ")).toBeInTheDocument();
  });

  it("shows each user's branches, owner and admin as every branch", async () => {
    permissions = ["users.read"];
    render(<UsersPage />);
    expect(await screen.findByText("สาขาอารีย์, สาขาสยาม")).toBeInTheDocument();
    expect(screen.getByText("ทุกสาขา")).toBeInTheDocument();
  });

  it("sends the chosen branches, first checked is home, when creating a user", async () => {
    permissions = ["users.read", "users.write", "roles.read", "branches.write"];
    myRole = "owner";
    vi.mocked(api.POST).mockResolvedValue({ data: { success: true, data: users[1] } } as never);
    render(<UsersPage />);
    await userEvent.click(await screen.findByRole("button", { name: "เพิ่มผู้ใช้" }));
    await userEvent.type(screen.getByLabelText("ชื่อผู้ใช้"), "somchai");
    await userEvent.type(screen.getByLabelText("ชื่อที่แสดง"), "Somchai");
    await userEvent.type(screen.getByLabelText(/รหัสผ่านเริ่มต้น/), "long-enough-pw");
    await userEvent.click(await screen.findByLabelText("สาขาอารีย์"));
    await userEvent.click(screen.getByRole("button", { name: "สร้างผู้ใช้" }));
    expect(api.POST).toHaveBeenCalledWith(
      "/admin/users",
      expect.objectContaining({ body: expect.objectContaining({ branch_ids: ["b1", "b2"] }) }),
    );
  });

  it("keeps the home branch first when another branch is added", async () => {
    permissions = ["users.read", "users.write", "roles.read", "branches.write"];
    myRole = "owner";
    const base = get.getMockImplementation()!;
    get.mockImplementation((async (path: string) => {
      if (path === "/admin/users")
        return {
          data: {
            success: true,
            data: [{ ...users[1], is_active: true, branches: [{ id: "b2", name: "สาขาอารีย์" }] }],
            meta: { total: 1, limit: 20, offset: 0 },
          },
        };
      return (base as unknown as (p: string) => unknown)(path);
    }) as never);
    vi.mocked(api.PATCH).mockResolvedValue({ data: { success: true, data: users[1] } } as never);
    render(<UsersPage />);
    await userEvent.click(await screen.findByRole("button", { name: "แก้ไข" }));
    await userEvent.click(await screen.findByLabelText("สาขาสยาม"));
    await userEvent.click(screen.getByRole("button", { name: "บันทึก" }));
    expect(api.PATCH).toHaveBeenCalledWith(
      "/admin/users/{id}",
      expect.objectContaining({ body: { branch_ids: ["b2", "b1"] } }),
    );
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
