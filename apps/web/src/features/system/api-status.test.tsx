import { render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { api } from "@/lib/api-client";

import { ApiStatus } from "./api-status";

vi.mock("@/lib/api-client", () => ({ api: { GET: vi.fn() } }));
const get = vi.mocked(api.GET);

afterEach(() => vi.resetAllMocks());

describe("ApiStatus", () => {
  it("shows ready when API and database are up", async () => {
    get.mockResolvedValue({
      data: { success: true, data: { status: "ready", server_time: "2026-12-06T10:00:00Z" } },
      error: undefined,
      response: new Response(),
    } as never);
    render(<ApiStatus />);
    expect(await screen.findByText(/พร้อมใช้งาน/)).toBeInTheDocument();
  });

  it("shows the API error message when not ready", async () => {
    get.mockResolvedValue({
      data: undefined,
      error: {
        success: false,
        error: { code: "DATABASE_UNAVAILABLE", message: "Database is not reachable" },
      },
      response: new Response(),
    } as never);
    render(<ApiStatus />);
    expect(await screen.findByText(/Database is not reachable/)).toBeInTheDocument();
  });

  it("shows a connection error when the request fails", async () => {
    get.mockRejectedValue(new Error("network"));
    render(<ApiStatus />);
    expect(await screen.findByText(/Cannot reach API/)).toBeInTheDocument();
  });
});
