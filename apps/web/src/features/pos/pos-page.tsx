"use client";

import { useCallback, useEffect, useRef, useState } from "react";

import { Alert, AlertDescription } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { useAuth } from "@/features/auth/auth-provider";
import { staffTicket, useLive } from "@/lib/live";
import { api } from "@/lib/api-client";
import { errorMessage } from "@/lib/api-errors";

import { OpenTableDialog } from "./open-table-dialog";
import {
  type Dashboard,
  formatClock,
  formatCountdown,
  secondsLeft,
  STATUS_LABELS,
  STATUS_STYLES,
  type TableCardData,
  type TableStatus,
} from "./pos-types";
import { SessionDialog } from "./session-dialog";
import { type StaffCall, StaffCalls } from "./staff-calls";

const STATUS_FILTERS: TableStatus[] = ["available", "occupied", "warning", "expired", "cleaning"];

function Card({
  table,
  board,
  fetchedAt,
  now,
  onClick,
}: {
  table: TableCardData;
  board: Dashboard;
  fetchedAt: number;
  now: number;
  onClick: () => void;
}) {
  const s = table.session;
  const left = s ? secondsLeft(s.expires_at, board.server_time, fetchedAt, now) : 0;
  const disabled = table.status === "disabled";
  return (
    <li>
      <button
        type="button"
        onClick={onClick}
        disabled={disabled}
        aria-label={`โต๊ะ ${table.code} ${STATUS_LABELS[table.status]}`}
        className={`bg-card hover:border-primary/40 flex h-full w-full flex-col gap-1 rounded-lg border border-t-4 p-3 text-left transition-colors ${STATUS_STYLES[table.status]}`}
      >
        <span className="flex flex-wrap items-center justify-between gap-1">
          <span className="text-lg font-semibold break-all">{table.code}</span>
          <Badge variant="outline">{STATUS_LABELS[table.status]}</Badge>
        </span>
        <span className="text-muted-foreground text-sm">{table.seats} ที่นั่ง</span>
        {s && (
          <>
            <span className="text-sm">
              {s.package_name} · {s.guest_total} คน
            </span>
            <span
              className="font-mono text-lg tabular-nums"
              data-testid={`countdown-${table.code}`}
            >
              {table.status === "payment_pending"
                ? "รอชำระเงิน"
                : left > 0
                  ? formatCountdown(left)
                  : "หมดเวลา"}
            </span>
            <span className="text-muted-foreground text-xs">
              {s.session_number} · เริ่ม {formatClock(s.started_at)}
            </span>
          </>
        )}
      </button>
    </li>
  );
}

