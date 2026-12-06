import { describe, expect, it } from "vitest";

import { parseMoney, parseOptionalWhole, parsePercent, parseWarnings, parseWhole } from "./parse";

describe("parseWarnings", () => {
  it.each([
    ["15, 5", [15, 5]],
    ["15 5", [15, 5]],
    ["10", [10]],
    ["", []],
    ["  ", []],
  ])("%j", (raw, want) => expect(parseWarnings(raw)).toEqual(want));
  it.each(["a", "15,,5x", "-5", "0", "1.5", "1000"])("rejects %j", (raw) =>
    expect(parseWarnings(raw)).toBeNull(),
  );
});

describe("parsePercent", () => {
  it.each([
    ["100", 100],
    ["50", 50],
    ["33.33", 33.33],
    ["0", 0],
  ])("accepts %s", (raw, want) => expect(parsePercent(raw)).toBe(want));
  it.each(["101", "100.5", "-1", "1.234", "abc", ""])("rejects %j", (raw) =>
    expect(parsePercent(raw)).toBeNull(),
  );
});

describe("parseMoney and parseWhole", () => {
  it("accepts valid money", () => {
    expect(parseMoney("299")).toBe(299);
    expect(parseMoney("299.5")).toBe(299.5);
  });
  it.each(["", "1.234", "-1", "1e3", "x"])("rejects money %j", (raw) =>
    expect(parseMoney(raw)).toBeNull(),
  );
  it("parses whole numbers", () => {
    expect(parseWhole("90")).toBe(90);
    expect(parseWhole("9.5")).toBeNull();
  });
  it("treats blank as no value but junk as invalid", () => {
    expect(parseOptionalWhole("")).toBeUndefined();
    expect(parseOptionalWhole("100")).toBe(100);
    expect(parseOptionalWhole("abc")).toBeNull();
  });
});
