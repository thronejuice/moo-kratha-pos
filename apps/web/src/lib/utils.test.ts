import { afterEach, expect, it, vi } from "vitest";

import { newKey } from "./utils";

afterEach(() => vi.restoreAllMocks());

it("makes a version 4 UUID even where randomUUID is missing", () => {
  const real = crypto.randomUUID;
  Object.defineProperty(crypto, "randomUUID", { value: undefined, configurable: true });
  const a = newKey();
  const b = newKey();
  Object.defineProperty(crypto, "randomUUID", { value: real, configurable: true });
  expect(a).toMatch(/^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/);
  expect(a).not.toBe(b);
});
