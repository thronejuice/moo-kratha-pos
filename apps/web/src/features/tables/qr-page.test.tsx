import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { api } from "@/lib/api-client";

import { QrPage } from "./qr-page";

let permissions: string[] = [];
vi.mock("@/features/auth/auth-provider", () => ({
  useAuth: () => ({ can: (p: string) => permissions.includes(p) }),
}));
vi.mock("next/navigation", () => ({ useParams: () => ({ id: "t1" }) }));
vi.mock("@/lib/api-client", () => ({ api: { GET: vi.fn(), POST: vi.fn() } }));
const get = vi.mocked(api.GET);
const post = vi.mocked(api.POST);

const qr = (token: string) => ({
  data: { success: true, data: { table_id: "t1", code: "A1", token, path: `/t/${token}` } },
});

beforeEach(() => {
  permissions = ["tables.write"];
  get.mockReset();
  post.mockReset();
  get.mockResolvedValue(qr("a".repeat(32)) as never);
});

describe("QrPage", () => {
  it("shows a printable QR for the table that points at the guest page", async () => {
    render(<QrPage />);
    expect(await screen.findByRole("heading", { name: "โต๊ะ A1" })).toBeInTheDocument();
    const img = await screen.findByRole("img", { name: "QR code ของโต๊ะ A1" });
    await waitFor(() => expect(img.querySelector("svg")).not.toBeNull());
    expect(screen.getByText(`${window.location.origin}/t/${"a".repeat(32)}`)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "พิมพ์" })).toBeEnabled();
  });

  it("needs tables.write", () => {
    permissions = ["tables.read"];
    render(<QrPage />);
    expect(screen.getByRole("alert")).toHaveTextContent("ไม่มีสิทธิ์");
    expect(get).not.toHaveBeenCalled();
  });

  it("asks before replacing the code, then shows the new one", async () => {
    post.mockResolvedValue(qr("b".repeat(32)) as never);
    render(<QrPage />);
    await screen.findByRole("heading", { name: "โต๊ะ A1" });
    await userEvent.click(screen.getByRole("button", { name: "สร้าง QR ใหม่" }));
    expect(screen.getByText(/ใช้งานไม่ได้ทันที/)).toBeInTheDocument();
    expect(post).not.toHaveBeenCalled();
    await userEvent.click(screen.getByRole("button", { name: "สร้างใหม่" }));
    await waitFor(() =>
      expect(post).toHaveBeenCalledWith("/admin/tables/{id}/qr/rotate", {
        params: { path: { id: "t1" } },
      }),
    );
    expect(await screen.findByText(new RegExp("/t/" + "b".repeat(32)))).toBeInTheDocument();
  });

  it("does not replace the code when the manager backs out", async () => {
    render(<QrPage />);
    await screen.findByRole("heading", { name: "โต๊ะ A1" });
    await userEvent.click(screen.getByRole("button", { name: "สร้าง QR ใหม่" }));
    await userEvent.click(screen.getByRole("button", { name: "ยกเลิก" }));
    expect(post).not.toHaveBeenCalled();
  });
});
