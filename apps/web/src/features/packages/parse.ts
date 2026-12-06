/** Parse "15, 5" into [15, 5]. Returns null for anything that is not a list of positive integers. */
export function parseWarnings(raw: string): number[] | null {
  const text = raw.trim();
  if (text === "") return [];
  const parts = text.split(/[\s,]+/);
  if (!parts.every((p) => /^\d{1,3}$/.test(p))) return null;
  const nums = parts.map(Number);
  return nums.every((n) => n >= 1) ? nums : null;
}

/** Non-negative whole number, or null when the text is not one. */
export function parseWhole(raw: string): number | null {
  return /^\d{1,7}$/.test(raw.trim()) ? Number(raw) : null;
}

/** Percentage 0–100 with at most two decimals, or null. */
export function parsePercent(raw: string): number | null {
  const v = raw.trim();
  if (!/^\d{1,3}(\.\d{1,2})?$/.test(v)) return null;
  const n = Number(v);
  return n <= 100 ? n : null;
}

/** Money with at most two decimals, or null. */
export function parseMoney(raw: string): number | null {
  const v = raw.trim();
  return /^\d{1,7}(\.\d{1,2})?$/.test(v) ? Number(v) : null;
}

/** Optional whole number: "" -> undefined (no value), junk -> null (invalid). */
export function parseOptionalWhole(raw: string): number | undefined | null {
  if (raw.trim() === "") return undefined;
  return parseWhole(raw);
}
