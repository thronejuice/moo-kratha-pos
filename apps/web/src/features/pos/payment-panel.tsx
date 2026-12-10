"use client";

import Link from "next/link";
import { useCallback, useEffect, useState } from "react";

import { Alert, AlertDescription } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { RequestDialog } from "@/features/approvals/request-dialog";
import { useAuth } from "@/features/auth/auth-provider";
import { NativeSelect } from "@/features/users/native-select";
import { api } from "@/lib/api-client";
import { errorMessage } from "@/lib/api-errors";
import type { components } from "@/lib/api/schema";

import { baht } from "./order-panel";

type Bill = components["schemas"]["Bill"];
type Payment = components["schemas"]["Payment"];

const METHOD_LABELS = { cash: "เงินสด", transfer: "โอนเงิน" } as const;

function parseMoney(raw: string): number | null {
  if (!/^\d+(\.\d{1,2})?$/.test(raw.trim())) return null;
  const n = Number(raw);
  return n > 0 ? n : null;
}

/** Request payment, discount, take money, void, and close the table. Which parts show depends on permissions. */
export function PaymentPanel({
  sessionId,
  status,
  onChanged,
}: {
  sessionId: string;
  status: string;
  onChanged: () => void;
}) {
  const { can } = useAuth();
  const [bill, setBill] = useState<Bill | null>(null);
  const [payments, setPayments] = useState<Payment[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [method, setMethod] = useState<"cash" | "transfer">("cash");
  const [received, setReceived] = useState("");
  const [reference, setReference] = useState("");
  const [kind, setKind] = useState<"amount" | "percent">("percent");
  const [value, setValue] = useState("");
  const [reason, setReason] = useState("");
  const [voiding, setVoiding] = useState<string | null>(null);
  const [voidReason, setVoidReason] = useState("");
  const [asking, setAsking] = useState(false);

  const canRead = can("payments.read");
  const canWrite = can("payments.write");

  const load = useCallback(async () => {
    const b = await api.GET("/pos/sessions/{id}/bill", { params: { path: { id: sessionId } } });
    if (b.error || !b.data) return setError(errorMessage(b.error));
    setBill(b.data.data);
    if (canRead) {
      const p = await api.GET("/pos/sessions/{id}/payments", {
        params: { path: { id: sessionId } },
      });
      if (p.error || !p.data) return setError(errorMessage(p.error));
      setPayments(p.data.data);
    }
  }, [sessionId, canRead]);

  useEffect(() => {
    const t = setTimeout(() => void load(), 0);
    return () => clearTimeout(t);
  }, [load, status]);

  async function act(call: () => Promise<{ error?: unknown }>) {
    setBusy(true);
    setError(null);
    const res = await call();
    setBusy(false);
    if (res.error) return setError(errorMessage(res.error));
    await load();
    onChanged();
  }

  if (!canRead && !canWrite) return null;

  if (status === "completed") {
    return (
      <section aria-label="การชำระเงิน" className="border-t pt-3">
        <Link href={`/admin/pos/receipt/${sessionId}`} className="text-sm underline">
          ดูและพิมพ์ใบเสร็จ
        </Link>
      </section>
    );
  }
  if (status !== "active" && status !== "payment_pending") return null;

  const pending = status === "payment_pending";
  const paidOnce = payments.some((p) => p.status === "paid");
  const remaining = bill?.remaining ?? 0;
  const receivedNum =
    method === "cash" ? (received.trim() === "" ? remaining : parseMoney(received)) : null;
  const change = receivedNum != null && receivedNum >= remaining ? receivedNum - remaining : null;

  return (
    <section aria-label="การชำระเงิน" className="flex flex-col gap-3 border-t pt-3">
      <h3 className="font-medium">ชำระเงิน</h3>
      {error && (
        <Alert variant="destructive" role="alert">
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      )}

      {!pending && canWrite && (
        <Button
          variant="outline"
          disabled={busy}
          onClick={() =>
            void act(() =>
              api.POST("/pos/sessions/{id}/request-payment", {
                params: { path: { id: sessionId } },
              }),
            )
          }
        >
          เรียกเก็บเงิน
        </Button>
      )}

      {pending && bill && (
        <>
          {bill.discount_info && (
            <p className="flex items-center gap-2 text-sm">
              <Badge variant="secondary">ส่วนลด</Badge>
              {bill.discount_info.kind === "percent"
                ? `${bill.discount_info.value}%`
                : `${baht(bill.discount_info.value)} บาท`}{" "}
              — {bill.discount_info.reason}
              {can("payments.discount") && !paidOnce && (
                <Button
                  size="sm"
                  variant="outline"
                  disabled={busy}
                  onClick={() =>
                    void act(() =>
                      api.DELETE("/pos/sessions/{id}/discount", {
                        params: { path: { id: sessionId } },
                      }),
                    )
                  }
                >
                  ลบส่วนลด
                </Button>
              )}
            </p>
          )}

          {can("payments.discount") && !paidOnce && (
            <form
              className="flex flex-wrap items-end gap-2"
              aria-label="ส่วนลด"
              onSubmit={(e) => {
                e.preventDefault();
                const v = parseMoney(value);
                if (v == null) return setError("ส่วนลดต้องเป็นตัวเลขมากกว่า 0 (ทศนิยมไม่เกิน 2 ตำแหน่ง)");
                void act(async () => {
                  const res = await api.PUT("/pos/sessions/{id}/discount", {
                    params: { path: { id: sessionId } },
                    body: { kind, value: v, reason },
                  });
                  if (!res.error) {
                    setValue("");
                    setReason("");
                  }
                  return res;
                });
              }}
            >
              <div className="flex flex-col gap-1">
                <Label htmlFor="disc-kind">ประเภทส่วนลด</Label>
                <NativeSelect
                  id="disc-kind"
                  value={kind}
                  onChange={(e) => setKind(e.target.value as "amount" | "percent")}
                >
                  <option value="percent">เปอร์เซ็นต์ (%)</option>
                  <option value="amount">จำนวนเงิน (บาท)</option>
                </NativeSelect>
              </div>
              <div className="flex flex-col gap-1">
                <Label htmlFor="disc-value">ค่าส่วนลด</Label>
                <Input
                  id="disc-value"
                  className="w-24"
                  inputMode="decimal"
                  value={value}
                  onChange={(e) => setValue(e.target.value)}
                />
              </div>
              <div className="flex flex-1 flex-col gap-1">
                <Label htmlFor="disc-reason">เหตุผลส่วนลด</Label>
                <Input
                  id="disc-reason"
                  value={reason}
                  onChange={(e) => setReason(e.target.value)}
                />
              </div>
              <Button
                type="submit"
                size="sm"
                variant="outline"
                disabled={busy || !value.trim() || !reason.trim()}
              >
                ใช้ส่วนลด
              </Button>
            </form>
          )}

          {!can("payments.discount") && can("approvals.request") && !paidOnce && (
            <div>
              <Button size="sm" variant="outline" onClick={() => setAsking(true)}>
                ขออนุมัติส่วนลด
              </Button>
              {asking && (
                <RequestDialog
                  sessionId={sessionId}
                  kind="discount"
                  onClose={() => setAsking(false)}
                />
              )}
            </div>
          )}

          {payments.length > 0 && (
            <ul className="flex flex-col gap-1 text-sm" aria-label="รายการชำระเงิน">
              {payments.map((p) => (
                <li key={p.id} className="flex flex-wrap items-center gap-2">
                  <span className={p.status === "voided" ? "line-through opacity-60" : ""}>
                    {METHOD_LABELS[p.method]} {baht(p.amount)}
                    {p.reference ? ` (${p.reference})` : ""}
                  </span>
                  <Badge variant="outline">{p.status === "paid" ? "ชำระแล้ว" : "ยกเลิก"}</Badge>
                  {p.status === "paid" && can("payments.void") && (
                    <Button
                      size="sm"
                      variant="outline"
                      aria-label={`ยกเลิกการชำระ ${baht(p.amount)}`}
                      onClick={() => {
                        setVoiding(p.id);
                        setVoidReason("");
                      }}
                    >
                      ยกเลิกการชำระ
                    </Button>
                  )}
                  {voiding === p.id && (
                    <form
                      className="flex w-full gap-2"
                      onSubmit={(e) => {
                        e.preventDefault();
                        void act(async () => {
                          const res = await api.POST("/pos/payments/{id}/void", {
                            params: { path: { id: p.id } },
                            body: { reason: voidReason },
                          });
                          if (!res.error) setVoiding(null);
                          return res;
                        });
                      }}
                    >
                      <Input
                        aria-label="เหตุผลที่ยกเลิกการชำระ"
                        value={voidReason}
                        onChange={(e) => setVoidReason(e.target.value)}
                      />
                      <Button
                        type="submit"
                        size="sm"
                        variant="destructive"
                        disabled={busy || !voidReason.trim()}
                      >
                        ยืนยัน
                      </Button>
                    </form>
                  )}
                </li>
              ))}
            </ul>
          )}

          {canWrite && remaining > 0 && (
            <form
              className="contents"
              aria-label="รับชำระเงิน"
              onSubmit={(e) => {
                e.preventDefault();
                if (method === "cash" && (receivedNum == null || receivedNum < remaining)) {
                  return setError("เงินที่รับมาน้อยกว่ายอดที่ต้องชำระ");
                }
                void act(async () => {
                  const res = await api.POST("/pos/sessions/{id}/payments", {
                    params: { path: { id: sessionId } },
                    body:
                      method === "cash"
                        ? { method, received: receivedNum ?? undefined }
                        : { method, reference: reference.trim() || undefined },
                  });
                  if (!res.error) {
                    setReceived("");
                    setReference("");
                  }
                  return res;
                });
              }}
            >
              <div className="flex gap-2" role="group" aria-label="ช่องทางชำระ">
                {(["cash", "transfer"] as const).map((m) => (
                  <Button
                    key={m}
                    type="button"
                    size="sm"
                    variant={method === m ? "default" : "outline"}
                    onClick={() => setMethod(m)}
                  >
                    {METHOD_LABELS[m]}
                  </Button>
                ))}
              </div>
              {method === "cash" ? (
                <div className="flex flex-col gap-1">
                  <Label htmlFor="pay-received">รับเงินมา (บาท)</Label>
                  <Input
                    id="pay-received"
                    inputMode="decimal"
                    placeholder={String(remaining)}
                    value={received}
                    onChange={(e) => setReceived(e.target.value)}
                  />
                  {change != null && <p className="text-sm">เงินทอน {baht(change)} บาท</p>}
                </div>
              ) : (
                <div className="flex flex-col gap-1">
                  <Label htmlFor="pay-ref">เลขอ้างอิง (ถ้ามี)</Label>
                  <Input
                    id="pay-ref"
                    value={reference}
                    onChange={(e) => setReference(e.target.value)}
                  />
                </div>
              )}
              <div className="bg-popover sticky bottom-0 -mx-4 border-t px-4 py-2">
                <Button type="submit" className="w-full" disabled={busy}>
                  รับชำระ {baht(remaining)} บาท
                </Button>
              </div>
            </form>
          )}

          <div className="flex flex-wrap gap-2">
            {canWrite && remaining <= 0 && (
              <Button
                disabled={busy}
                onClick={() =>
                  void act(() =>
                    api.POST("/pos/sessions/{id}/close", { params: { path: { id: sessionId } } }),
                  )
                }
              >
                ปิดโต๊ะ
              </Button>
            )}
            {canWrite && !paidOnce && (
              <Button
                variant="outline"
                disabled={busy}
                onClick={() =>
                  void act(() =>
                    api.POST("/pos/sessions/{id}/resume", { params: { path: { id: sessionId } } }),
                  )
                }
              >
                กลับไปสั่งเพิ่ม
              </Button>
            )}
          </div>
        </>
      )}
    </section>
  );
}
