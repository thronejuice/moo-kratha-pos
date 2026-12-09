import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { selectBranchSession } from "@/lib/auth/session";

import { BRANCH_CHOSEN_KEY, BranchPicker, BranchSwitcher } from "./branch";

const reload = vi.fn();
vi.mock("@/lib/auth/session", () => ({ selectBranchSession: vi.fn() }));
const selectBranch = vi.mocked(selectBranchSession);

const branches = [
  { id: "b1", name: "สาขาสยาม" },
  { id: "b2", name: "สาขาอารีย์" },
];

beforeEach(() => {
  selectBranch.mockReset();
  reload.mockReset();
  sessionStorage.clear();
  vi.stubGlobal("location", { reload });
});

describe("BranchPicker", () => {
  it("lists the branches and switches to the chosen one", async () => {
    selectBranch.mockResolvedValue(null);
    render(<BranchPicker branches={branches} />);
    await userEvent.click(screen.getByRole("button", { name: "สาขาอารีย์" }));
    expect(selectBranch).toHaveBeenCalledWith("b2");
    expect(sessionStorage.getItem(BRANCH_CHOSEN_KEY)).toBe("1");
    expect(reload).toHaveBeenCalled();
  });

  it("shows the server message and does not reload on failure", async () => {
    selectBranch.mockResolvedValue("no");
    render(<BranchPicker branches={branches} />);
    await userEvent.click(screen.getByRole("button", { name: "สาขาสยาม" }));
    expect(await screen.findByRole("alert")).toBeInTheDocument();
    expect(reload).not.toHaveBeenCalled();
    expect(sessionStorage.getItem(BRANCH_CHOSEN_KEY)).toBeNull();
  });
});

describe("BranchSwitcher", () => {
  it("shows the current branch and switches when another is picked", async () => {
    selectBranch.mockResolvedValue(null);
    render(<BranchSwitcher branches={branches} current="b1" />);
    const picker = screen.getByLabelText("สาขา");
    expect(picker).toHaveValue("b1");
    await userEvent.selectOptions(picker, "b2");
    expect(selectBranch).toHaveBeenCalledWith("b2");
    expect(reload).toHaveBeenCalled();
  });
});
