import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { api } from "@/lib/api-client";

import { heightLabel, PackagesPage } from "./packages-page";
import { PricingPage } from "./pricing-page";

let permissions: string[] = [];
vi.mock("@/features/auth/auth-provider", () => ({
  useAuth: () => ({ can: (p: string) => permissions.includes(p) }),
}));
vi.mock("@/lib/api-client", () => ({
  api: { GET: vi.fn(), POST: vi.fn(), PATCH: vi.fn(), PUT: vi.fn(), DELETE: vi.fn() },
}));
const get = vi.mocked(api.GET);
const post = vi.mocked(api.POST);

const stamp = { created_at: "2026-12-06T00:00:00Z", updated_at: "2026-12-06T00:00:00Z" };
const packages = [
  {
    id: "p1",
    name: "Standard",
    description: "",
    price: 299,
    duration_minutes: 90,
    warning_offsets_minutes: [15, 5],
    sort_order: 1,
    is_active: true,
    item_ids: ["i1", "i2"],
    ...stamp,
  },
];
const guestTypes = [
  {
    id: "g1",
    name: "ผู้ใหญ่",
    price_percent: 100,
    min_height_cm: null,
    max_height_cm: null,
    sort_order: 1,
    is_active: true,
    ...stamp,
  },
  {
    id: "g2",
    name: "เด็ก",
    price_percent: 50,
    min_height_cm: 100,
    max_height_cm: 130,
    sort_order: 2,
    is_active: true,
    ...stamp,
  },
  {
    id: "g3",
    name: "เด็กเล็ก",
    price_percent: 0,
    min_height_cm: null,
    max_height_cm: 100,
    sort_order: 3,
    is_active: true,
    ...stamp,
  },
];

beforeEach(() => {
  get.mockReset();
  post.mockReset();
  get.mockImplementation((async (path: string) => {
    if (path === "/admin/packages") return { data: { success: true, data: packages } };
    if (path === "/admin/guest-types") return { data: { success: true, data: guestTypes } };
    return { data: { success: true, data: [] } };
  }) as never);
});

describe("PackagesPage", () => {
  it("lists packages and guest types with readable summaries", async () => {
    permissions = ["packages.read"];
    render(<PackagesPage />);
    const pk = await screen.findByRole("region", { name: "แพ็กเกจ" });
    // The region renders before the data arrives, so wait for a row.
    expect(await within(pk).findByText("Standard")).toBeInTheDocument();
    expect(within(pk).getByText("90 นาที")).toBeInTheDocument();
    expect(within(pk).getByText("15 นาที, 5 นาที")).toBeInTheDocument();
    expect(within(pk).getByText("2 รายการ")).toBeInTheDocument();
    const gt = screen.getByRole("region", { name: "ประเภทลูกค้า" });
    expect(within(gt).getByText("50% ของแพ็กเกจ")).toBeInTheDocument();
    expect(within(gt).getByText("ฟรี")).toBeInTheDocument();
    expect(within(gt).getByText("100–130 ซม.")).toBeInTheDocument();
  });

  it("hides editing without packages.write", async () => {
    permissions = ["packages.read"];
    render(<PackagesPage />);
    await screen.findByText("Standard");
    expect(screen.queryByRole("button", { name: "เพิ่มแพ็กเกจ" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "ลบ" })).not.toBeInTheDocument();
  });

  it("only offers the menu picker when the user can read the menu", async () => {
    permissions = ["packages.read", "packages.write"];
    const { unmount } = render(<PackagesPage />);
    await screen.findByText("Standard");
    expect(screen.queryByRole("button", { name: "เลือกเมนู" })).not.toBeInTheDocument();
    unmount();
    permissions = ["packages.read", "packages.write", "menu.read"];
    render(<PackagesPage />);
    expect(await screen.findByRole("button", { name: "เลือกเมนู" })).toBeInTheDocument();
  });

  it("does not load without packages.read", () => {
    permissions = [];
    render(<PackagesPage />);
    expect(screen.getByRole("alert")).toHaveTextContent("ไม่มีสิทธิ์");
    expect(get).not.toHaveBeenCalled();
  });
});

describe("heightLabel", () => {
  it("describes open and closed ranges", () => {
    const base = guestTypes[0];
    expect(heightLabel(base)).toBe("ทุกความสูง");
    expect(heightLabel({ ...base, min_height_cm: 130 })).toBe("ตั้งแต่ 130 ซม.");
    expect(heightLabel({ ...base, max_height_cm: 100 })).toBe("ต่ำกว่า 100 ซม.");
  });
});

describe("PricingPage", () => {
  it("requires at least one guest before calling the API", async () => {
    permissions = ["packages.read"];
    render(<PricingPage />);
    await screen.findByLabelText("ผู้ใหญ่");
    await userEvent.click(screen.getByRole("button", { name: "คำนวณ" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("อย่างน้อย 1 คน");
    expect(post).not.toHaveBeenCalled();
  });

  it("sends the counts and shows the bill", async () => {
    permissions = ["packages.read"];
    post.mockResolvedValue({
      data: {
        success: true,
        data: {
          lines: [
            {
              kind: "package",
              description: "Standard — ผู้ใหญ่",
              unit_price: 299,
              quantity: 2,
              amount: 598,
            },
          ],
          subtotal: 598,
          service_charge_rate: 10,
          service_charge: 59.8,
          rounding_mode: "baht",
          rounding_adjustment: 0.2,
          total: 658,
          vat_rate: 7,
          vat_included: 43.05,
        },
      },
    } as never);
    render(<PricingPage />);
    const adults = await screen.findByLabelText("ผู้ใหญ่");
    await userEvent.clear(adults);
    await userEvent.type(adults, "2");
    await userEvent.click(screen.getByRole("button", { name: "คำนวณ" }));
    expect(post).toHaveBeenCalledWith("/admin/pricing/quote", {
      body: { package_id: "p1", guests: [{ guest_type_id: "g1", count: 2 }], extras: [] },
    });
    const bill = await screen.findByRole("region", { name: "ผลการคำนวณ" });
    expect(within(bill).getByText("ค่าบริการ 10%")).toBeInTheDocument();
    expect(within(bill).getByText("ปัดเศษ")).toBeInTheDocument();
    expect(within(bill).getByText("ยอดสุทธิ")).toBeInTheDocument();
  });
});
