import { render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { api } from "@/lib/api-client";

import { parsePrice } from "./menu-dialogs";
import { MenuPage } from "./menu-page";

let permissions: string[] = [];
vi.mock("@/features/auth/auth-provider", () => ({
  useAuth: () => ({ can: (p: string) => permissions.includes(p) }),
}));
vi.mock("@/lib/api-client", () => ({
  api: { GET: vi.fn(), POST: vi.fn(), PATCH: vi.fn(), PUT: vi.fn(), DELETE: vi.fn() },
}));
const get = vi.mocked(api.GET);

const stamp = { created_at: "2026-12-06T00:00:00Z", updated_at: "2026-12-06T00:00:00Z" };
const categories = [
  { id: "c1", name: "เครื่องดื่ม", station: "", sort_order: 0, is_active: true, ...stamp },
];
const items = [
  {
    id: "i1",
    category_id: "c1",
    name: "น้ำเปล่า",
    description: "",
    pricing_type: "included",
    price: 0,
    image_url: null,
    sort_order: 0,
    is_active: true,
    ...stamp,
  },
  {
    id: "i2",
    category_id: "c1",
    name: "เบียร์",
    description: "",
    pricing_type: "extra",
    price: 65,
    image_url: "/api/v1/media/menu/x.jpg",
    sort_order: 1,
    is_active: false,
    ...stamp,
  },
];

beforeEach(() => {
  get.mockReset();
  get.mockImplementation((async (path: string) => ({
    data: { success: true, data: path === "/admin/menu-categories" ? categories : items },
  })) as never);
});

describe("MenuPage", () => {
  it("shows included items as part of the package and extras with a price", async () => {
    permissions = ["menu.read"];
    render(<MenuPage />);
    expect(await screen.findByText("น้ำเปล่า")).toBeInTheDocument();
    expect(screen.getByText("รวมในแพ็กเกจ")).toBeInTheDocument();
    expect(screen.getByText(/65/)).toBeInTheDocument();
    expect(screen.getByText("ปิดขาย")).toBeInTheDocument();
    expect(screen.getByAltText("เบียร์")).toHaveAttribute("src", "/api/v1/media/menu/x.jpg");
  });

  it("hides editing controls without menu.write", async () => {
    permissions = ["menu.read"];
    render(<MenuPage />);
    await screen.findByText("เบียร์");
    expect(screen.queryByRole("button", { name: "เพิ่มเมนู" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "แก้ไข" })).not.toBeInTheDocument();
  });

  it("offers editing with menu.write", async () => {
    permissions = ["menu.read", "menu.write"];
    render(<MenuPage />);
    await screen.findByText("เบียร์");
    expect(screen.getByRole("button", { name: "เพิ่มเมนู" })).toBeEnabled();
    expect(screen.getAllByRole("button", { name: "แก้ไข" })).toHaveLength(2);
  });

  it("does not load anything without menu.read", () => {
    permissions = [];
    render(<MenuPage />);
    expect(screen.getByRole("alert")).toHaveTextContent("ไม่มีสิทธิ์");
    expect(get).not.toHaveBeenCalled();
  });
});

describe("parsePrice", () => {
  it.each([
    ["65", 65],
    ["65.5", 65.5],
    ["0.25", 0.25],
  ])("accepts %s", (raw, want) => expect(parsePrice(raw)).toBe(want));

  it.each(["", "abc", "-1", "1.234", "1e3", "1,5", "12345678"])("rejects %j", (raw) =>
    expect(parsePrice(raw)).toBeNull(),
  );
});
