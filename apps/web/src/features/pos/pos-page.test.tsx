import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { api } from "@/lib/api-client";

import { PosPage } from "./pos-page";

let permissions: string[] = [];
// the socket has its own test (lib/live.test.ts); here it would add API calls
vi.mock("@/lib/live", () => ({ useLive: () => 5000, staffTicket: vi.fn(), guestTicket: vi.fn() }));
vi.mock("@/features/auth/auth-provider", () => ({
  useAuth: () => ({ can: (p: string) => permissions.includes(p) }),
}));
vi.mock("@/lib/api-client", () => ({
  api: { GET: vi.fn(), POST: vi.fn(), PUT: vi.fn() },
}));
const get = vi.mocked(api.GET);
const post = vi.mocked(api.POST);

const now = new Date().toISOString();
const inTen = new Date(Date.now() + 10 * 60_000).toISOString();
const board = {
  server_time: now,
  zones: [
    { id: "z1", name: "ด้านใน" },
    { id: "z2", name: "ระเบียง" },
  ],
  tables: [
    {
      id: "t1",
      code: "A1",
      seats: 4,
      zone_id: "z1",
      status: "available",
      cleaning_since: null,
      session: null,
    },
    {
      id: "t2",
      code: "A2",
      seats: 4,
      zone_id: "z1",
      status: "warning",
      cleaning_since: null,
      session: {
        id: "s2",
        session_number: "S-20261206-0001",
        package_name: "Standard",
        guest_total: 3,
        started_at: now,
        expires_at: inTen,
        remaining_seconds: 600,
      },
    },
    {
      id: "t3",
      code: "B1",
      seats: 2,
      zone_id: "z2",
      status: "cleaning",
      cleaning_since: now,
      session: null,
    },
  ],
};

let waiting: {
  id: string;
  session_id: string;
  table_code: string;
  reason: string;
  created_at: string;
}[] = [];

beforeEach(() => {
  waiting = [];
  get.mockReset();
  post.mockReset();
  get.mockImplementation((async (path: string) => {
    if (path === "/pos/tables") return { data: { success: true, data: board } };
    if (path === "/pos/staff-calls") return { data: { success: true, data: waiting } };
    if (path === "/admin/packages")
      return {
        data: {
          success: true,
          data: [{ id: "p1", name: "Standard", price: 299, duration_minutes: 90, is_active: true }],
        },
      };
    if (path === "/admin/guest-types")
      return {
        data: {
          success: true,
          data: [{ id: "g1", name: "ผู้ใหญ่", price_percent: 100, is_active: true }],
        },
      };
    return { error: { error: { code: "SESSION_NOT_FOUND" } } };
  }) as never);
});

describe("PosPage", () => {
  it("shows each table with its status and a countdown for occupied ones", async () => {
    permissions = ["sessions.read"];
    render(<PosPage />);
    expect(await screen.findByRole("button", { name: "โต๊ะ A1 ว่าง" })).toBeInTheDocument();
    const busy = screen.getByRole("button", { name: "โต๊ะ A2 ใกล้หมดเวลา" });
    expect(within(busy).getByText("Standard · 3 คน")).toBeInTheDocument();
    expect(within(busy).getByTestId("countdown-A2").textContent).toMatch(/^\d+:\d{2}$/);
    expect(screen.getByRole("button", { name: "โต๊ะ B1 รอทำความสะอาด" })).toBeInTheDocument();
  });

  it("filters by zone and by status", async () => {
    permissions = ["sessions.read"];
    const user = userEvent.setup();
    render(<PosPage />);
    await screen.findByText("A1");
    await user.click(screen.getByRole("button", { name: "ระเบียง" }));
    expect(screen.queryByText("A1")).not.toBeInTheDocument();
    expect(screen.getByText("B1")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "ทุกโซน" }));
    await user.click(screen.getByRole("button", { name: "ว่าง" }));
    expect(screen.getByText("A1")).toBeInTheDocument();
    expect(screen.queryByText("A2")).not.toBeInTheDocument();
  });

  it("opens a table with the chosen package and head count", async () => {
    permissions = ["sessions.read", "sessions.write"];
    post.mockResolvedValue({ data: { success: true, data: { id: "new" } } } as never);
    const user = userEvent.setup();
    render(<PosPage />);
    await user.click(await screen.findByRole("button", { name: "โต๊ะ A1 ว่าง" }));
    await user.type(await screen.findByLabelText("ผู้ใหญ่"), "2");
    await user.click(screen.getByRole("button", { name: "เปิดโต๊ะ" }));
    expect(post).toHaveBeenCalledWith("/pos/tables/{id}/open", {
      params: { path: { id: "t1" } },
      body: { package_id: "p1", guests: [{ guest_type_id: "g1", count: 2 }] },
    });
  });

  it("refuses to submit without any guests", async () => {
    permissions = ["sessions.read", "sessions.write"];
    const user = userEvent.setup();
    render(<PosPage />);
    await user.click(await screen.findByRole("button", { name: "โต๊ะ A1 ว่าง" }));
    await screen.findByLabelText("ผู้ใหญ่");
    await user.click(screen.getByRole("button", { name: "เปิดโต๊ะ" }));
    expect(await screen.findByText(/อย่างน้อย 1 คน/)).toBeInTheDocument();
    expect(post).not.toHaveBeenCalled();
  });

  it("marks a cleaning table ready on click", async () => {
    permissions = ["sessions.read", "sessions.write"];
    post.mockResolvedValue({} as never);
    const user = userEvent.setup();
    render(<PosPage />);
    await user.click(await screen.findByRole("button", { name: "โต๊ะ B1 รอทำความสะอาด" }));
    expect(post).toHaveBeenCalledWith("/pos/tables/{id}/ready", { params: { path: { id: "t3" } } });
    expect(await screen.findByText("โต๊ะ B1 พร้อมใช้งานแล้ว")).toBeInTheDocument();
  });

  it("lists guests who are calling and acknowledges one", async () => {
    permissions = ["sessions.read", "sessions.write"];
    waiting = [{ id: "c1", session_id: "s2", table_code: "A2", reason: "staff", created_at: now }];
    post.mockResolvedValue({} as never);
    const user = userEvent.setup();
    render(<PosPage />);
    expect(await screen.findByLabelText("ลูกค้าเรียก")).toHaveTextContent("โต๊ะ A2 เรียกพนักงาน");
    await user.click(screen.getByRole("button", { name: "รับทราบ" }));
    expect(post).toHaveBeenCalledWith("/pos/staff-calls/{id}/acknowledge", {
      params: { path: { id: "c1" } },
    });
  });

  it("does not offer to acknowledge without sessions.write", async () => {
    permissions = ["sessions.read"];
    waiting = [{ id: "c1", session_id: "s2", table_code: "A2", reason: "bill", created_at: now }];
    render(<PosPage />);
    expect(await screen.findByLabelText("ลูกค้าเรียก")).toHaveTextContent("โต๊ะ A2 ขอเช็คบิล");
    expect(screen.queryByRole("button", { name: "รับทราบ" })).not.toBeInTheDocument();
  });

  it("refuses to render without sessions.read", () => {
    permissions = [];
    render(<PosPage />);
    expect(screen.getByRole("alert")).toHaveTextContent("ไม่มีสิทธิ์");
  });
});
