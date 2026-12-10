"use client";

import { useEffect, useState } from "react";

import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { NativeSelect } from "@/features/users/native-select";
import { api } from "@/lib/api-client";
import { errorMessage } from "@/lib/api-errors";
import type { components } from "@/lib/api/schema";

type Request = components["schemas"]["ApprovalRequest"];

/** Ask a manager to approve a discount or a time extension this user may not give directly. */
export function RequestDialog({
  sessionId,
  kind,
  onClose,
}: {
  sessionId: string;
  kind: "discount" | "extend";
  onClose: () => void;
}) {
  const [discountKind, setDiscountKind] = useState<"amount" | "percent">("percent");
  const [value, setValue] = useState("");
  const [minutes, setMinutes] = useState<15 | 30 | 60>(30);
  const [reason, setReason] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [sent, setSent] = useState(false);
  // The caller's own waiting request of this kind for this table, if any: shown instead of the form.
  const [waiting, setWaiting] = useState<Request | null | undefined>(undefined);

  useEffect(() => {
    void api
      .GET("/pos/approval-requests", { params: { query: { status: "pending" } } })
      .then((res) => {
        const mine = res.data?.data.find((r) => r.session_id === sessionId && r.kind === kind);
        setWaiting(mine ?? null);
      });
  }, [sessionId, kind]);

  async function cancel(r: Request) {
    setBusy(true);
    const { error: err } = await api.POST("/pos/approval-requests/{id}/cancel", {
      params: { path: { id: r.id } },
    });
    setBusy(false);
    if (err) return setError(errorMessage(err));
    setError(null);
    setWaiting(null);
  }

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setError(null);
    if (!reason.trim()) return setError("กรุณาระบุเหตุผล");
    const v = Number(value);
    if (kind === "discount" && !(/^\d+(\.\d{1,2})?$/.test(value.trim()) && v > 0)) {
      return setError("ส่วนลดต้องเป็นตัวเลขมากกว่า 0 (ทศนิยมไม่เกิน 2 ตำแหน่ง)");
    }
    setBusy(true);
    const { error: err } = await api.POST("/pos/sessions/{id}/approval-requests", {
      params: { path: { id: sessionId } },
      body:
        kind === "discount"
          ? { kind, discount_kind: discountKind, value: v, reason: reason.trim() }
          : { kind, minutes, reason: reason.trim() },
    });
    setBusy(false);
    if (err) return setError(errorMessage(err));
    setSent(true);
  }

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent>
        <form onSubmit={submit} className="flex flex-col gap-4" noValidate>
          <DialogHeader>
            <DialogTitle>{kind === "discount" ? "ขออนุมัติส่วนลด" : "ขออนุมัติต่อเวลา"}</DialogTitle>
          </DialogHeader>
          {error && (
            <Alert variant="destructive" role="alert">
              <AlertDescription>{error}</AlertDescription>
            </Alert>
          )}
          {sent ? (
            <p role="status">ส่งคำขอแล้ว รอผู้จัดการอนุมัติ</p>
          ) : waiting === undefined ? (
            <p>กำลังโหลด…</p>
          ) : waiting ? (
            <p role="status">มีคำขอนี้รอผู้จัดการอนุมัติอยู่แล้ว: {waiting.reason}</p>
          ) : (
            <>
              {kind === "discount" ? (
                <div className="flex flex-wrap gap-2">
                  <div className="flex flex-col gap-1">
                    <Label htmlFor="req-kind">ประเภทส่วนลด</Label>
                    <NativeSelect
                      id="req-kind"
                      value={discountKind}
                      onChange={(e) => setDiscountKind(e.target.value as "amount" | "percent")}
                    >
                      <option value="percent">เปอร์เซ็นต์ (%)</option>
                      <option value="amount">จำนวนเงิน (บาท)</option>
                    </NativeSelect>
                  </div>
                  <div className="flex flex-col gap-1">
                    <Label htmlFor="req-value">ค่าส่วนลด</Label>
                    <Input
                      id="req-value"
                      className="w-28"
                      inputMode="decimal"
                      value={value}
                      onChange={(e) => setValue(e.target.value)}
                    />
                  </div>
                </div>
              ) : (
                <div className="flex flex-col gap-1">
                  <Label htmlFor="req-minutes">เวลาที่ขอเพิ่ม</Label>
                  <NativeSelect
                    id="req-minutes"
                    value={String(minutes)}
                    onChange={(e) => setMinutes(Number(e.target.value) as 15 | 30 | 60)}
                  >
                    <option value="15">15 นาที</option>
                    <option value="30">30 นาที</option>
                    <option value="60">60 นาที</option>
                  </NativeSelect>
                </div>
              )}
              <div className="flex flex-col gap-1">
                <Label htmlFor="req-reason">เหตุผล</Label>
                <Input
                  id="req-reason"
                  value={reason}
                  maxLength={500}
                  onChange={(e) => setReason(e.target.value)}
                />
              </div>
            </>
          )}
          <DialogFooter>
            {waiting ? (
              <Button
                type="button"
                variant="outline"
                disabled={busy}
                onClick={() => void cancel(waiting)}
              >
                ยกเลิกคำขอ
              </Button>
            ) : sent ? (
              <Button type="button" onClick={onClose}>
                ปิด
              </Button>
            ) : (
              <Button type="submit" disabled={busy || waiting === undefined}>
                {busy ? "กำลังส่ง…" : "ส่งคำขอ"}
              </Button>
            )}
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
