import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { customerApi } from "@/lib/customer-client";

import { CustomerPage } from "./customer-page";

// the socket has its own test (lib/live.test.ts); here it would add API calls
vi.mock("@/lib/live", () => ({ useLive: () => 5000, staffTicket: vi.fn(), guestTicket: vi.fn() }));
vi.mock("next/navigation", () => ({ useParams: () => ({ token: "qr-token" }) }));
vi.mock("@/lib/customer-client", () => ({
  customerApi: { GET: vi.fn(), POST: vi.fn() },
  setCustomerToken: vi.fn(),
}));
const get = vi.mocked(customerApi.GET);
const post = vi.mocked(customerApi.POST);

function session(over: { expiresInSec?: number; status?: string } = {}) {
  const now = Date.now();
  return {
    table_code: "T1",
    package_name: "บุฟเฟต์",
    guest_total: 3,
    max_item_quantity: 3,
    cancel_window_seconds: 60,
    calls: [] as { reason: string; acknowledged: boolean }[],
    timer: {
      session_id: "s1",
      status: over.status ?? "occupied",
      server_time: new Date(now).toISOString(),
      started_at: new Date(now - 60_000).toISOString(),
      expires_at: new Date(now + (over.expiresInSec ?? 3600) * 1000).toISOString(),
      duration_minutes: 90,
      remaining_seconds: over.expiresInSec ?? 3600,
      overdue_seconds: 0,
      warning_offsets_minutes: [10],
      next_warning_at: null,
    },
  };
}

const menu = [
  {
    id: "c1",
    name: "เครื่องดื่ม",
    items: [
      {
        id: "beer",
        name: "เบียร์สด",
        description: "",
        pricing_type: "extra",
        price: 65,
        image_url: null,
      },
      {
        id: "pork",
        name: "หมูสไลซ์",
        description: "",
        pricing_type: "included",
        price: 0,
        image_url: null,
      },
    ],
  },
];

const guestOrder = (over: object = {}) => ({
  order_number: "O-20261206-0001",
  source: "qr",
  status: "pending",
  note: "",
  created_at: new Date().toISOString(),
  items: [
    {
      id: "i1",
      name: "เบียร์สด",
      pricing_type: "extra",
      unit_price: 65,
      quantity: 1,
      line_total: 65,
      note: "",
      status: "pending",
    },
  ],
  ...over,
});

let orders: unknown[] = [];
let sessionView = session();

beforeEach(() => {
  localStorage.clear();
  orders = [];
  sessionView = session();
  get.mockReset();
  post.mockReset();
  get.mockImplementation(((path: string) => {
    if (path === "/customer/session")
      return Promise.resolve({ data: { data: sessionView }, response: { status: 200 } });
    if (path === "/customer/menu")
      return Promise.resolve({ data: { data: menu }, response: { status: 200 } });
    return Promise.resolve({ data: { data: orders }, response: { status: 200 } });
  }) as never);
  post.mockImplementation(((path: string) => {
    if (path === "/customer/resolve")
      return Promise.resolve({ data: { data: { token: "ct", session: sessionView } } });
    return Promise.resolve({ error: { error: { code: "X" } }, response: { status: 500 } });
  }) as never);
});

