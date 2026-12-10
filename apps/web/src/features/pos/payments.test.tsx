import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { api } from "@/lib/api-client";

import { PaymentPanel } from "./payment-panel";
import { ReceiptView } from "./receipt-page";

let permissions: string[] = [];
vi.mock("@/features/auth/auth-provider", () => ({
  useAuth: () => ({ can: (p: string) => permissions.includes(p) }),
}));
vi.mock("@/lib/api-client", () => ({
  api: { GET: vi.fn(), POST: vi.fn(), PUT: vi.fn(), DELETE: vi.fn() },
}));
const get = vi.mocked(api.GET);
const post = vi.mocked(api.POST);
const put = vi.mocked(api.PUT);

const stamp = { created_at: "2026-12-06T00:00:00Z", updated_at: "2026-12-06T00:00:00Z" };
let bill: Record<string, unknown>;
let payments: Record<string, unknown>[];

function makeBill(over: object = {}) {
  return {
    session_id: "s1",
    lines: [],
    subtotal: 877.5,
    discount: 0,
    service_charge_rate: 0,
    service_charge: 0,
    rounding_mode: "none",
    rounding_adjustment: 0,
    total: 877.5,
    vat_rate: 7,
    vat_included: 57.41,
    discount_info: null,
    paid: 0,
    remaining: 877.5,
    ...over,
  };
}
const pay = (over: object = {}) => ({
  id: "p1",
  session_id: "s1",
  method: "transfer",
  amount: 877.5,
  received: null,
  change_amount: 0,
  reference: "",
  status: "paid",
  void_reason: null,
  voided_by: null,
  voided_at: null,
  created_by: null,
  ...stamp,
  ...over,
});

beforeEach(() => {
  get.mockReset();
  post.mockReset();
  put.mockReset();
  bill = makeBill();
  payments = [];
  get.mockImplementation((async (path: string) => {
    if (path === "/pos/sessions/{id}/bill") return { data: { success: true, data: bill } };
    if (path === "/pos/sessions/{id}/payments") return { data: { success: true, data: payments } };
    return { error: {} };
  }) as never);
  post.mockResolvedValue({ data: { success: true, data: {} } } as never);
  put.mockResolvedValue({ data: { success: true, data: {} } } as never);
});

const panel = (status: string) =>
  render(<PaymentPanel sessionId="s1" status={status} onChanged={() => {}} />);

