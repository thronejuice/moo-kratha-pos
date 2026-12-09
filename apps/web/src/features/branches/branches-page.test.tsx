import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { api } from "@/lib/api-client";

import { BranchesPage } from "./branches-page";

let permissions: string[] = [];
vi.mock("@/features/auth/auth-provider", () => ({
  useAuth: () => ({ can: (p: string) => permissions.includes(p) }),
}));
vi.mock("@/lib/api-client", () => ({ api: { GET: vi.fn(), POST: vi.fn(), PATCH: vi.fn() } }));
const get = vi.mocked(api.GET);
const post = vi.mocked(api.POST);
const patch = vi.mocked(api.PATCH);

const rows = [
  { id: "b1", name: "สาขาสยาม", created_at: "2026-12-01T00:00:00Z" },
  { id: "b2", name: "สาขาอารีย์", created_at: "2026-12-02T00:00:00Z" },
];

beforeEach(() => {
  get.mockReset();
  post.mockReset();
  patch.mockReset();
  get.mockResolvedValue({ data: { success: true, data: rows } } as never);
});

describe("BranchesPage", () => {
  it("lists branches and is read-only without branches.write", async () => {
    permissions = ["branches.read"];
    render(<BranchesPage />);
    expect(await screen.findByText("สาขาสยาม")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "เพิ่มสาขา" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "เปลี่ยนชื่อ" })).not.toBeInTheDocument();
  });

  it("adds a branch", async () => {
    permissions = ["branches.read", "branches.write"];
    post.mockResolvedValue({ data: { success: true, data: rows[0] } } as never);
    render(<BranchesPage />);
    await userEvent.click(await screen.findByRole("button", { name: "เพิ่มสาขา" }));
    await userEvent.type(screen.getByLabelText("ชื่อสาขา"), "สาขาใหม่");
    await userEvent.click(screen.getByRole("button", { name: "บันทึก" }));
    expect(post).toHaveBeenCalledWith("/admin/branches", { body: { name: "สาขาใหม่" } });
  });

  it("renames a branch", async () => {
    permissions = ["branches.read", "branches.write"];
    patch.mockResolvedValue({ data: { success: true, data: rows[1] } } as never);
    render(<BranchesPage />);
    const buttons = await screen.findAllByRole("button", { name: "เปลี่ยนชื่อ" });
    await userEvent.click(buttons[1]);
    const input = screen.getByLabelText("ชื่อสาขา");
    await userEvent.clear(input);
    await userEvent.type(input, "อารีย์ 2");
    await userEvent.click(screen.getByRole("button", { name: "บันทึก" }));
    expect(patch).toHaveBeenCalledWith("/admin/branches/{id}", {
      params: { path: { id: "b2" } },
      body: { name: "อารีย์ 2" },
    });
  });
});
