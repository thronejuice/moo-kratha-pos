"use client";

import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import type { components } from "@/lib/api/schema";

export type GuestType = components["schemas"]["GuestType"];

/** Head count inputs, one per guest type. Values are kept as strings so the field can be emptied while typing. */
export function GuestCounts({
  types,
  counts,
  onChange,
}: {
  types: GuestType[];
  counts: Record<string, string>;
  onChange: (next: Record<string, string>) => void;
}) {
  return (
    <fieldset className="flex flex-col gap-2">
      <legend className="mb-1 text-sm font-medium">จำนวนลูกค้า</legend>
      {types.map((g) => {
        const hint =
          g.min_height_cm != null || g.max_height_cm != null
            ? ` (${g.min_height_cm ?? 0}–${g.max_height_cm ?? "ขึ้นไป"} ซม.)`
            : "";
        return (
          <div key={g.id} className="flex items-center gap-3">
            <Label htmlFor={`guest-${g.id}`} className="flex-1">
              {g.name}
              <span className="text-muted-foreground">{hint}</span>
            </Label>
            <Input
              id={`guest-${g.id}`}
              className="w-24"
              inputMode="numeric"
              value={counts[g.id] ?? ""}
              onChange={(e) => onChange({ ...counts, [g.id]: e.target.value })}
            />
          </div>
        );
      })}
    </fieldset>
  );
}

/** Turn the string inputs into API guests. Returns null when nothing valid was entered. */
export function toGuestInputs(
  counts: Record<string, string>,
): { guest_type_id: string; count: number }[] | null {
  const out: { guest_type_id: string; count: number }[] = [];
  for (const [id, raw] of Object.entries(counts)) {
    if (raw.trim() === "" || raw.trim() === "0") continue;
    if (!/^\d+$/.test(raw.trim())) return null;
    const n = Number(raw);
    if (n < 1 || n > 500) return null;
    out.push({ guest_type_id: id, count: n });
  }
  return out.length > 0 ? out : null;
}
