import { fireEvent, render, screen, within } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { api } from "@/lib/api-client";

import { toCsv } from "./csv";
import { businessDay, ReportsPage } from "./reports-page";

let permissions: string[] = [];
vi.mock("@/features/auth/auth-provider", () => ({
  useAuth: () => ({ can: (p: string) => permissions.includes(p) }),
}));
vi.mock("@/lib/api-client", () => ({ api: { GET: vi.fn() } }));
const get = vi.mocked(api.GET);

const row = {
  bills: 1,
  guests: 4,
  subtotal: 877.5,
  discount: 77.5,
  service_charge: 0,
  rounding: 0,
  total: 800,
  cash: 0,
  transfer: 800,
};
const usage = {
  sessions: 0,
  guests: 0,
  avg_minutes: 0,
  min_minutes: 0,
  max_minutes: 0,
  overtime: 0,
  extended: 0,
};

beforeEach(() => {
  permissions = ["reports.read"];
  get.mockReset();
  get.mockImplementation((async (path: string, opts: { params: { query: object } }) => {
    const range = opts.params.query;
    if (path === "/reports/sales")
      return {
        data: {
          data: { ...range, days: [{ date: "2026-03-05", ...row }], totals: row, voids: [] },
        },
      };
    if (path === "/reports/menu-performance") return { data: { data: { ...range, items: [] } } };
    return { data: { data: { ...range, tables: [], totals: usage } } };
  }) as never);
});

describe("ReportsPage", () => {
  it("shows the sales of the chosen days with totals, and says when a report is empty", async () => {
    render(<ReportsPage />);
    const sales = await screen.findByRole("region", { name: "ยอดขายรายวัน" });
    expect(within(sales).getByText("2026-03-05")).toBeInTheDocument();
    expect(within(sales).getByText("รวม")).toBeInTheDocument();
    expect(within(sales).getAllByText("877.50")).toHaveLength(2);
    const menu = screen.getByRole("region", { name: "เมนูที่สั่ง" });
    expect(within(menu).getByText("ไม่มีข้อมูลในช่วงนี้")).toBeInTheDocument();
    expect(within(menu).getByRole("button")).toBeDisabled();
  });

  it("does not ask the API for a range it would refuse", async () => {
    render(<ReportsPage />);
    await screen.findByRole("region", { name: "ยอดขายรายวัน" });
    get.mockClear();
    fireEvent.change(screen.getByLabelText("ถึงวันที่"), { target: { value: "2000-01-01" } });
    expect(screen.getByRole("alert")).toHaveTextContent("วันสิ้นสุดต้องไม่ก่อนวันเริ่ม");
    expect(screen.queryByRole("region")).not.toBeInTheDocument();
    expect(get).not.toHaveBeenCalled();
  });

  it("is closed without reports.read", () => {
    permissions = [];
    render(<ReportsPage />);
    expect(screen.getByRole("alert")).toHaveTextContent("คุณไม่มีสิทธิ์ดูรายงาน");
    expect(get).not.toHaveBeenCalled();
  });
});

describe("helpers", () => {
  it("counts the small hours as the previous business day", () => {
    expect(businessDay(new Date("2026-03-05T20:59:00Z"))).toBe("2026-03-05"); // 03:59 on the 6th
    expect(businessDay(new Date("2026-03-05T21:00:00Z"))).toBe("2026-03-06"); // 04:00 on the 6th
  });

  it("quotes CSV and defuses spreadsheet formulas but keeps negative numbers", () => {
    expect(toCsv([['a,"b"', "=SUM(A1)", "-x", -0.5]])).toBe('"a,""b""",\'=SUM(A1),\'-x,-0.5');
  });
});
