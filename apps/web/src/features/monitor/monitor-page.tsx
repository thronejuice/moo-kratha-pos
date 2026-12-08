"use client";

import { useRouter } from "next/navigation";
import { useCallback, useEffect, useRef, useState } from "react";

import { Button } from "@/components/ui/button";
import { useAuth } from "@/features/auth/auth-provider";
import {
  type Dashboard,
  formatClock,
  formatCountdown,
  secondsLeft,
  STATUS_LABELS,
  STATUS_STYLES,
} from "@/features/pos/pos-types";
import { api } from "@/lib/api-client";
import type { components } from "@/lib/api/schema";
import { staffTicket, useLive } from "@/lib/live";

import { play } from "./sound";

type Notice = components["schemas"]["RealtimeMessage"];

/** Older than this, a notification is listed but makes no sound: it is no longer news. */
const FRESH_MS = 60_000;

function describe(n: Notice): string {
  const p = (n.payload ?? {}) as { table_code?: string; minutes_left?: number };
  const table = `โต๊ะ ${p.table_code ?? "-"}`;
  if (n.kind === "session.warning") return `${table} เหลือเวลา ${p.minutes_left} นาที`;
  if (n.kind === "session.expired") return `${table} หมดเวลา`;
  return `${table} สั่งอาหารผ่าน QR`;
}

export function MonitorPage() {
  const { status, can } = useAuth();
  const router = useRouter();
  const canRead = status === "authenticated" && can("sessions.read");

  useEffect(() => {
    if (status === "anonymous") router.replace("/login?next=%2Fmonitor");
  }, [status, router]);

  if (status !== "authenticated") {
    return (
      <p role="status" className="text-muted-foreground p-8">
        กำลังตรวจสอบสิทธิ์…
      </p>
    );
  }
  if (!canRead) return <p role="alert">คุณไม่มีสิทธิ์ดูจอมอนิเตอร์</p>;
  return <Monitor />;
}

// Mounted only for a signed-in reader, so no socket or request starts before that.
function Monitor() {
  const [board, setBoard] = useState<Dashboard | null>(null);
  const [notices, setNotices] = useState<Notice[]>([]);
  const [fetchedAt, setFetchedAt] = useState(0);
  const [now, setNow] = useState(0);
  const [offline, setOffline] = useState(false);
  const [audio, setAudio] = useState<AudioContext | null>(null);
  const audioRef = useRef<AudioContext | null>(null);
  const seen = useRef<Set<number> | null>(null);

  const load = useCallback(async () => {
    const [t, n] = await Promise.all([
      api.GET("/pos/tables"),
      api.GET("/pos/notifications", { params: { query: { today: true } } }),
    ]).catch(() => [null, null] as const);
    if (!t?.data || !n?.data) return setOffline(true);
    setOffline(false);
    setBoard(t.data.data);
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
