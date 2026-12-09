import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { api } from "@/lib/api-client";

import { AccountPage } from "./account-page";

const assign = vi.fn();
vi.mock("@/lib/api-client", () => ({ api: { POST: vi.fn() } }));
const post = vi.mocked(api.POST);

async function fill(current: string, next: string, confirm: string) {
  await userEvent.type(screen.getByLabelText("รหัสผ่านปัจจุบัน"), current);
  await userEvent.type(screen.getByLabelText(/^รหัสผ่านใหม่/), next);
  await userEvent.type(screen.getByLabelText("ยืนยันรหัสผ่านใหม่"), confirm);
  await userEvent.click(screen.getByRole("button", { name: "เปลี่ยนรหัสผ่าน" }));
}

beforeEach(() => {
  post.mockReset();
  assign.mockReset();
  vi.stubGlobal("location", { assign });
});

describe("AccountPage", () => {
  it("does not send a mismatched confirmation", async () => {
    render(<AccountPage />);
    await fill("old-password-1", "new-password-12", "other-password-1");
    expect(await screen.findByRole("alert")).toHaveTextContent("ไม่ตรงกัน");
    expect(post).not.toHaveBeenCalled();
  });

  it("does not send a short password", async () => {
    render(<AccountPage />);
    await fill("old-password-1", "short", "short");
    expect(await screen.findByRole("alert")).toHaveTextContent("อย่างน้อย 10");
    expect(post).not.toHaveBeenCalled();
  });

  it("goes to the login page after a change", async () => {
    post.mockResolvedValue({ response: { ok: true } } as never);
    render(<AccountPage />);
    await fill("old-password-1", "new-password-12", "new-password-12");
    expect(post).toHaveBeenCalledWith("/auth/change-password", {
      body: { current_password: "old-password-1", new_password: "new-password-12" },
    });
    expect(assign).toHaveBeenCalledWith("/login?changed=1");
  });

  it("shows the server message for a wrong current password", async () => {
    post.mockResolvedValue({
      error: {
        success: false,
        error: { code: "INVALID_CREDENTIALS", message: "Current password is incorrect" },
      },
    } as never);
    render(<AccountPage />);
    await fill("wrong-password-1", "new-password-12", "new-password-12");
    expect(await screen.findByRole("alert")).toBeInTheDocument();
    expect(assign).not.toHaveBeenCalled();
  });
});
