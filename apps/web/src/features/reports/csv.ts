export type Cell = string | number;

/** One CSV line per row. Text that a spreadsheet would run as a formula is prefixed with an apostrophe. */
export function toCsv(rows: Cell[][]): string {
  const cell = (v: Cell) => {
    if (typeof v === "number") return String(v);
    const safe = /^[=+\-@\t\r]/.test(v) ? `'${v}` : v;
    return /[",\r\n]/.test(safe) ? `"${safe.replaceAll('"', '""')}"` : safe;
  };
  return rows.map((r) => r.map(cell).join(",")).join("\r\n");
}

export function downloadCsv(name: string, rows: Cell[][]) {
  // The byte order mark makes Excel read Thai text as UTF-8.
  const url = URL.createObjectURL(new Blob(["﻿", toCsv(rows)], { type: "text/csv;charset=utf-8" }));
  const a = document.createElement("a");
  a.href = url;
  a.download = name;
  a.click();
  URL.revokeObjectURL(url);
}
