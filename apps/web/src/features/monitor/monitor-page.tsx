"use client";

import { useCallback, useEffect, useRef, useState } from "react";

import { Button } from "@/components/ui/button";
import { StaffScreen } from "@/features/auth/staff-screen";
import {
  type Dashboard,
  formatClock,
  formatCountdown,
  secondsLeft,
  STATUS_LABELS,
  STATUS_STYLES,
} from "@/features/pos/pos-types";
import { useAuth } from "@/features/auth/auth-provider";
import { CALL_LABELS, type StaffCall, StaffCalls } from "@/features/pos/staff-calls";
import { api } from "@/lib/api-client";
import type { components } from "@/lib/api/schema";
import { staffTicket, useLive } from "@/lib/live";

import { play } from "./sound";

type Notice = components["schemas"]["RealtimeMessage"];

/** Older than this, a notification is listed but makes no sound: it is no longer news. */
const FRESH_MS = 60_000;

function describe(n: Notice): string {
  const p = (n.payload ?? {}) as { table_code?: string; minutes_left?: number; reason?: string };
  const table = `โต๊ะ ${p.table_code ?? "-"}`;
  if (n.kind === "session.warning") return `${table} เหลือเวลา ${p.minutes_left} นาที`;
  if (n.kind === "session.expired") return `${table} หมดเวลา`;
  if (n.kind === "staff.call")
    return `${table} ${CALL_LABELS[p.reason === "bill" ? "bill" : "staff"]}`;
  return `${table} สั่งอาหารผ่าน QR`;
}

export function MonitorPage() {
  return (
    <StaffScreen path="/monitor" permission="sessions.read" denied="คุณไม่มีสิทธิ์ดูจอมอนิเตอร์">
      <Monitor />
    </StaffScreen>
  );
}

// Mounted only for a signed-in reader, so no socket or request starts before that.
function Monitor() {
  const { can } = useAuth();
  const [board, setBoard] = useState<Dashboard | null>(null);
  const [calls, setCalls] = useState<StaffCall[]>([]);
  const [notices, setNotices] = useState<Notice[]>([]);
  const [fetchedAt, setFetchedAt] = useState(0);
  const [now, setNow] = useState(0);
  const [offline, setOffline] = useState(false);
  const [audio, setAudio] = useState<AudioContext | null>(null);
  const audioRef = useRef<AudioContext | null>(null);
  const seen = useRef<Set<number> | null>(null);

  const load = useCallback(async () => {
    const [t, n, c] = await Promise.all([
      api.GET("/pos/tables"),
      api.GET("/pos/notifications", { params: { query: { today: true } } }),
      api.GET("/pos/staff-calls"),
    ]).catch(() => [null, null, null] as const);
    if (!t?.data || !n?.data || !c?.data) return setOffline(true);
    setOffline(false);
    setBoard(t.data.data);
    setCalls(c.data.data);
    setFetchedAt(Date.now());
    setNow(Date.now());
    setNotices([...n.data.data].reverse());

    // The first list is history; after it, an id we have not seen and that just happened is news.
    const news = seen.current
      ? n.data.data.filter(
          (x) =>
            !seen.current!.has(x.id!) &&
            new Date(t.data.data.server_time).getTime() - new Date(x.created_at!).getTime() <
              FRESH_MS,
        )
      : [];
    seen.current = new Set([...(seen.current ?? []), ...n.data.data.map((x) => x.id!)]);
    if (audioRef.current && news.length)
      play(
        audioRef.current,
        news.map((x) => x.kind!),
      );
  }, []);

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

  async function acknowledge(id: string) {
    await api.POST("/pos/staff-calls/{id}/acknowledge", { params: { path: { id } } });
    void load();
  }

  function enableSound() {
    // Browsers allow sound only after a click.
    const ctx = new AudioContext();
    audioRef.current = ctx;
    setAudio(ctx);
    play(ctx, ["order.created"]);
  }

  return (
    <main className="flex min-h-screen flex-col gap-4 p-6">
      <header className="flex flex-wrap items-center gap-4">
        <h1 className="flex-1 text-3xl font-semibold">จอมอนิเตอร์</h1>
        <span role="status">
          {offline ? "เชื่อมต่อไม่ได้" : pollMs > 5000 ? "เชื่อมต่อสด" : "กำลังเชื่อมต่อใหม่…"}
        </span>
        {audio ? <span>เปิดเสียงแล้ว</span> : <Button onClick={enableSound}>เปิดเสียง</Button>}
      </header>
      <StaffCalls
        calls={calls}
        canAcknowledge={can("sessions.write")}
        onAcknowledge={(id) => void acknowledge(id)}
      />
      <div className="flex flex-col gap-6 lg:flex-row">
        <ul
          aria-label="โต๊ะทั้งหมด"
          className="grid flex-1 auto-rows-min grid-cols-2 gap-3 md:grid-cols-4"
        >
          {board?.tables
            .filter((t) => t.status !== "disabled")
            .map((t) => (
              <li key={t.id} className={`rounded-lg border-2 p-4 ${STATUS_STYLES[t.status]}`}>
                <p className="text-2xl font-semibold">{t.code}</p>
                <p>{STATUS_LABELS[t.status]}</p>
                {t.session && t.status !== "payment_pending" && (
                  <p className="font-mono text-3xl tabular-nums">
                    {formatCountdown(
                      secondsLeft(t.session.expires_at, board.server_time, fetchedAt, now),
                    )}
                  </p>
                )}
              </li>
            ))}
        </ul>
        <section aria-labelledby="notices" className="lg:w-96">
          <h2 id="notices" className="text-xl font-semibold">
            การแจ้งเตือนวันนี้
          </h2>
          {notices.length === 0 && <p className="text-muted-foreground">ยังไม่มีการแจ้งเตือน</p>}
          <ol className="max-h-[75vh] overflow-y-auto">
            {notices.map((n) => (
              <li key={n.id} className="flex gap-3 border-b py-2 text-lg">
                <span className="text-muted-foreground tabular-nums">
                  {formatClock(n.created_at!)}
                </span>
                {describe(n)}
              </li>
            ))}
          </ol>
        </section>
      </div>
    </main>
  );
}