describe("PaymentPanel", () => {
  it("renders nothing without any payment permission", () => {
    permissions = ["sessions.read"];
    const { container } = panel("active");
    expect(container).toBeEmptyDOMElement();
  });

  it("requests payment from an active session", async () => {
    permissions = ["payments.read", "payments.write"];
    const user = userEvent.setup();
    panel("active");
    await user.click(await screen.findByRole("button", { name: "เรียกเก็บเงิน" }));
    expect(post).toHaveBeenCalledWith("/pos/sessions/{id}/request-payment", {
      params: { path: { id: "s1" } },
    });
  });

  it("a cashier without the discount permission asks for approval instead", async () => {
    permissions = ["payments.read", "payments.write", "approvals.request"];
    panel("payment_pending");
    expect(await screen.findByRole("button", { name: "ขออนุมัติส่วนลด" })).toBeInTheDocument();
    expect(screen.queryByRole("form", { name: "ส่วนลด" })).not.toBeInTheDocument();
  });

  it("a manager with the discount permission sees the direct form and no request button", async () => {
    permissions = ["payments.read", "payments.write", "payments.discount"];
    panel("payment_pending");
    expect(await screen.findByRole("form", { name: "ส่วนลด" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "ขออนุมัติส่วนลด" })).not.toBeInTheDocument();
  });

  it("takes a cash payment and shows the change", async () => {
    permissions = ["payments.read", "payments.write"];
    const user = userEvent.setup();
    panel("payment_pending");
    await user.type(await screen.findByLabelText("รับเงินมา (บาท)"), "1000");
    expect(screen.getByText(/เงินทอน 122\.50/)).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: /รับชำระ 877\.50/ }));
    expect(post).toHaveBeenCalledWith("/pos/sessions/{id}/payments", {
      params: { path: { id: "s1" } },
      body: { method: "cash", received: 1000 },
    });
  });

  it("refuses cash that is short without calling the API", async () => {
    permissions = ["payments.read", "payments.write"];
    const user = userEvent.setup();
    panel("payment_pending");
    await user.type(await screen.findByLabelText("รับเงินมา (บาท)"), "500");
    await user.click(screen.getByRole("button", { name: /รับชำระ/ }));
    expect(await screen.findByText("เงินที่รับมาน้อยกว่ายอดที่ต้องชำระ")).toBeInTheDocument();
    expect(post).not.toHaveBeenCalled();
  });

  it("takes a transfer with a reference", async () => {
    permissions = ["payments.read", "payments.write"];
    const user = userEvent.setup();
    panel("payment_pending");
    await user.click(await screen.findByRole("button", { name: "โอนเงิน" }));
    await user.type(screen.getByLabelText("เลขอ้างอิง (ถ้ามี)"), "SCB-1");
    await user.click(screen.getByRole("button", { name: /รับชำระ/ }));
    expect(post).toHaveBeenCalledWith("/pos/sessions/{id}/payments", {
      params: { path: { id: "s1" } },
      body: { method: "transfer", reference: "SCB-1" },
    });
  });

  it("applies a discount only with payments.discount", async () => {
    permissions = ["payments.read", "payments.write"];
    const { unmount } = panel("payment_pending");
    await screen.findByLabelText("รับเงินมา (บาท)");
    expect(screen.queryByRole("form", { name: "ส่วนลด" })).not.toBeInTheDocument();
    unmount();

    permissions = ["payments.read", "payments.write", "payments.discount"];
    const user = userEvent.setup();
    panel("payment_pending");
    await user.type(await screen.findByLabelText("ค่าส่วนลด"), "10");
    await user.type(screen.getByLabelText("เหตุผลส่วนลด"), "วันเกิด");
    await user.click(screen.getByRole("button", { name: "ใช้ส่วนลด" }));
    expect(put).toHaveBeenCalledWith("/pos/sessions/{id}/discount", {
      params: { path: { id: "s1" } },
      body: { kind: "percent", value: 10, reason: "วันเกิด" },
    });
  });

  it("closes the table only when nothing is left to pay", async () => {
    permissions = ["payments.read", "payments.write"];
    panel("payment_pending");
    await screen.findByLabelText("รับเงินมา (บาท)");
    expect(screen.queryByRole("button", { name: "ปิดโต๊ะ" })).not.toBeInTheDocument();
  });

  it("offers close after payment, and voiding needs payments.void plus a reason", async () => {
    bill = makeBill({ paid: 877.5, remaining: 0 });
    payments = [pay()];
    permissions = ["payments.read", "payments.write", "payments.void"];
    const user = userEvent.setup();
    panel("payment_pending");
    await user.click(await screen.findByRole("button", { name: "ปิดโต๊ะ" }));
    expect(post).toHaveBeenCalledWith("/pos/sessions/{id}/close", {
      params: { path: { id: "s1" } },
    });
    expect(screen.queryByRole("button", { name: "กลับไปสั่งเพิ่ม" })).not.toBeInTheDocument(); // a payment exists

    await user.click(screen.getByRole("button", { name: /ยกเลิกการชำระ 877/ }));
    const confirm = screen.getByRole("button", { name: "ยืนยัน" });
    expect(confirm).toBeDisabled();
    await user.type(screen.getByLabelText("เหตุผลที่ยกเลิกการชำระ"), "กรอกผิด");
    await user.click(confirm);
    expect(post).toHaveBeenCalledWith("/pos/payments/{id}/void", {
      params: { path: { id: "p1" } },
      body: { reason: "กรอกผิด" },
    });
  });

  it("links to the receipt once the session is completed", async () => {
    permissions = ["payments.read"];
    panel("completed");
    expect(await screen.findByRole("link", { name: "ดูและพิมพ์ใบเสร็จ" })).toHaveAttribute(
      "href",
      "/admin/pos/receipt/s1",
    );
  });
});

describe("ReceiptView", () => {
  const receipt = {
    receipt_number: "R-20261206-0001",
    session_number: "S-20261206-0001",
    restaurant_name: "หมูกระทะ",
    branch_name: "สาขาหลัก",
    branch_address: "1 ถนนสุขุมวิท",
    branch_phone: "02-000-0000",
    table_code: "A1",
    started_at: "2026-12-06T11:00:00Z",
    closed_at: "2026-12-06T12:30:00Z",
    closed_by: "สมชาย",
    guests: [],
    payments: [pay({ method: "cash", received: 1000, change_amount: 200 })],
    bill: makeBill({
      lines: [
        {
          kind: "package",
          description: "Standard — ผู้ใหญ่",
          unit_price: 299,
          quantity: 2,
          amount: 598,
        },
      ],
      discount: 77.5,
      discount_info: { kind: "amount", value: 77.5, reason: "โปรโมชัน" },
      total: 800,
      remaining: 0,
    }),
  };

  it("shows the settled bill, discount, payment and change", () => {
    render(<ReceiptView receipt={receipt as never} />);
    expect(screen.getByRole("article", { name: "ใบเสร็จ R-20261206-0001" })).toBeInTheDocument();
    expect(screen.getByText("หมูกระทะ")).toBeInTheDocument();
    expect(screen.getByText("ส่วนลด (โปรโมชัน)")).toBeInTheDocument();
    expect(screen.getByTestId("receipt-total").textContent).toBe("800.00");
    expect(screen.getByText("เงินทอน")).toBeInTheDocument();
    expect(screen.getByText("ใบเสร็จรับเงิน ไม่ใช่ใบกำกับภาษี")).toBeInTheDocument();
  });
});