export function PosPage() {
  const { can } = useAuth();
  const canRead = can("sessions.read");
  const [board, setBoard] = useState<Dashboard | null>(null);
  const [calls, setCalls] = useState<StaffCall[]>([]);
  const [fetchedAt, setFetchedAt] = useState(0);
  const [now, setNow] = useState(0);
  const [error, setError] = useState<string | null>(null);
  const [zone, setZone] = useState<string>("all");
  const [statusFilter, setStatusFilter] = useState<TableStatus | "all">("all");
  const [opening, setOpening] = useState<TableCardData | null>(null);
  const [viewing, setViewing] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const alive = useRef(true);

  const load = useCallback(async () => {
    const [res, waiting] = await Promise.all([
      api.GET("/pos/tables"),
      api.GET("/pos/staff-calls").catch(() => null),
    ]);
    if (!alive.current) return;
    if (res.error || !res.data) return setError(errorMessage(res.error));
    setError(null);
    setBoard(res.data.data);
    if (waiting?.data) setCalls(waiting.data.data);
    setFetchedAt(Date.now());
    setNow(Date.now());
  }, []);

  const pollMs = useLive(staffTicket, load);

  useEffect(() => {
    alive.current = true;
    if (!canRead) return;
    const first = setTimeout(() => void load(), 0);
    const poll = setInterval(() => void load(), pollMs);
    const tick = setInterval(() => setNow(Date.now()), 1000);
    return () => {
      alive.current = false;
      clearTimeout(first);
      clearInterval(poll);
      clearInterval(tick);
    };
  }, [canRead, load, pollMs]);

  if (!canRead) {
    return (
      <Alert role="alert">
        <AlertDescription>คุณไม่มีสิทธิ์ดูหน้าโต๊ะ</AlertDescription>
      </Alert>
    );
  }

  async function acknowledge(id: string) {
    const res = await api.POST("/pos/staff-calls/{id}/acknowledge", { params: { path: { id } } });
    if (res.error) setError(errorMessage(res.error));
    void load();
  }

  async function markReady(t: TableCardData) {
    const res = await api.POST("/pos/tables/{id}/ready", { params: { path: { id: t.id } } });
    if (res.error) setError(errorMessage(res.error));
    else setNotice(`โต๊ะ ${t.code} พร้อมใช้งานแล้ว`);
    void load();
  }

  function onCardClick(t: TableCardData) {
    setNotice(null);
    if (t.session) setViewing(t.session.id);
    else if (t.status === "available") setOpening(t);
    else if (t.status === "cleaning" && can("sessions.write")) void markReady(t);
  }

  const tables = (board?.tables ?? []).filter(
    (t) =>
      (zone === "all" || t.zone_id === zone) &&
      (statusFilter === "all" || t.status === statusFilter),
  );

  return (
    <div className="mx-auto flex max-w-6xl flex-col gap-4">
      <div className="flex flex-wrap items-center gap-3">
        <h1 className="flex-1 text-2xl font-semibold">โต๊ะ</h1>
        <Button variant="outline" size="sm" onClick={() => void load()}>
          รีเฟรช
        </Button>
      </div>

      {error && (
        <Alert variant="destructive" role="alert">
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      )}
      {notice && (
        <Alert role="status">
          <AlertDescription>{notice}</AlertDescription>
        </Alert>
      )}

      <div className="flex flex-wrap gap-2" role="group" aria-label="กรองตามโซน">
        {[{ id: "all", name: "ทุกโซน" }, ...(board?.zones ?? [])].map((z) => (
          <Button
            key={z.id}
            size="sm"
            variant={zone === z.id ? "default" : "outline"}
            onClick={() => setZone(z.id)}
          >
            {z.name}
          </Button>
        ))}
      </div>
      <div className="flex flex-wrap gap-2" role="group" aria-label="กรองตามสถานะ">
        {(["all", ...STATUS_FILTERS] as const).map((s) => (
          <Button
            key={s}
            size="sm"
            variant={statusFilter === s ? "default" : "outline"}
            onClick={() => setStatusFilter(s)}
          >
            {s === "all" ? "ทุกสถานะ" : STATUS_LABELS[s]}
            {board && (
              <span aria-hidden className="tabular-nums opacity-70">
                {s === "all"
                  ? board.tables.length
                  : board.tables.filter((t) => t.status === s).length}
              </span>
            )}
          </Button>
        ))}
      </div>

      <StaffCalls
        calls={calls}
        canAcknowledge={can("sessions.write")}
        onAcknowledge={(id) => void acknowledge(id)}
      />
      {board && tables.length === 0 && <p className="text-muted-foreground">ไม่มีโต๊ะตามตัวกรองนี้</p>}
      {board && (
        <ul className="grid grid-cols-2 gap-3 md:grid-cols-3 lg:grid-cols-4" aria-label="รายการโต๊ะ">
          {tables.map((t) => (
            <Card
              key={t.id}
              table={t}
              board={board}
              fetchedAt={fetchedAt}
              now={now}
              onClick={() => onCardClick(t)}
            />
          ))}
        </ul>
      )}

      {opening && (
        <OpenTableDialog
          table={opening}
          open
          onOpenChange={(o) => !o && setOpening(null)}
          onDone={(sessionId) => {
            setOpening(null);
            void load();
            setViewing(sessionId);
          }}
        />
      )}
      {viewing && (
        <SessionDialog
          sessionId={viewing}
          tables={board?.tables ?? []}
          open
          onOpenChange={(o) => {
            if (!o) {
              setViewing(null);
              void load();
            }
          }}
          onChanged={() => void load()}
        />
      )}
    </div>
  );
}
