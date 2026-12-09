import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { api } from "@/lib/api-client";

import { AuditPage } from "./audit-page";

vi.mock("@/features/auth/auth-provider", () => ({ useAuth: () => ({ can: () => true }) }));
vi.mock("@/lib/api-client", () => ({ api: { GET: vi.fn() } }));
const get = vi.mocked(api.GET);

const log = {
  id: "a1",
  restaurant_id: "r1",
  actor_user_id: "u1",
  actor_name: "Nok",
  action: "session.close",
  entity_type: "dining_session",
  created_at: "2026-03-05T10:00:00Z",
};

const query = () => (get.mock.lastCall as unknown as [string, { params: { query: object } }])[1];

describe("AuditPage", () => {
  it("filters by day and by the person clicked", async () => {
    get.mockResolvedValue({
      data: { data: [log], meta: { total: 1, limit: 25, offset: 0 } },
    } as never);
    render(<AuditPage />);

    fireEvent.click(await screen.findByRole("button", { name: "Nok" }));
    fireEvent.change(screen.getByLabelText("ตั้งแต่วันที่"), { target: { value: "2026-03-05" } });
    await waitFor(() =>
      expect(query().params.query).toMatchObject({ actor_user_id: "u1", from: "2026-03-05" }),
    );

    fireEvent.click(screen.getByRole("button", { name: /เลิกกรอง/ }));
    await waitFor(() =>
      expect(query().params.query).toMatchObject({ actor_user_id: undefined, from: "2026-03-05" }),
    );
  });
});
