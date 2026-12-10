"use client";

import { useCallback, useEffect, useRef, useState } from "react";

import { Alert, AlertDescription } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { useAuth } from "@/features/auth/auth-provider";
import { api } from "@/lib/api-client";
import { errorMessage } from "@/lib/api-errors";
import type { components } from "@/lib/api/schema";
import { staffTicket, useLive } from "@/lib/live";

type Request = components["schemas"]["ApprovalRequest"];

function describe(r: Request): string {
  const p = r.payload;
  if (r.kind === "extend") return `ขอต่อเวลา ${p.minutes} นาที`;
  return `ขอส่วนลด ${p.value}${p.discount_kind === "percent" ? "%" : " บาท"}`;
}

/** Pending discount and extension requests of the branch, for a manager to approve or reject. */
export function ApprovalsPage() {
  const { can } = useAuth();
  const canDecide = can("approvals.decide");
  const [rows, setRows] = useState<Request[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [notes, setNotes] = useState<Record<string, string>>({});
  const [busy, setBusy] = useState<string | null>(null);
  const alive = useRef(true);

  const load = useCallback(async () => {
    const res = await api.GET("/pos/approval-requests", {
      params: { query: { status: "pending" } },
    });
    if (!alive.current) return;
    if (res.error || !res.data) return setError(errorMessage(res.error));
    setError(null);
    setRows(res.data.data);
  }, []);

  const pollMs = useLive(staffTicket, () => (canDecide ? load() : undefined));

  useEffect(() => {
    alive.current = true;
    if (!canDecide) return;
    const first = setTimeout(() => void load(), 0);
    const poll = setInterval(() => void load(), Math.min(pollMs, 20_000));
    return () => {
      alive.current = false;
      clearTimeout(first);
      clearInterval(poll);
    };
  }, [canDecide, load, pollMs]);

  async function decide(r: Request, action: "approve" | "reject") {
    setBusy(r.id);
    setError(null);
    const note = (notes[r.id] ?? "").trim();
    const res = await api.POST(
      action === "approve"
        ? "/pos/approval-requests/{id}/approve"
        : "/pos/approval-requests/{id}/reject",
      { params: { path: { id: r.id } }, body: note ? { note } : {} },
    );
    await load();
    setBusy(null);
    if (res.error) setError(errorMessage(res.error)); // after load, which clears the error
  }

  if (!canDecide) {
    return (
      <Alert role="alert">
        <AlertDescription>คุณไม่มีสิทธิ์อนุมัติคำขอ</AlertDescription>
      </Alert>
    );
  }

  return (
    <div className="mx-auto flex max-w-3xl flex-col gap-4">
      <h1 className="text-2xl font-semibold">รออนุมัติ</h1>
      {error && (
        <Alert variant="destructive" role="alert">
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      )}
      {rows.length === 0 && !error && <p className="text-muted-foreground">ไม่มีคำขอที่รออนุมัติ</p>}
      <ul className="flex flex-col gap-3">
        {rows.map((r) => (
          <li key={r.id} className="flex flex-col gap-2 rounded-md border p-3">
            <div className="flex flex-wrap items-center gap-2">
              <Badge variant="outline">โต๊ะ {r.table_code}</Badge>
              <span className="font-medium">{describe(r)}</span>
              <span className="text-muted-foreground text-sm">โดย {r.requested_by_name}</span>
            </div>
            <p className="text-sm">เหตุผล: {r.reason}</p>
            <div className="flex flex-wrap items-center gap-2">
              <Input
                className="w-64"
                aria-label={`หมายเหตุ โต๊ะ ${r.table_code}`}
                placeholder="หมายเหตุ (ไม่บังคับ)"
                maxLength={500}
                value={notes[r.id] ?? ""}
                onChange={(e) => setNotes({ ...notes, [r.id]: e.target.value })}
              />
              <Button
                size="sm"
                disabled={busy === r.id}
                aria-label={`อนุมัติ โต๊ะ ${r.table_code}`}
                onClick={() => void decide(r, "approve")}
              >
                อนุมัติ
              </Button>
              <Button
                size="sm"
                variant="outline"
                disabled={busy === r.id}
                aria-label={`ปฏิเสธ โต๊ะ ${r.table_code}`}
                onClick={() => void decide(r, "reject")}
              >
                ปฏิเสธ
              </Button>
            </div>
          </li>
        ))}
      </ul>
    </div>
  );
}
