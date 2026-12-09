import { render, screen } from "@testing-library/react";
import { beforeEach, expect, test, vi } from "vitest";

import { StaffScreen } from "./staff-screen";

const replace = vi.fn();
let mustChange = false;
let branches = [{ id: "b1", name: "สาขาสยาม" }];
vi.mock("next/navigation", () => ({ useRouter: () => ({ replace }) }));
vi.mock("./auth-provider", () => ({
  useAuth: () => ({
    status: "authenticated",
    user: { must_change_password: mustChange, branches },
    can: () => true,
  }),
}));

beforeEach(() => {
  replace.mockReset();
  mustChange = false;
  branches = [{ id: "b1", name: "สาขาสยาม" }];
  sessionStorage.clear();
});

test("a user who must change the password is sent to the account page, not the screen", () => {
  mustChange = true;
  render(
    <StaffScreen path="/kitchen" permission="orders.read" denied="no">
      screen
    </StaffScreen>,
  );
  expect(replace).toHaveBeenCalledWith("/admin/account");
  expect(screen.queryByText("screen")).not.toBeInTheDocument();
});

test("others see the screen", () => {
  render(
    <StaffScreen path="/kitchen" permission="orders.read" denied="no">
      screen
    </StaffScreen>,
  );
  expect(replace).not.toHaveBeenCalled();
  expect(screen.getByText("screen")).toBeInTheDocument();
});

test("someone with several branches chooses one before the screen opens", () => {
  branches = [
    { id: "b1", name: "สาขาสยาม" },
    { id: "b2", name: "สาขาอารีย์" },
  ];
  render(
    <StaffScreen path="/kitchen" permission="orders.read" denied="no">
      screen
    </StaffScreen>,
  );
  expect(screen.getByRole("button", { name: "สาขาอารีย์" })).toBeInTheDocument();
  expect(screen.queryByText("screen")).not.toBeInTheDocument();
});