describe("CustomerPage", () => {
  it("scans the code and shows the table, the countdown and the menu", async () => {
    render(<CustomerPage />);
    expect(await screen.findByRole("heading", { name: "โต๊ะ T1" })).toBeInTheDocument();
    expect(post).toHaveBeenCalledWith("/customer/resolve", { body: { token: "qr-token" } });
    expect(screen.getByLabelText("เวลาที่เหลือ")).toHaveTextContent(/เหลือ 59:|เหลือ 1:00:00/);
    expect(await screen.findByText("เบียร์สด")).toBeInTheDocument();
    expect(screen.getByText("รวมในแพ็กเกจ")).toBeInTheDocument();
    expect(screen.getByText("65.00 บาท")).toBeInTheDocument();
  });

  it("explains why a table that is not open cannot be used, and can retry", async () => {
    post.mockResolvedValueOnce({ error: { error: { code: "NO_ACTIVE_SESSION" } } } as never);
    render(<CustomerPage />);
    expect(await screen.findByRole("alert")).toHaveTextContent("ยังไม่เปิดให้บริการ");
    await userEvent.click(screen.getByRole("button", { name: "ลองอีกครั้ง" }));
    expect(await screen.findByRole("heading", { name: "โต๊ะ T1" })).toBeInTheDocument();
  });

  it("puts dishes in the cart and sends them with an idempotency key", async () => {
    post.mockImplementation(((path: string) => {
      if (path === "/customer/resolve")
        return Promise.resolve({ data: { data: { token: "ct", session: sessionView } } });
      orders = [guestOrder()];
      return Promise.resolve({ data: { data: guestOrder() }, response: { status: 201 } });
    }) as never);
    render(<CustomerPage />);
    await userEvent.click(await screen.findByRole("button", { name: "เพิ่ม เบียร์สด" }));
    await userEvent.click(screen.getByRole("button", { name: "เพิ่ม เบียร์สด" }));
    await userEvent.click(screen.getByRole("tab", { name: "ตะกร้า (2)" }));
    expect(screen.getByText("ส่วนที่คิดเงินเพิ่ม 130.00 บาท")).toBeInTheDocument();
    await userEvent.type(screen.getByLabelText("หมายเหตุถึงครัว"), "เย็นๆ");
    await userEvent.click(screen.getByRole("button", { name: /ส่งออเดอร์/ }));

    await waitFor(() =>
      expect(post).toHaveBeenCalledWith("/customer/orders", {
        params: { header: { "Idempotency-Key": expect.stringMatching(/^[0-9a-f-]{36}$/) } },
        body: { note: "เย็นๆ", items: [{ menu_item_id: "beer", quantity: 2 }] },
      }),
    );
    expect(await screen.findByText("ส่งออเดอร์ให้ครัวแล้ว")).toBeInTheDocument();
    expect(await screen.findByLabelText("ออเดอร์ O-20261206-0001")).toBeInTheDocument();
    expect(localStorage.getItem("mkp-cart:qr-token")).toBeNull();
  });

  it("caps a line at the restaurant's quantity limit", async () => {
    render(<CustomerPage />);
    const add = await screen.findByRole("button", { name: "เพิ่ม เบียร์สด" });
    for (let i = 0; i < 5; i++) await userEvent.click(add);
    await userEvent.click(screen.getByRole("tab", { name: "ตะกร้า (3)" }));
    expect(screen.getByLabelText("จำนวน เบียร์สด")).toHaveTextContent("3");
    expect(screen.getByRole("button", { name: "เพิ่ม เบียร์สด" })).toBeDisabled();
  });

  it("keeps the same key when a failed send is retried, and a new one when the basket changes", async () => {
    const keys: string[] = [];
    post.mockImplementation(((
      path: string,
      init: { params?: { header?: Record<string, string> } },
    ) => {
      if (path === "/customer/resolve")
        return Promise.resolve({ data: { data: { token: "ct", session: sessionView } } });
      keys.push(init.params?.header?.["Idempotency-Key"] ?? "");
      return Promise.reject(new Error("offline"));
    }) as never);
    render(<CustomerPage />);
    await userEvent.click(await screen.findByRole("button", { name: "เพิ่ม เบียร์สด" }));
    await userEvent.click(screen.getByRole("tab", { name: "ตะกร้า (1)" }));
    const send = screen.getByRole("button", { name: /ส่งออเดอร์/ });
    await userEvent.click(send);
    expect(await screen.findByRole("alert")).toHaveTextContent("ระบบจะไม่สั่งซ้ำ");
    await userEvent.click(screen.getByRole("button", { name: /ส่งออเดอร์/ }));
    await waitFor(() => expect(keys).toHaveLength(2));
    expect(keys[0]).toBe(keys[1]);

    await userEvent.click(screen.getByRole("button", { name: "เพิ่ม เบียร์สด" }));
    await userEvent.click(screen.getByRole("button", { name: /ส่งออเดอร์/ }));
    await waitFor(() => expect(keys).toHaveLength(3));
    expect(keys[2]).not.toBe(keys[0]);
  });

  it("keeps ordering open once time is up and says the table stays open", async () => {
    sessionView = session({ expiresInSec: -30 });
    render(<CustomerPage />);
    expect(await screen.findByLabelText("เวลาที่เหลือ")).toHaveTextContent("หมดเวลาแล้ว");
    expect(screen.getByText(/สั่งเพิ่มได้จนกว่าพนักงานจะปิดโต๊ะ/)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "เพิ่ม เบียร์สด" })).toBeEnabled();
  });

  it("lets a guest cancel a fresh pending dish of a QR order", async () => {
    orders = [guestOrder()];
    post.mockImplementation(((path: string) => {
      if (path === "/customer/resolve")
        return Promise.resolve({ data: { data: { token: "ct", session: sessionView } } });
      orders = [guestOrder({ items: [{ ...guestOrder().items[0], status: "cancelled" }] })];
      return Promise.resolve({ data: { data: orders[0] }, response: { status: 200 } });
    }) as never);
    render(<CustomerPage />);
    await userEvent.click(await screen.findByRole("tab", { name: "ออเดอร์" }));
    await userEvent.click(await screen.findByRole("button", { name: "ยกเลิก เบียร์สด" }));
    await waitFor(() =>
      expect(post).toHaveBeenCalledWith("/customer/order-items/{id}/cancel", {
        params: { path: { id: "i1" } },
      }),
    );
    expect(await screen.findByText("ยกเลิก เบียร์สด แล้ว")).toBeInTheDocument();
  });

  it("offers no cancel for staff orders or dishes already being prepared", async () => {
    orders = [
      guestOrder({ source: "pos" }),
      guestOrder({
        order_number: "O-2",
        items: [{ ...guestOrder().items[0], id: "i2", status: "preparing" }],
      }),
    ];
    render(<CustomerPage />);
    await userEvent.click(await screen.findByRole("tab", { name: "ออเดอร์" }));
    expect(await screen.findByLabelText("ออเดอร์ O-2")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /^ยกเลิก / })).not.toBeInTheDocument();
  });

  it("says the visit is over when the table can no longer be scanned", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      render(<CustomerPage />);
      await screen.findByRole("heading", { name: "โต๊ะ T1" });
      // the table is paid and closed, or its QR was replaced: the customer token stops working and a re-scan fails
      get.mockImplementation((() => Promise.resolve({ response: { status: 401 } })) as never);
      post.mockResolvedValue({ error: { error: { code: "QR_NOT_FOUND" } } } as never);
      await vi.advanceTimersByTimeAsync(5500);
      expect(await screen.findByRole("status")).toHaveTextContent("ขอบคุณที่ใช้บริการ");
    } finally {
      vi.useRealTimers();
    }
  });

  it("calls the staff once and shows that the call waits and then that it was seen", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      render(<CustomerPage />);
      const bill = await screen.findByRole("button", { name: "ขอเช็คบิล" });
      post.mockImplementation(((path: string) => {
        if (path !== "/customer/calls") return Promise.resolve({ data: { data: {} } });
        sessionView = { ...sessionView, calls: [{ reason: "bill", acknowledged: false }] };
        return Promise.resolve({ response: { status: 204 } });
      }) as never);
      await userEvent.click(bill);
      expect(post).toHaveBeenCalledWith("/customer/calls", { body: { reason: "bill" } });
      expect(await screen.findByRole("button", { name: "ขอบิลแล้ว รอพนักงาน…" })).toBeDisabled();
      expect(screen.getByRole("button", { name: "เรียกพนักงาน" })).toBeEnabled();

      sessionView = { ...sessionView, calls: [{ reason: "bill", acknowledged: true }] };
      await vi.advanceTimersByTimeAsync(5500);
      expect(await screen.findByRole("button", { name: "พนักงานรับทราบแล้ว" })).toBeDisabled();
    } finally {
      vi.useRealTimers();
    }
  });

  it("keeps this device's basket across a reload", async () => {
    const first = render(<CustomerPage />);
    await userEvent.click(await screen.findByRole("button", { name: "เพิ่ม หมูสไลซ์" }));
    first.unmount();
    render(<CustomerPage />);
    expect(await screen.findByRole("tab", { name: "ตะกร้า (1)" })).toBeInTheDocument();
  });
});
