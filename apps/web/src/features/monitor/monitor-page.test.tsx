import { act, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { api } from "@/lib/api-client";

import { MonitorPage } from "./monitor-page";
import { play } from "./sound";

let reload: () => unknown;
vi.mock("next/navigation", () => ({ useRouter: () => ({ replace: vi.fn() }) }));
vi.mock("@/features/auth/auth-provider", () => ({
  useAuth: () => ({ status: "authenticated", can: () => true }),
}));
vi.mock("@/lib/api-client", () => ({ api: { GET: vi.fn() } }));
vi.mock("@/lib/live", () => ({
  staffTicket: vi.fn(),
  useLive: (_: unknown, fn: () => unknown) => {
    reload = fn;
    return 30_000;
  },
}));
vi.mock("./sound", () => ({ play: vi.fn() }));

const now = "2026-12-08T12:00:00Z";
const notice = (id: number, kind: string, created_at = now) => ({
  type: "notification",
  id,
  kind,
  created_at,
  payload: { table_code: "A1", minutes_left: 10 },
});
let notices: ReturnType<typeof notice>[] = [];

beforeEach(() => {
  vi.stubGlobal("AudioContext", class {});
  vi.mocked(api.GET).mockImplementation(((path: string) =>
    Promise.resolve({
      data: {
        data: path === "/pos/tables" ? { server_time: now, tables: [] } : notices,
      },
    })) as never);
});

describe("MonitorPage", () => {
  it("lists today's notices and beeps once for each new, recent one", async () => {
    notices = [notice(1, "session.expired")];
    render(<MonitorPage />);
    expect(await screen.findByText("โต๊ะ A1 หมดเวลา")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "เปิดเสียง" }));
    vi.mocked(play).mockClear();

    notices = [
      ...notices,
      notice(2, "session.warning"),
      notice(3, "order.created", "2026-12-08T11:55:00Z"), // missed long ago: listed, silent
    ];
    await act(async () => void (await reload()));
    await act(async () => void (await reload()));

    expect(play).toHaveBeenCalledTimes(1);
    expect(vi.mocked(play).mock.calls[0][1]).toEqual(["session.warning"]);
    expect(screen.getByText("โต๊ะ A1 เหลือเวลา 10 นาที")).toBeInTheDocument();
    expect(screen.getByText("โต๊ะ A1 สั่งอาหารผ่าน QR")).toBeInTheDocument();
  });
});
