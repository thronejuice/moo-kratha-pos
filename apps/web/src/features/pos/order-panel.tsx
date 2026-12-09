"use client";

import { useCallback, useEffect, useState } from "react";

import { Alert, AlertDescription } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { staffTicket, useLive } from "@/lib/live";
import { api } from "@/lib/api-client";
import { errorMessage } from "@/lib/api-errors";
import type { components } from "@/lib/api/schema";

type Order = components["schemas"]["Order"];
type OrderItem = components["schemas"]["OrderItem"];
type Bill = components["schemas"]["Bill"];

const ITEM_LABELS: Record<OrderItem["status"], string> = {
  pending: "รอทำ",
  preparing: "กำลังทำ",
  ready: "พร้อมเสิร์ฟ",
  served: "เสิร์ฟแล้ว",
  cancelled: "ยกเลิก",
};

export function baht(n: number): string {
  return n.toLocaleString("th-TH", { minimumFractionDigits: 2, maximumFractionDigits: 2 });
}

/** Orders of one session with status buttons, and the running bill. `refreshKey` reloads after an outside change. */
export function OrderPanel({
  sessionId,
  canWrite,
  canCancelStarted,
  open,
  refreshKey,
  onChanged,
}: {
  sessionId: string;
  canWrite: boolean;
  canCancelStarted: boolean;
  open: boolean;
  refreshKey: number;
  onChanged: () => void;
}) {
  const [orders, setOrders] = useState<Order[]>([]);
  const [bill, setBill] = useState<Bill | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [cancelling, setCancelling] = useState<string | null>(null);
  const [reason, setReason] = useState("");

  const load = useCallback(async () => {
    const [o, b] = await Promise.all([
      api.GET("/pos/sessions/{id}/orders", { params: { path: { id: sessionId } } }),
      api.GET("/pos/sessions/{id}/bill", { params: { path: { id: sessionId } } }),
    ]);
    if (o.error || !o.data) return setError(errorMessage(o.error));
    if (b.error || !b.data) return setError(errorMessage(b.error));
    setError(null);
    setOrders(o.data.data);
    setBill(b.data.data);
  }, [sessionId]);

  const pollMs = useLive(staffTicket, load);

  useEffect(() => {
    const t = setTimeout(() => void load(), 0);
    const poll = setInterval(() => void load(), pollMs);
    return () => {
      clearTimeout(t);
      clearInterval(poll);
    };
  }, [load, refreshKey, pollMs]);

  async function advance(item: OrderItem) {
    const next = item.status === "pending" ? "preparing" : "served";
    const res = await api.PATCH("/pos/order-items/{id}/status", {
      params: { path: { id: item.id } },
      body: { status: next },
    });
    if (res.error) setError(errorMessage(res.error));
    await load();
    onChanged();
  }

  async function cancel(item: OrderItem) {
    const res = await api.POST("/pos/order-items/{id}/cancel", {
      params: { path: { id: item.id } },
      body: reason.trim() ? { reason } : {},
    });
    if (res.error) return setError(errorMessage(res.error));
    setCancelling(null);
    setReason("");
    await load();
    onChanged();
  }

  return (
    <section aria-label="ออเดอร์และบิล" className="flex flex-col gap-3">
      {error && (
        <Alert variant="destructive" role="alert">
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      )}
      <h3 className="font-medium">ออเดอร์</h3>
      {orders.length === 0 && <p className="text-muted-foreground text-sm">ยังไม่มีออเดอร์</p>}
      <ul className="flex flex-col gap-3">
        {orders.map((o) => (
          <li key={o.id} className="rounded-md border p-2" aria-label={`ออเดอร์ ${o.order_number}`}>
            <p className="text-muted-foreground mb-1 text-xs">{o.order_number}</p>
            <ul className="flex flex-col gap-1">
              {o.items.map((it) => (
                <li key={it.id} className="flex flex-wrap items-center gap-2 text-sm">
                  <span
                    className={
                      it.status === "cancelled" ? "flex-1 line-through opacity-60" : "flex-1"
                    }
                  >
                    {it.name} × {it.quantity}
                    {it.pricing_type === "extra" && (
                      <span className="text-muted-foreground"> · {baht(it.line_total)}</span>
                    )}
                  </span>
                  <Badge variant="outline">{ITEM_LABELS[it.status]}</Badge>
                  {canWrite && it.status !== "served" && it.status !== "cancelled" && (
                    <Button
                      size="sm"
                      variant="outline"
                      aria-label={`${it.status === "pending" ? "เริ่มทำ" : "เสิร์ฟแล้ว"} ${it.name}`}
                      onClick={() => void advance(it)}
                    >
                      {it.status === "pending" ? "เริ่มทำ" : "เสิร์ฟแล้ว"}
                    </Button>
                  )}
                  {open &&
                    canWrite &&
                    it.status !== "cancelled" &&
                    (it.status === "pending" || canCancelStarted) && (
                      <Button
                        size="sm"
                        variant="outline"
                        aria-label={`ยกเลิก ${it.name}`}
                        onClick={() => {
                          if (it.status === "pending") void cancel(it);
                          else {
                            setCancelling(it.id);
                            setReason("");
                          }
                        }}
                      >
                        ยกเลิก
                      </Button>
                    )}
                  {cancelling === it.id && (
                    <form
                      className="flex w-full gap-2"
                      onSubmit={(e) => {
                        e.preventDefault();
                        void cancel(it);
                      }}
                    >
                      <Input
                        aria-label="เหตุผลที่ยกเลิก"
                        value={reason}
                        onChange={(e) => setReason(e.target.value)}
                      />
                      <Button
                        type="submit"
                        size="sm"
                        variant="destructive"
                        disabled={!reason.trim()}
                      >
                        ยืนยัน
                      </Button>
                    </form>
                  )}
                </li>
              ))}
            </ul>
          </li>
        ))}
      </ul>

      {bill && (
        <div className="flex flex-col gap-1 border-t pt-3" aria-label="บิล">
          <h3 className="font-medium">บิลปัจจุบัน</h3>
          <ul className="text-sm">
            {bill.lines.map((l, i) => (
              <li key={i} className="flex justify-between gap-2">
                <span>
                  {l.description} × {l.quantity}
                </span>
                <span className="tabular-nums">{baht(l.amount)}</span>
              </li>
            ))}
          </ul>
          {bill.discount > 0 && (
            <p className="flex justify-between text-sm">
              <span>ส่วนลด{bill.discount_info ? ` (${bill.discount_info.reason})` : ""}</span>
              <span className="tabular-nums">-{baht(bill.discount)}</span>
            </p>
          )}
          {bill.service_charge > 0 && (
            <p className="flex justify-between text-sm">
              <span>ค่าบริการ {bill.service_charge_rate}%</span>
              <span className="tabular-nums">{baht(bill.service_charge)}</span>
            </p>
          )}
          {bill.rounding_adjustment !== 0 && (
            <p className="flex justify-between text-sm">
              <span>ปัดเศษ</span>
              <span className="tabular-nums">{baht(bill.rounding_adjustment)}</span>
            </p>
          )}
          <p className="flex justify-between text-lg font-semibold">
            <span>รวมทั้งสิ้น</span>
            <span className="tabular-nums" data-testid="bill-total">
              {baht(bill.total)}
            </span>
          </p>
          <p className="text-muted-foreground text-xs">
            ราคารวม VAT {bill.vat_rate}% แล้ว (VAT {baht(bill.vat_included)})
          </p>
        </div>
      )}
    </section>
  );
}
