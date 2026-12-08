import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { api } from "@/lib/api-client";

import { OrderForm } from "./order-form";
import { OrderPanel } from "./order-panel";

vi.mock("@/lib/api-client", () => ({
  api: { GET: vi.fn(), POST: vi.fn(), PATCH: vi.fn() },
}));
const get = vi.mocked(api.GET);
const post = vi.mocked(api.POST);
const patch = vi.mocked(api.PATCH);

const stamp = { created_at: "2026-12-06T00:00:00Z", updated_at: "2026-12-06T00:00:00Z" };
const item = (over: object) => ({
  id: "i1",
  order_id: "o1",
  menu_item_id: "m1",
  name: "เบียร์",
  pricing_type: "extra",
  unit_price: 65,
  quantity: 2,
  line_total: 130,
  note: "",
  status: "pending",
  cancel_reason: null,
  cancelled_by: null,
  ...stamp,
  ...over,
});
const orders = [
  {
    id: "o1",
    session_id: "s1",
    order_number: "O-20261206-0001",
    source: "pos",
    status: "pending",
    note: "",
    created_by: null,
    ...stamp,
    items: [
      item({}),
      item({
        id: "i2",
        name: "หมูสไลซ์",
        pricing_type: "included",
        unit_price: 0,
        line_total: 0,
        status: "preparing",
      }),
    ],
  },
];
const bill = {
  session_id: "s1",
  subtotal: 877.5,
  service_charge_rate: 0,
  service_charge: 0,
  rounding_mode: "none",
  rounding_adjustment: 0,
  total: 877.5,
  vat_rate: 7,
  vat_included: 57.41,
  lines: [
    { kind: "package", description: "Standard — ผู้ใหญ่", unit_price: 299, quantity: 2, amount: 598 },
  ],
};

beforeEach(() => {
  get.mockReset();
  post.mockReset();
  patch.mockReset();
  get.mockImplementation((async (path: string) => {
    if (path === "/pos/sessions/{id}/orders") return { data: { success: true, data: orders } };
    if (path === "/pos/sessions/{id}/bill") return { data: { success: true, data: bill } };
    if (path === "/admin/menu-categories")
      return {
        data: {
          success: true,
          data: [{ id: "c1", name: "ของทานเล่น", is_active: true, sort_order: 0, ...stamp }],
        },
      };
    if (path === "/admin/menu-items")
      return {
        data: {
          success: true,
          data: [
            {
              id: "m1",
              category_id: "c1",
              name: "เบียร์",
              pricing_type: "extra",
              price: 65,
              is_active: true,
            },
            {
              id: "m2",
              category_id: "c1",
              name: "หมูสไลซ์",
              pricing_type: "included",
              price: 0,
              is_active: true,
            },
            {
              id: "m3",
              category_id: "c1",
              name: "กุ้ง",
              pricing_type: "included",
              price: 0,
              is_active: true,
            },
          ],
        },
      };
    return { error: {} };
  }) as never);
});

function panel(over: Partial<React.ComponentProps<typeof OrderPanel>> = {}) {
  return render(
    <OrderPanel
      sessionId="s1"
      canWrite
      canCancelStarted={false}
      open
      refreshKey={0}
      onChanged={() => {}}
      {...over}
    />,
  );
}

