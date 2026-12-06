import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import type { components } from "@/lib/api/schema";

import { formatClock } from "../pos/pos-types";
import { ITEM_STATUS_LABELS } from "./messages";

type Order = components["schemas"]["CustomerOrder"];

export function OrdersView({
  orders,
  nowMs,
  cancelWindowSeconds,
  canCancel,
  onCancel,
}: {
  orders: Order[];
  nowMs: number;
  cancelWindowSeconds: number;
  canCancel: boolean;
  onCancel: (itemId: string, name: string) => void;
}) {
  if (orders.length === 0) {
    return <p className="text-muted-foreground py-6 text-center">ยังไม่มีออเดอร์ของโต๊ะนี้</p>;
  }
  // newest first: what a guest just sent is what they want to check
  const list = [...orders].reverse();
  return (
    <ul className="flex flex-col gap-3">
      {list.map((o) => (
        <li
          key={o.order_number}
          aria-label={`ออเดอร์ ${o.order_number}`}
          className="flex flex-col gap-1 rounded-lg border p-3"
        >
          <p className="text-muted-foreground text-xs">
            {o.order_number} · {formatClock(o.created_at)}
            {o.source === "qr" ? " · สั่งผ่าน QR" : " · พนักงานสั่ง"}
          </p>
          <ul className="flex flex-col gap-1">
            {o.items.map((it) => {
              const fresh =
                o.source === "qr" &&
                it.status === "pending" &&
                nowMs - new Date(o.created_at).getTime() <= cancelWindowSeconds * 1000;
              return (
                <li key={it.id} className="flex items-center gap-2">
                  <span className={it.status === "cancelled" ? "flex-1 line-through" : "flex-1"}>
                    {it.name} × {it.quantity}
                  </span>
                  <Badge variant={it.status === "served" ? "secondary" : "outline"}>
                    {ITEM_STATUS_LABELS[it.status]}
                  </Badge>
                  {canCancel && fresh && (
                    <Button
                      size="sm"
                      variant="outline"
                      aria-label={`ยกเลิก ${it.name}`}
                      onClick={() => onCancel(it.id, it.name)}
                    >
                      ยกเลิก
                    </Button>
                  )}
                </li>
              );
            })}
          </ul>
          {o.note && <p className="text-muted-foreground text-sm">หมายเหตุ: {o.note}</p>}
        </li>
      ))}
    </ul>
  );
}
