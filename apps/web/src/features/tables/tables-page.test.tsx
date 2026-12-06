import { render, screen, within } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { api } from "@/lib/api-client";

import { TablesPage } from "./tables-page";

let permissions: string[] = [];
vi.mock("@/features/auth/auth-provider", () => ({
  useAuth: () => ({ can: (p: string) => permissions.includes(p) }),
}));
vi.mock("@/lib/api-client", () => ({
  api: { GET: vi.fn(), POST: vi.fn(), PATCH: vi.fn(), DELETE: vi.fn() },
}));
const get = vi.mocked(api.GET);

const stamp = { created_at: "2026-12-06T00:00:00Z", updated_at: "2026-12-06T00:00:00Z" };
const zones = [{ id: "z1", name: "ด้านใน", sort_order: 0, is_active: true, ...stamp }];
const tables = [
  { id: "t1", zone_id: "z1", code: "A1", seats: 4, sort_order: 0, is_active: true, ...stamp },
  { id: "t2", zone_id: null, code: "B9", seats: 2, sort_order: 1, is_active: false, ...stamp },
];

beforeEach(() => {
  get.mockReset();
  get.mockImplementation((async (path: string) => ({
    data: { success: true, data: path === "/admin/zones" ? zones : tables },
  })) as never);
});

describe("TablesPage", () => {
  it("groups tables by zone and shows tables without a zone separately", async () => {
    permissions = ["tables.read"];
    render(<TablesPage />);
    const inside = await screen.findByRole("region", { name: "ด้านใน" });
    expect(within(inside).getByText("A1")).toBeInTheDocument();
    const loose = screen.getByRole("region", { name: "ไม่ระบุโซน" });
    expect(within(loose).getByText("B9")).toBeInTheDocument();
    expect(within(loose).getByText("ปิดใช้งาน")).toBeInTheDocument();
  });

  it("hides management buttons without tables.write", async () => {
    permissions = ["tables.read"];
    render(<TablesPage />);
    await screen.findByText("A1");
    expect(screen.queryByRole("button", { name: "เพิ่มโต๊ะ" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "ลบ" })).not.toBeInTheDocument();
  });

  it("shows management buttons with tables.write", async () => {
    permissions = ["tables.read", "tables.write"];
    render(<TablesPage />);
    await screen.findByText("A1");
    expect(screen.getByRole("button", { name: "เพิ่มโต๊ะ" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "เพิ่มโซน" })).toBeInTheDocument();
  });

  it("refuses to render without tables.read", () => {
    permissions = [];
    render(<TablesPage />);
    expect(screen.getByRole("alert")).toHaveTextContent("ไม่มีสิทธิ์");
    expect(get).not.toHaveBeenCalled();
  });
});