describe("OrderPanel", () => {
  it("lists items with their status and shows the running bill", async () => {
    panel();
    expect(await screen.findByText("O-20261206-0001")).toBeInTheDocument();
    expect(screen.getByText(/เบียร์ × 2/)).toBeInTheDocument();
    expect(screen.getByText("รอทำ")).toBeInTheDocument();
    expect(screen.getByText("กำลังทำ")).toBeInTheDocument();
    expect((await screen.findByTestId("bill-total")).textContent).toBe("877.50");
  });

  it("advances an item to the next status", async () => {
    patch.mockResolvedValue({ data: {} } as never);
    const user = userEvent.setup();
    panel();
    await user.click(await screen.findByRole("button", { name: "เริ่มทำ เบียร์" }));
    expect(patch).toHaveBeenCalledWith("/pos/order-items/{id}/status", {
      params: { path: { id: "i1" } },
      body: { status: "preparing" },
    });
  });

  it("cancels a pending item at once but hides cancel for started items without orders.cancel", async () => {
    post.mockResolvedValue({ data: {} } as never);
    const user = userEvent.setup();
    panel();
    await user.click(await screen.findByRole("button", { name: "ยกเลิก เบียร์" }));
    expect(post).toHaveBeenCalledWith("/pos/order-items/{id}/cancel", {
      params: { path: { id: "i1" } },
      body: {},
    });
    expect(screen.queryByRole("button", { name: "ยกเลิก หมูสไลซ์" })).not.toBeInTheDocument();
  });

  it("asks for a reason before cancelling a started item", async () => {
    post.mockResolvedValue({ data: {} } as never);
    const user = userEvent.setup();
    panel({ canCancelStarted: true });
    await user.click(await screen.findByRole("button", { name: "ยกเลิก หมูสไลซ์" }));
    const confirm = screen.getByRole("button", { name: "ยืนยัน" });
    expect(confirm).toBeDisabled();
    await user.type(screen.getByLabelText("เหตุผลที่ยกเลิก"), "ลูกค้าเปลี่ยนใจ");
    await user.click(confirm);
    expect(post).toHaveBeenCalledWith("/pos/order-items/{id}/cancel", {
      params: { path: { id: "i2" } },
      body: { reason: "ลูกค้าเปลี่ยนใจ" },
    });
  });

  it("hides every action for a user who cannot order", async () => {
    panel({ canWrite: false });
    await screen.findByText("O-20261206-0001");
    expect(screen.queryByRole("button")).not.toBeInTheDocument();
  });
});

describe("OrderForm", () => {
  const form = () =>
    render(
      <OrderForm
        sessionId="s1"
        packageItemIds={new Set(["m2"])}
        onDone={vi.fn()}
        onBack={vi.fn()}
      />,
    );

  it("offers extra items and the package's included items only", async () => {
    form();
    expect(await screen.findByText("หมูสไลซ์")).toBeInTheDocument();
    expect(screen.getByText(/เบียร์/)).toBeInTheDocument();
    expect(screen.queryByText("กุ้ง")).not.toBeInTheDocument();
  });

  it("submits the chosen quantities", async () => {
    post.mockResolvedValue({ data: { success: true } } as never);
    const user = userEvent.setup();
    form();
    await user.click(await screen.findByRole("button", { name: "เพิ่ม เบียร์" }));
    await user.click(screen.getByRole("button", { name: "เพิ่ม เบียร์" }));
    await user.click(screen.getByRole("button", { name: "เพิ่ม หมูสไลซ์" }));
    await user.click(screen.getByRole("button", { name: "ส่งออเดอร์" }));
    expect(post).toHaveBeenCalledWith("/pos/sessions/{id}/orders", {
      params: { path: { id: "s1" }, header: { "Idempotency-Key": expect.any(String) } },
      body: {
        note: undefined,
        items: [
          { menu_item_id: "m1", quantity: 2 },
          { menu_item_id: "m2", quantity: 1 },
        ],
      },
    });
  });

  it("sends the same key again after a lost answer", async () => {
    post.mockReset();
    post.mockRejectedValueOnce(new Error("offline"));
    post.mockResolvedValue({ data: { success: true } } as never);
    const user = userEvent.setup();
    form();
    await user.click(await screen.findByRole("button", { name: "เพิ่ม เบียร์" }));
    await user.click(screen.getByRole("button", { name: "ส่งออเดอร์" }));
    expect(screen.getByRole("alert")).toHaveTextContent("ระบบจะไม่สั่งซ้ำ");
    await user.click(screen.getByRole("button", { name: "ส่งออเดอร์" }));
    const keys = post.mock.calls.map(
      (c) =>
        (c as unknown as [string, { params: { header: Record<string, string> } }])[1].params.header[
          "Idempotency-Key"
        ],
    );
    expect(keys).toHaveLength(2);
    expect(keys[0]).toBe(keys[1]);
  });

  it("keeps the send button disabled until something is chosen", async () => {
    form();
    await screen.findByText("หมูสไลซ์");
    expect(screen.getByRole("button", { name: "ส่งออเดอร์" })).toBeDisabled();
  });
});
