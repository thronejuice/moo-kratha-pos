import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, expect, it, vi } from "vitest";

import { customerApi } from "@/lib/customer-client";

import { PushPrompt } from "./push-prompt";

vi.mock("@/lib/customer-client", () => ({ customerApi: { GET: vi.fn(), POST: vi.fn() } }));

const json = { endpoint: "https://fcm.googleapis.com/x", keys: { p256dh: "p", auth: "a" } };
const subscribe = vi.fn(() => Promise.resolve({ toJSON: () => json }));

beforeEach(() => {
  vi.stubGlobal("PushManager", class {});
  vi.stubGlobal("Notification", { requestPermission: () => Promise.resolve("granted") });
  Object.defineProperty(navigator, "serviceWorker", {
    configurable: true,
    value: { register: vi.fn(), ready: Promise.resolve({ pushManager: { subscribe } }) },
  });
  vi.mocked(customerApi.GET).mockResolvedValue({
    data: { data: { enabled: true, public_key: "KEY" } },
  } as never);
  vi.mocked(customerApi.POST).mockResolvedValue({ response: { ok: true } } as never);
});
afterEach(() => {
  vi.unstubAllGlobals();
  Reflect.deleteProperty(navigator, "serviceWorker");
});

it("subscribes with the server's key and sends the subscription", async () => {
  render(<PushPrompt />);
  await userEvent.click(await screen.findByRole("button", { name: "รับการแจ้งเตือนเวลา" }));
  expect(await screen.findByText("เปิดการแจ้งเตือนเวลาแล้ว")).toBeInTheDocument();
  expect(subscribe).toHaveBeenCalledWith({ userVisibleOnly: true, applicationServerKey: "KEY" });
  expect(customerApi.POST).toHaveBeenCalledWith("/customer/push", { body: json });
});

it("offers nothing when the server has push off", async () => {
  vi.mocked(customerApi.GET).mockResolvedValue({
    data: { data: { enabled: false, public_key: "" } },
  } as never);
  const { container } = render(<PushPrompt />);
  await vi.waitFor(() => expect(customerApi.GET).toHaveBeenCalled());
  expect(container).toBeEmptyDOMElement();
});
