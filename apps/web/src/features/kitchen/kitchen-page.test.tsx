import { act, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, expect, it, vi } from "vitest";

import { play } from "@/features/monitor/sound";
import { api } from "@/lib/api-client";

import { KitchenPage } from "./kitchen-page";

let reload: () => unknown;
vi.mock("next/navigation", () => ({ useRouter: () => ({ replace: vi.fn() }) }));
vi.mock("@/features/auth/auth-provider", () => ({
  useAuth: () => ({ status: "authenticated", can: () => true }),
}));
vi.mock("@/lib/api-client", () => ({ api: { GET: vi.fn(), PATCH: vi.fn() } }));
vi.mock("@/lib/live", () => ({
  staffTicket: vi.fn(),
  useLive: (_: unknown, fn: () => unknown) => {
    reload = fn;
    return 30_000;
  },
}));
vi.mock("@/features/monitor/sound", () => ({ play: vi.fn() }));

const now = "2026-12-08T12:00:00Z";
const item = (id: string, name: string, status: string, station: string) => ({
  id,
  name,
  quantity: 1,
  note: "",
  status,
  station,
});
const order = (id: string, table: string, items: ReturnType<typeof item>[]) => ({
  id,
  session_id: "s",
  order_number: `O-${id}`,
  table_code: table,
  source: "qr",
  status: "pending",
  note: "",
  created_at: now,
  items,
});
let orders: ReturnType<typeof order>[] = [];

beforeEach(() => {
  vi.stubGlobal("AudioContext", class {});
  orders = [
    order("1", "A1", [
      item("i1", "หมู", "pending", "ครัว"),
      item("i2", "โค้ก", "pending", "บาร์"),
      item("i3", "น้ำแข็ง", "preparing", ""),
    ]),
  ];
  vi.mocked(api.GET).mockImplementation((() =>
    Promise.resolve({ data: { data: { server_time: now, orders, served: [] } } })) as never);
  vi.mocked(api.PATCH).mockResolvedValue({ data: {} } as never);
});

it("filters by station, moves only the shown dishes and beeps for a new order", async () => {
  const user = userEvent.setup();
  render(<KitchenPage />);
  const card = await screen.findByRole("listitem", { name: "โต๊ะ A1 O-1" });
  await user.click(screen.getByRole("button", { name: "บาร์" }));
  expect(within(card).queryByText("หมู × 1")).not.toBeInTheDocument();
  expect(within(card).getByText("น้ำแข็ง × 1")).toBeInTheDocument(); // no station: shown everywhere

  await user.click(within(card).getByRole("button", { name: "รับทั้งออเดอร์" }));
  expect(vi.mocked(api.PATCH).mock.calls.map((c) => c[1])).toEqual([
    { params: { path: { id: "i2" } }, body: { status: "preparing" } },
  ]);

  await user.click(screen.getByRole("button", { name: "เปิดเสียง" }));
  vi.mocked(play).mockClear();
  orders = [...orders, order("2", "A2", [item("i4", "หมู", "pending", "ครัว")])];
  await act(async () => void (await reload()));
  expect(play).not.toHaveBeenCalled(); // not the bar's business
  orders = [...orders, order("3", "A3", [item("i5", "โค้ก", "pending", "บาร์")])];
  await act(async () => void (await reload()));
  await act(async () => void (await reload()));
  expect(play).toHaveBeenCalledTimes(1);
});
