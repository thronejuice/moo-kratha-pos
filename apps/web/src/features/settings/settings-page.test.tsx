import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { api } from "@/lib/api-client";

import { SettingsPage } from "./settings-page";

let permissions: string[] = [];
vi.mock("@/features/auth/auth-provider", () => ({
  useAuth: () => ({ can: (p: string) => permissions.includes(p) }),
}));
vi.mock("@/lib/api-client", () => ({ api: { GET: vi.fn(), PATCH: vi.fn() } }));
const get = vi.mocked(api.GET);
const patch = vi.mocked(api.PATCH);

const settings = {
  restaurant: {
    id: "r",
    name: "หมูกระทะ",
    vat_rate: 7,
    service_charge_rate: 0,
    rounding_mode: "none",
    require_cleaning: true,
    qr_max_item_quantity: 10,
    qr_max_pending_items: 30,
    qr_cancel_window_seconds: 60,
    updated_at: "2026-12-06T00:00:00Z",
  },
  branch: { id: "b", name: "สาขาหลัก", address: "", phone: "", updated_at: "2026-12-06T00:00:00Z" },
};

beforeEach(() => {
  get.mockReset();
  patch.mockReset();
  get.mockResolvedValue({ data: { success: true, data: settings } } as never);
});

describe("SettingsPage", () => {
  it("is read-only without settings.write", async () => {
    permissions = ["settings.read"];
    render(<SettingsPage />);
    expect(await screen.findByLabelText("ชื่อร้าน")).toBeDisabled();
    expect(screen.queryByRole("button", { name: "บันทึก" })).not.toBeInTheDocument();
  });

  it("rejects non-numeric rates without calling the API", async () => {
    permissions = ["settings.read", "settings.write"];
    render(<SettingsPage />);
    const vat = await screen.findByLabelText(/VAT/);
    await userEvent.clear(vat);
    await userEvent.type(vat, "abc");
    await userEvent.click(screen.getAllByRole("button", { name: "บันทึก" })[0]);
    expect(await screen.findByRole("alert")).toHaveTextContent("ตัวเลข");
    expect(patch).not.toHaveBeenCalled();
  });

  it("saves the restaurant settings", async () => {
    permissions = ["settings.read", "settings.write"];
    patch.mockResolvedValue({ data: { success: true, data: settings } } as never);
    render(<SettingsPage />);
    const service = await screen.findByLabelText("ค่าบริการ (%)");
    await userEvent.clear(service);
    await userEvent.type(service, "10");
    await userEvent.click(screen.getAllByRole("button", { name: "บันทึก" })[0]);
    await waitFor(() =>
      expect(patch).toHaveBeenCalledWith("/admin/settings/restaurant", {
        body: {
          name: "หมูกระทะ",
          vat_rate: 7,
          service_charge_rate: 10,
          rounding_mode: "none",
          require_cleaning: true,
          qr_max_item_quantity: 10,
          qr_max_pending_items: 30,
          qr_cancel_window_seconds: 60,
        },
      }),
    );
    expect(await screen.findByRole("status")).toHaveTextContent("บันทึกแล้ว");
  });

  it("saves the QR ordering limits and rejects out-of-range ones", async () => {
    permissions = ["settings.read", "settings.write"];
    patch.mockResolvedValue({ data: { success: true, data: settings } } as never);
    render(<SettingsPage />);
    const qty = await screen.findByLabelText(/จำนวนสูงสุดต่อรายการ/);
    await userEvent.clear(qty);
    await userEvent.type(qty, "0");
    await userEvent.click(screen.getAllByRole("button", { name: "บันทึก" })[0]);
    expect(await screen.findByRole("alert")).toHaveTextContent("ระหว่าง 1 ถึง 99");
    expect(patch).not.toHaveBeenCalled();

    await userEvent.clear(qty);
    await userEvent.type(qty, "5");
    const cancel = screen.getByLabelText(/ยกเลิกเองได้/);
    await userEvent.clear(cancel);
    await userEvent.type(cancel, "0");
    await userEvent.click(screen.getAllByRole("button", { name: "บันทึก" })[0]);
    await waitFor(() =>
      expect(patch).toHaveBeenCalledWith(
        "/admin/settings/restaurant",
        expect.objectContaining({
          body: expect.objectContaining({ qr_max_item_quantity: 5, qr_cancel_window_seconds: 0 }),
        }),
      ),
    );
  });
});
