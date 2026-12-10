import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { api } from "@/lib/api-client";

import { ApprovalsPage } from "./approvals-page";
import { RequestDialog } from "./request-dialog";

let permissions: string[] = [];
vi.mock("@/features/auth/auth-provider", () => ({
  useAuth: () => ({ can: (p: string) => permissions.includes(p) }),
}));
vi.mock("@/lib/live", () => ({ staffTicket: vi.fn(), useLive: () => 60_000 }));
vi.mock("@/lib/api-client", () => ({ api: { GET: vi.fn(), POST: vi.fn() } }));
const get = vi.mocked(api.GET);
const post = vi.mocked(api.POST);

const req = (over: object = {}) => ({
  id: "r1",
  kind: "discount",
  status: "pending",
  session_id: "s1",
  table_code: "T1",
  requested_by_name: "Somsri",
  payload: { discount_kind: "percent", value: 10, reason: "regular" },
  reason: "regular",
  note: null,
  decided_by_name: null,
  created_at: "2026-12-09T00:00:00Z",
  decided_at: null,
  ...over,
});

let pending: object[];
beforeEach(() => {
  get.mockReset();
  post.mockReset();
  pending = [req()];
  get.mockImplementation((async () => ({ data: { success: true, data: pending } })) as never);
  post.mockResolvedValue({ data: { success: true, data: req({ status: "approved" }) } } as never);
});

describe("ApprovalsPage", () => {
  it("shows a permission message without approvals.decide", () => {
    permissions = ["approvals.request"];
    render(<ApprovalsPage />);
    expect(screen.getByRole("alert")).toHaveTextContent("ไม่มีสิทธิ์");
    expect(get).not.toHaveBeenCalled();
  });

  it("lists pending requests and approves one, then reloads", async () => {
    permissions = ["approvals.decide"];
    const user = userEvent.setup();
    render(<ApprovalsPage />);
    expect(await screen.findByText("ขอส่วนลด 10%")).toBeInTheDocument();
    expect(screen.getByText(/Somsri/)).toBeInTheDocument();
    pending = [];
    await user.click(screen.getByRole("button", { name: "อนุมัติ โต๊ะ T1" }));
    expect(post).toHaveBeenCalledWith("/pos/approval-requests/{id}/approve", {
      params: { path: { id: "r1" } },
      body: {},
    });
    await waitFor(() => expect(screen.getByText("ไม่มีคำขอที่รออนุมัติ")).toBeInTheDocument());
  });

  it("rejects with a note", async () => {
    permissions = ["approvals.decide"];
    const user = userEvent.setup();
    render(<ApprovalsPage />);
    await user.type(await screen.findByLabelText("หมายเหตุ โต๊ะ T1"), "too much");
    await user.click(screen.getByRole("button", { name: "ปฏิเสธ โต๊ะ T1" }));
    expect(post).toHaveBeenCalledWith("/pos/approval-requests/{id}/reject", {
      params: { path: { id: "r1" } },
      body: { note: "too much" },
    });
  });

  it("shows why an approval failed and keeps the row", async () => {
    permissions = ["approvals.decide"];
    post.mockResolvedValue({
      error: { error: { code: "SESSION_NOT_OPEN" } },
    } as never);
    const user = userEvent.setup();
    render(<ApprovalsPage />);
    await user.click(await screen.findByRole("button", { name: "อนุมัติ โต๊ะ T1" }));
    expect(await screen.findByRole("alert")).toHaveTextContent(/ปิดไปแล้ว/);
    expect(screen.getByText("ขอส่วนลด 10%")).toBeInTheDocument();
  });
});

describe("RequestDialog", () => {
  beforeEach(() => {
    pending = [];
  });

  it("shows the caller's waiting request and lets them cancel it", async () => {
    pending = [req({ kind: "extend", payload: { minutes: 30, reason: "slow" }, reason: "slow" })];
    const user = userEvent.setup();
    render(<RequestDialog sessionId="s1" kind="extend" onClose={() => {}} />);
    expect(await screen.findByText(/รอผู้จัดการอนุมัติอยู่แล้ว: slow/)).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "ส่งคำขอ" })).not.toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "ยกเลิกคำขอ" }));
    expect(post).toHaveBeenCalledWith("/pos/approval-requests/{id}/cancel", {
      params: { path: { id: "r1" } },
    });
    expect(await screen.findByRole("button", { name: "ส่งคำขอ" })).toBeInTheDocument();
  });

  it("sends a discount request", async () => {
    const user = userEvent.setup();
    render(<RequestDialog sessionId="s1" kind="discount" onClose={() => {}} />);
    await user.type(await screen.findByLabelText("ค่าส่วนลด"), "10");
    await user.type(await screen.findByLabelText("เหตุผล"), "regular");
    await user.click(screen.getByRole("button", { name: "ส่งคำขอ" }));
    expect(post).toHaveBeenCalledWith("/pos/sessions/{id}/approval-requests", {
      params: { path: { id: "s1" } },
      body: { kind: "discount", discount_kind: "percent", value: 10, reason: "regular" },
    });
    expect(await screen.findByRole("status")).toHaveTextContent("ส่งคำขอแล้ว");
  });

  it("sends an extension request", async () => {
    const user = userEvent.setup();
    render(<RequestDialog sessionId="s1" kind="extend" onClose={() => {}} />);
    await user.type(await screen.findByLabelText("เหตุผล"), "slow kitchen");
    await user.click(screen.getByRole("button", { name: "ส่งคำขอ" }));
    expect(post).toHaveBeenCalledWith("/pos/sessions/{id}/approval-requests", {
      params: { path: { id: "s1" } },
      body: { kind: "extend", minutes: 30, reason: "slow kitchen" },
    });
  });

  it("needs a reason and does not call the API without one", async () => {
    const user = userEvent.setup();
    render(<RequestDialog sessionId="s1" kind="extend" onClose={() => {}} />);
    await user.click(await screen.findByRole("button", { name: "ส่งคำขอ" }));
    expect(screen.getByRole("alert")).toHaveTextContent("เหตุผล");
    expect(post).not.toHaveBeenCalled();
  });

  it("shows the server error", async () => {
    post.mockResolvedValue({ error: { error: { code: "REQUEST_PENDING" } } } as never);
    const user = userEvent.setup();
    render(<RequestDialog sessionId="s1" kind="extend" onClose={() => {}} />);
    await user.type(await screen.findByLabelText("เหตุผล"), "x");
    await user.click(screen.getByRole("button", { name: "ส่งคำขอ" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("รออนุมัติอยู่แล้ว");
  });
});
