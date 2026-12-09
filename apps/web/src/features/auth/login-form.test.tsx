import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { LoginForm, safeNext } from "./login-form";

const replace = vi.fn();
let search = "";
let status = "anonymous";
const login = vi.fn();

vi.mock("next/navigation", () => ({
  useRouter: () => ({ replace }),
  useSearchParams: () => new URLSearchParams(search),
}));
vi.mock("./auth-provider", () => ({ useAuth: () => ({ status, login }) }));

beforeEach(() => {
  replace.mockReset();
  login.mockReset();
  search = "";
  status = "anonymous";
});

describe("safeNext", () => {
  it("accepts same-site paths only", () => {
    expect(safeNext("/admin/audit")).toBe("/admin/audit");
    for (const bad of [
      null,
      "",
      "https://evil.example",
      "//evil.example",
      "/\\evil.example",
      "admin",
    ]) {
      expect(safeNext(bad)).toBe("/admin");
    }
  });
});

describe("LoginForm", () => {
  it("tells people who forgot the password to ask an admin", () => {
    render(<LoginForm />);
    expect(screen.getByText(/ลืมรหัสผ่าน\? ติดต่อผู้ดูแลระบบ/)).toBeInTheDocument();
  });

  it("confirms a password change", () => {
    search = "changed=1";
    render(<LoginForm />);
    expect(screen.getByRole("status")).toHaveTextContent("เปลี่ยนรหัสผ่านแล้ว");
  });

  it("submits trimmed username and password", async () => {
    login.mockResolvedValue({ ok: true });
    render(<LoginForm />);
    await userEvent.type(screen.getByLabelText("ชื่อผู้ใช้"), "  somchai ");
    await userEvent.type(screen.getByLabelText("รหัสผ่าน"), "secret-password");
    await userEvent.click(screen.getByRole("button", { name: "เข้าสู่ระบบ" }));
    expect(login).toHaveBeenCalledWith("somchai", "secret-password");
  });

  it("shows the error message and keeps the form usable", async () => {
    login.mockResolvedValue({ ok: false, message: "ชื่อผู้ใช้หรือรหัสผ่านไม่ถูกต้อง" });
    render(<LoginForm />);
    await userEvent.type(screen.getByLabelText("ชื่อผู้ใช้"), "a");
    await userEvent.type(screen.getByLabelText("รหัสผ่าน"), "b");
    await userEvent.click(screen.getByRole("button", { name: "เข้าสู่ระบบ" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("ชื่อผู้ใช้หรือรหัสผ่านไม่ถูกต้อง");
    expect(screen.getByRole("button", { name: "เข้าสู่ระบบ" })).toBeEnabled();
  });

  it("disables submit until both fields are filled", () => {
    render(<LoginForm />);
    expect(screen.getByRole("button", { name: "เข้าสู่ระบบ" })).toBeDisabled();
  });

  it("redirects an already signed-in user to the requested page", async () => {
    status = "authenticated";
    search = "next=/admin/audit";
    render(<LoginForm />);
    await waitFor(() => expect(replace).toHaveBeenCalledWith("/admin/audit"));
  });
});
