import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { api } from "@/lib/api-client";

import { BRANCH_CHOSEN_KEY, BranchPicker, BranchSwitcher } from "./branch";

const reload = vi.fn();
vi.mock("@/lib/api-client", () => ({ api: { POST: vi.fn() } }));
vi.mock("@/lib/auth/session", () => ({ setSession: vi.fn() }));
const post = vi.mocked(api.POST);

const branches = [
  { id: "b1", name: "สาขาสยาม" },
  { id: "b2", name: "สาขาอารีย์" },
];

beforeEach(() => {
  post.mockReset();
  reload.mockReset();
  sessionStorage.clear();
  vi.stubGlobal("location", { reload });
});

describe("BranchPicker", () => {
  it("lists the branches and switches to the chosen one", async () => {
    post.mockResolvedValue({ data: { data: { access_token: "t", user: {} } } } as never);
    render(<BranchPicker branches={branches} />);
    await userEvent.click(screen.getByRole("button", { name: "สาขาอารีย์" }));
    expect(post).toHaveBeenCalledWith("/auth/select-branch", { body: { branch_id: "b2" } });
    expect(sessionStorage.getItem(BRANCH_CHOSEN_KEY)).toBe("1");
    expect(reload).toHaveBeenCalled();
  });

  it("shows the server message and does not reload on failure", async () => {
    post.mockResolvedValue({
      error: { success: false, error: { code: "BRANCH_FORBIDDEN", message: "no" } },
    } as never);
    render(<BranchPicker branches={branches} />);
    await userEvent.click(screen.getByRole("button", { name: "สาขาสยาม" }));
    expect(await screen.findByRole("alert")).toBeInTheDocument();
    expect(reload).not.toHaveBeenCalled();
    expect(sessionStorage.getItem(BRANCH_CHOSEN_KEY)).toBeNull();
  });
});

describe("BranchSwitcher", () => {
  it("shows the current branch and switches when another is picked", async () => {
    post.mockResolvedValue({ data: { data: { access_token: "t", user: {} } } } as never);
    render(<BranchSwitcher branches={branches} current="b1" />);
    const select = screen.getByLabelText("สาขา");
    expect(select).toHaveValue("b1");
    await userEvent.selectOptions(select, "b2");
    expect(post).toHaveBeenCalledWith("/auth/select-branch", { body: { branch_id: "b2" } });
    expect(reload).toHaveBeenCalled();
  });
});
