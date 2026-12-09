"use client";

import { useCallback, useEffect, useState } from "react";

import { Alert, AlertDescription } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { RequestDialog } from "@/features/approvals/request-dialog";
import { useAuth } from "@/features/auth/auth-provider";
import { NativeSelect } from "@/features/users/native-select";
import { staffTicket, useLive } from "@/lib/live";
import { api } from "@/lib/api-client";
import { errorMessage } from "@/lib/api-errors";
import type { components } from "@/lib/api/schema";

import { OrderForm } from "./order-form";
import { PaymentPanel } from "./payment-panel";
import { OrderPanel } from "./order-panel";
import { GuestCounts, type GuestType, toGuestInputs } from "./guest-counts";
import {
  type DiningSession,
  formatClock,
  formatCountdown,
  secondsLeft,
  STATUS_LABELS,
  type TableCardData,
} from "./pos-types";

type Timer = components["schemas"]["Timer"];
type Mode = "view" | "guests" | "move" | "cancel" | "order";

export function SessionDialog({
  sessionId,
  tables,
  open,
  onOpenChange,
  onChanged,
}: {
  sessionId: string;
  tables: TableCardData[];
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onChanged: () => void;
}) {
  const { can } = useAuth();
  const [session, setSession] = useState<DiningSession | null>(null);
  const [timer, setTimer] = useState<Timer | null>(null);
  const [fetchedAt, setFetchedAt] = useState(0);
  const [asking, setAsking] = useState(false);
  const [now, setNow] = useState(0);
  const [mode, setMode] = useState<Mode>("view");
  const [types, setTypes] = useState<GuestType[]>([]);
  const [counts, setCounts] = useState<Record<string, string>>({});
  const [target, setTarget] = useState("");
  const [reason, setReason] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [packageItems, setPackageItems] = useState<Set<string>>(new Set());
  const [refreshKey, setRefreshKey] = useState(0);

  const load = useCallback(async () => {
    const [s, t] = await Promise.all([
      api.GET("/pos/sessions/{id}", { params: { path: { id: sessionId } } }),
      api.GET("/pos/sessions/{id}/timer", { params: { path: { id: sessionId } } }),
    ]);
    if (s.error || !s.data) return setError(errorMessage(s.error));
    if (t.error || !t.data) return setError(errorMessage(t.error));
    setSession(s.data.data);
    setTimer(t.data.data);
    setFetchedAt(Date.now());
    setNow(Date.now());
  }, [sessionId]);

  const pollMs = useLive(staffTicket, load);

  useEffect(() => {
    const first = setTimeout(() => void load(), 0);
    const poll = setInterval(() => void load(), pollMs);
    const tick = setInterval(() => setNow(Date.now()), 1000);
    return () => {
      clearTimeout(first);
      clearInterval(poll);
      clearInterval(tick);
    };
  }, [load, pollMs]);

  async function run(
    call: () => Promise<{ error?: unknown; data?: { data: DiningSession } | undefined }>,
  ) {
    setBusy(true);
    setError(null);
    const res = await call();
    setBusy(false);
    if (res.error) return setError(errorMessage(res.error));
    setMode("view");
    onChanged();
    await load();
  }

  async function startOrder() {
    const pkg =
      session &&
      (await api.GET("/admin/packages/{id}", { params: { path: { id: session.package_id } } }));
    if (!pkg || pkg.error || !pkg.data) return setError(errorMessage(pkg?.error));
    setPackageItems(new Set(pkg.data.data.item_ids));
    setError(null);
    setMode("order");
  }

  async function startGuests() {
    const g = await api.GET("/admin/guest-types");
    if (g.error || !g.data) return setError(errorMessage(g.error));
    setTypes(
      g.data.data.filter(
        (x) => x.is_active || session?.guests.some((s) => s.guest_type_id === x.id),
      ),
    );
    setCounts(
      Object.fromEntries((session?.guests ?? []).map((x) => [x.guest_type_id, String(x.count)])),
    );
    setError(null);
    setMode("guests");
  }

  const isOpen = session?.status === "active" || session?.status === "payment_pending";
  const table = tables.find((t) => t.id === session?.table_id);
  const left = timer ? secondsLeft(timer.expires_at, timer.server_time, fetchedAt, now) : 0;
  const freeTables = tables.filter((t) => t.status === "available");
  const guestTotal = session?.guests.reduce((n, g) => n + g.count, 0) ?? 0;

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-h-[90vh] overflow-y-auto">
        <DialogHeader>
          <DialogTitle>
            โต๊ะ {table?.code ?? "…"}{" "}
            {session && (
              <span className="text-muted-foreground text-sm">{session.session_number}</span>
            )}
          </DialogTitle>
        </DialogHeader>
        {error && (
          <Alert variant="destructive" role="alert">
            <AlertDescription>{error}</AlertDescription>
          </Alert>
        )}
        {session && timer && (
          <div className="flex flex-col gap-4">
            <div className="flex items-center gap-3">
              <span className="font-mono text-3xl tabular-nums" aria-label="เวลาที่เหลือ">
                {left > 0 ? formatCountdown(left) : "หมดเวลา"}
              </span>
              <Badge variant="outline">
                {STATUS_LABELS[timer.status as keyof typeof STATUS_LABELS] ??
                  (timer.status === "completed" ? "ปิดโต๊ะแล้ว" : timer.status)}
              </Badge>
            </div>
            <dl className="grid grid-cols-2 gap-x-4 gap-y-1 text-sm">
              <dt className="text-muted-foreground">แพ็กเกจ</dt>
              <dd>{session.package_name}</dd>
              <dt className="text-muted-foreground">เริ่ม</dt>
              <dd>{formatClock(session.started_at)}</dd>
              <dt className="text-muted-foreground">หมดเวลา</dt>
              <dd>{formatClock(session.expires_at)}</dd>
              <dt className="text-muted-foreground">ลูกค้า</dt>
              <dd>
                {guestTotal} คน ({session.guests.map((g) => `${g.type_name} ${g.count}`).join(", ")}
                )
              </dd>
              {session.extensions.length > 0 && (
                <>
                  <dt className="text-muted-foreground">ต่อเวลาแล้ว</dt>
                  <dd>{session.extensions.reduce((n, x) => n + x.minutes, 0)} นาที</dd>
                </>
              )}
            </dl>

            {mode === "view" && isOpen && (
              <div className="flex flex-col gap-3">
                {can("sessions.extend") && session.status === "active" && (
                  <div
                    className="flex flex-wrap items-center gap-2"
                    role="group"
                    aria-label="ต่อเวลา"
                  >
                    <span className="text-sm">ต่อเวลา</span>
                    {([15, 30, 60] as const).map((m) => (
                      <Button
                        key={m}
                        size="sm"
                        variant="outline"
                        disabled={busy}
                        onClick={() =>
                          void run(() =>
                            api.POST("/pos/sessions/{id}/extend", {
                              params: { path: { id: sessionId } },
                              body: { minutes: m },
                            }),
                          )
                        }
                      >
                        +{m} นาที
                      </Button>
                    ))}
                  </div>
                )}
                {!can("sessions.extend") &&
                  can("approvals.request") &&
                  session.status === "active" && (
                    <div>
                      <Button size="sm" variant="outline" onClick={() => setAsking(true)}>
                        ขออนุมัติต่อเวลา
                      </Button>
                      {asking && (
                        <RequestDialog
                          sessionId={sessionId}
                          kind="extend"
                          onClose={() => setAsking(false)}
                        />
                      )}
                    </div>
                  )}
                <div className="flex flex-wrap gap-2">
                  {can("orders.write") && session.status === "active" && (
                    <Button size="sm" onClick={() => void startOrder()}>
                      สั่งอาหาร
                    </Button>
                  )}
                  {can("sessions.write") && (
                    <>
                      <Button size="sm" variant="outline" onClick={() => void startGuests()}>
                        แก้จำนวนคน
                      </Button>
                      <Button
                        size="sm"
                        variant="outline"
                        onClick={() => {
                          setTarget(freeTables[0]?.id ?? "");
                          setMode("move");
                        }}
                      >
                        ย้ายโต๊ะ
                      </Button>
                    </>
                  )}
                  {can("sessions.cancel") && (
                    <Button
                      size="sm"
                      variant="outline"
                      onClick={() => {
                        setReason("");
                        setMode("cancel");
                      }}
                    >
                      ยกเลิกโต๊ะ
                    </Button>
                  )}
                </div>
              </div>
            )}

            {mode === "order" && (
              <OrderForm
                sessionId={sessionId}
                packageItemIds={packageItems}
                onBack={() => setMode("view")}
                onDone={() => {
                  setMode("view");
                  setRefreshKey((k) => k + 1);
                  onChanged();
                }}
              />
            )}

            {mode === "guests" && (
              <form
                className="flex flex-col gap-3"
                noValidate
                onSubmit={(e) => {
                  e.preventDefault();
                  const guests = toGuestInputs(counts);
                  if (!guests) return setError("กรุณาระบุจำนวนลูกค้าอย่างน้อย 1 คน (จำนวนเต็ม 1–500)");
                  void run(() =>
                    api.PUT("/pos/sessions/{id}/guests", {
                      params: { path: { id: sessionId } },
                      body: { guests },
                    }),
                  );
                }}
              >
                <GuestCounts types={types} counts={counts} onChange={setCounts} />
                <div className="flex gap-2">
                  <Button type="submit" disabled={busy}>
                    บันทึกจำนวนคน
                  </Button>
                  <Button type="button" variant="outline" onClick={() => setMode("view")}>
                    กลับ
                  </Button>
                </div>
              </form>
            )}

            {mode === "move" && (
              <form
                className="flex flex-col gap-3"
                onSubmit={(e) => {
                  e.preventDefault();
                  void run(() =>
                    api.POST("/pos/sessions/{id}/move", {
                      params: { path: { id: sessionId } },
                      body: { table_id: target },
                    }),
                  );
                }}
              >
                <Label htmlFor="move-target">ย้ายไปโต๊ะ</Label>
                <NativeSelect
                  id="move-target"
                  value={target}
                  onChange={(e) => setTarget(e.target.value)}
                >
                  {freeTables.map((t) => (
                    <option key={t.id} value={t.id}>
                      {t.code} ({t.seats} ที่นั่ง)
                    </option>
                  ))}
                </NativeSelect>
                {freeTables.length === 0 && (
                  <p className="text-muted-foreground text-sm">ไม่มีโต๊ะว่าง</p>
                )}
                <div className="flex gap-2">
                  <Button type="submit" disabled={busy || !target}>
                    ย้ายโต๊ะ
                  </Button>
                  <Button type="button" variant="outline" onClick={() => setMode("view")}>
                    กลับ
                  </Button>
                </div>
              </form>
            )}

            {mode === "cancel" && (
              <form
                className="flex flex-col gap-3"
                onSubmit={(e) => {
                  e.preventDefault();
                  void run(async () => {
                    const res = await api.POST("/pos/sessions/{id}/cancel", {
                      params: { path: { id: sessionId } },
                      body: { reason },
                    });
                    if (!res.error) onOpenChange(false);
                    return res;
                  });
                }}
              >
                <Label htmlFor="cancel-reason">เหตุผลที่ยกเลิก</Label>
                <Input
                  id="cancel-reason"
                  value={reason}
                  onChange={(e) => setReason(e.target.value)}
                />
                <div className="flex gap-2">
                  <Button type="submit" variant="destructive" disabled={busy || !reason.trim()}>
                    ยืนยันยกเลิกโต๊ะ
                  </Button>
                  <Button type="button" variant="outline" onClick={() => setMode("view")}>
                    กลับ
                  </Button>
                </div>
              </form>
            )}
            {mode === "view" && can("orders.read") && (
              <OrderPanel
                sessionId={sessionId}
                canWrite={can("orders.write")}
                canCancelStarted={can("orders.cancel")}
                open={isOpen}
                refreshKey={refreshKey}
                onChanged={onChanged}
              />
            )}
            {mode === "view" && (
              <PaymentPanel
                sessionId={sessionId}
                status={session.status}
                onChanged={() => {
                  setRefreshKey((k) => k + 1);
                  onChanged();
                  void load();
                }}
              />
            )}
            {!isOpen && <p className="text-muted-foreground text-sm">โต๊ะนี้ปิดแล้ว</p>}
          </div>
        )}
      </DialogContent>
    </Dialog>
  );
}
