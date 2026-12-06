import { describe, expect, it } from "vitest";

import { formatCountdown, secondsLeft } from "./pos-types";

describe("formatCountdown", () => {
  it("formats minutes and hours", () => {
    expect(formatCountdown(0)).toBe("0:00");
    expect(formatCountdown(65)).toBe("1:05");
    expect(formatCountdown(5400)).toBe("1:30:00");
    expect(formatCountdown(-10)).toBe("0:00");
  });
});

describe("secondsLeft", () => {
  it("counts down from the server clock, ignoring the device clock", () => {
    const serverTime = "2026-12-06T11:00:00Z";
    const expires = "2026-12-06T11:10:00Z";
    // The device clock is wildly off (year 2000) but only the time elapsed since the fetch matters.
    expect(secondsLeft(expires, serverTime, 946684800000, 946684800000)).toBe(600);
    expect(secondsLeft(expires, serverTime, 946684800000, 946684800000 + 90_000)).toBe(510);
    expect(secondsLeft(expires, serverTime, 0, 3_600_000)).toBe(0);
  });
});
