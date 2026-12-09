"use client";

import { Button } from "@/components/ui/button";
import type { components } from "@/lib/api/schema";

type Call = components["schemas"]["CustomerSession"]["calls"][number];

const BUTTONS = [
  { reason: "staff", label: "เรียกพนักงาน", waiting: "เรียกแล้ว รอพนักงาน…" },
  { reason: "bill", label: "ขอเช็คบิล", waiting: "ขอบิลแล้ว รอพนักงาน…" },
] as const;

/** Two buttons in the page header. A call that waits, or was just answered, is shown instead of the button. */
export function CallStaff({
  calls,
  onCall,
}: {
  calls: Call[];
  onCall: (reason: "staff" | "bill") => void;
}) {
  return (
    <div className="grid grid-cols-2 gap-2">
      {BUTTONS.map((b) => {
        const call = calls.find((c) => c.reason === b.reason);
        return (
          <Button
            key={b.reason}
            variant="outline"
            className="h-auto min-h-10 py-1.5 whitespace-normal"
            disabled={call !== undefined}
            onClick={() => onCall(b.reason)}
          >
            {call ? (call.acknowledged ? "พนักงานรับทราบแล้ว" : b.waiting) : b.label}
          </Button>
        );
      })}
    </div>
  );
}
