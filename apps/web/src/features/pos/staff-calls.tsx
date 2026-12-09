"use client";

import { Button } from "@/components/ui/button";
import { formatClock } from "@/features/pos/pos-types";

export type StaffCall = {
  id: string;
  session_id: string;
  table_code: string;
  reason: "staff" | "bill";
  created_at: string;
};

export const CALL_LABELS = { staff: "เรียกพนักงาน", bill: "ขอเช็คบิล" } as const;

/** Guests who asked for staff or the bill and have not been answered yet. */
export function StaffCalls({
  calls,
  canAcknowledge,
  onAcknowledge,
}: {
  calls: StaffCall[];
  canAcknowledge: boolean;
  onAcknowledge: (id: string) => void;
}) {
  if (calls.length === 0) return null;
  return (
    <section aria-label="ลูกค้าเรียก" className="rounded-lg border-2 border-red-500 bg-red-50 p-3">
      <ul className="flex flex-col gap-2">
        {calls.map((c) => (
          <li key={c.id} className="flex items-center gap-3 text-lg">
            <span className="flex-1 font-semibold">
              โต๊ะ {c.table_code} {CALL_LABELS[c.reason]}
            </span>
            <span className="text-muted-foreground tabular-nums">{formatClock(c.created_at)}</span>
            {canAcknowledge && (
              <Button size="sm" onClick={() => onAcknowledge(c.id)}>
                รับทราบ
              </Button>
            )}
          </li>
        ))}
      </ul>
    </section>
  );
}
