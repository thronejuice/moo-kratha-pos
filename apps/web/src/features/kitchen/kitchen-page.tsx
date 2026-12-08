"use client";

import { useCallback, useEffect, useRef, useState } from "react";

import { Button } from "@/components/ui/button";
import { useAuth } from "@/features/auth/auth-provider";
import { StaffScreen } from "@/features/auth/staff-screen";
import { play } from "@/features/monitor/sound";
import { api } from "@/lib/api-client";
import { errorMessage } from "@/lib/api-errors";
import type { components } from "@/lib/api/schema";
import { staffTicket, useLive } from "@/lib/live";

type Board = components["schemas"]["KitchenBoardResponse"]["data"];
type Order = components["schemas"]["KitchenOrder"];
type Item = components["schemas"]["KitchenItem"];

/** Older than this, an order that appears (after a reconnect) makes no sound. */
const FRESH_MS = 60_000;

const STEPS = [
  { from: "pending", to: "preparing", one: "รับออเดอร์", all: "รับทั้งออเดอร์" },
  { from: "preparing", to: "ready", one: "พร้อมเสิร์ฟ", all: "พร้อมเสิร์ฟทั้งออเดอร์" },
  { from: "ready", to: "served", one: "เสิร์ฟแล้ว", all: "เสิร์ฟทั้งออเดอร์" },
] as const;

const LABELS: Record<Item["status"], string> = {
  pending: "รอทำ",
  preparing: "กำลังทำ",
  ready: "พร้อมเสิร์ฟ",
  served: "เสิร์ฟแล้ว",
  cancelled: "ยกเลิก",
};

/** The dishes a station makes; those without a station belong to every one. */
const forStation = (items: Item[], station: string) =>
  station ? items.filter((i) => !i.station || i.station === station) : items;

export function KitchenPage() {
  return (
    <StaffScreen path="/kitchen" permission="orders.read" denied="คุณไม่มีสิทธิ์ดูจอครัว">
      <Kitchen />
    </StaffScreen>
  );
}

function Kitchen() {
  const { can } = useAuth();
  const canWrite = can("orders.write");
  const [board, setBoard] = useState<Board | null>(null);
  const [fetchedAt, setFetchedAt] = useState(0);
  const [now, setNow] = useState(0);
  const [station, setStation] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [sound, setSound] = useState(false);
  const audio = useRef<AudioContext | null>(null);
  const stationRef = useRef("");
  const seen = useRef<Set<string> | null>(null);

  const load = useCallback(async () => {
    const res = await api.GET("/pos/kitchen").catch(() => null);
    if (!res?.data) return setError(res ? errorMessage(res.error) : "เชื่อมต่อไม่ได้");
    const next = res.data.data;
    setError(null);
    setBoard(next);
    setFetchedAt(Date.now());
    setNow(Date.now());

    const serverNow = new Date(next.server_time).getTime();
    const news =
      seen.current &&
      next.orders.some(
        (o) =>
          !seen.current!.has(o.id) &&
          serverNow - new Date(o.created_at).getTime() < FRESH_MS &&
          forStation(o.items, stationRef.current).length > 0,
      );
    seen.current = new Set([...(seen.current ?? []), ...next.orders.map((o) => o.id)]);
    if (news && audio.current) play(audio.current, ["order.created"]);
  }, []);

  const pollMs = useLive(staffTicket, load);

  useEffect(() => {
    const first = setTimeout(() => void load(), 0);
    const poll = setInterval(() => void load(), pollMs);
    const tick = setInterval(() => setNow(Date.now()), 15_000);
    return () => {
      clearTimeout(first);
      clearInterval(poll);
      clearInterval(tick);
    };
  }, [load, pollMs]);

  function enableSound() {
    // Browsers allow sound only after a click.
    audio.current = new AudioContext();
    setSound(true);
    play(audio.current, ["order.created"]);
  }

  async function advance(items: Item[], status: "preparing" | "ready" | "served") {
    setBusy(true);
    let failed: string | null = null;
    for (const item of items) {
      const res = await api.PATCH("/pos/order-items/{id}/status", {
        params: { path: { id: item.id } },
        body: { status },
      });
      // Someone else may have moved it first; carry on with the rest and show the latest board.
      if (res.error) failed = errorMessage(res.error);
    }
    await load();
    if (failed) setError(failed);
    setBusy(false);
  }

  const stations = [
    ...new Set(board?.orders.flatMap((o) => o.items.map((i) => i.station)).filter(Boolean)),
  ].sort();
  const cards = (orders: Order[]) =>
    orders
      .map((o) => ({ order: o, items: forStation(o.items, station) }))
      .filter((c) => c.items.length > 0);
  const waited = (since: string) =>
    board
      ? Math.max(
          0,
          Math.floor(
            (new Date(board.server_time).getTime() + (now - fetchedAt) - Date.parse(since)) /
              60_000,
          ),
        )
      : 0;

  return (
    <main className="flex min-h-screen flex-col gap-4 p-6">
      <header className="flex flex-wrap items-center gap-3">
        <h1 className="flex-1 text-3xl font-semibold">จอครัว</h1>
        <span role="status">{pollMs > 5000 ? "เชื่อมต่อสด" : "กำลังเชื่อมต่อใหม่…"}</span>
        {sound ? <span>เปิดเสียงแล้ว</span> : <Button onClick={enableSound}>เปิดเสียง</Button>}
      </header>
      {stations.length > 0 && (
        <div role="group" aria-label="สถานี" className="flex flex-wrap gap-2">
          {["", ...stations].map((s) => (
            <Button
              key={s}
              variant={station === s ? "default" : "outline"}
              aria-pressed={station === s}
              onClick={() => {
                setStation(s);
                stationRef.current = s;
              }}
            >
              {s || "ทุกสถานี"}
            </Button>
          ))}
        </div>
      )}
      {error && <p role="alert">{error}</p>}
      {board && cards(board.orders).length === 0 && (
        <p className="text-muted-foreground">ไม่มีออเดอร์ค้าง</p>
      )}
      <ul className="grid auto-rows-min gap-4 md:grid-cols-2 xl:grid-cols-4">
        {cards(board?.orders ?? []).map(({ order, items }) => {
          const step = STEPS.find((s) => items.some((i) => i.status === s.from));
          return (
            <li
              key={order.id}
              aria-label={`โต๊ะ ${order.table_code} ${order.order_number}`}
              className="flex flex-col gap-2 rounded-lg border-2 p-4"
            >
              <p className="flex items-baseline justify-between">
                <span className="text-2xl font-semibold">โต๊ะ {order.table_code}</span>
                <span>รอ {waited(order.created_at)} นาที</span>
              </p>
              <p className="text-muted-foreground text-sm">
                {order.order_number}
                {order.source === "qr" && " · สั่งผ่าน QR"}
              </p>
              {order.note && <p className="font-medium">หมายเหตุ: {order.note}</p>}
              <ul className="flex flex-col gap-2">
                {items.map((item) => {
                  const next = STEPS.find((s) => s.from === item.status);
                  return (
                    <li key={item.id} className="flex items-center gap-2 border-t pt-2">
                      <span className="flex-1">
                        <span
                          className={
                            item.status === "cancelled" ? "text-lg line-through" : "text-lg"
                          }
                        >
                          {item.name} × {item.quantity}
                        </span>
                        {item.note && <span className="block text-sm">{item.note}</span>}
                        <span
                          className={`block text-sm ${item.status === "cancelled" ? "text-red-600" : "text-muted-foreground"}`}
                        >
                          {LABELS[item.status]}
                        </span>
                      </span>
                      {canWrite && next && (
                        <Button
                          disabled={busy}
                          aria-label={`${next.one} ${item.name}`}
                          onClick={() => void advance([item], next.to)}
                        >
                          {next.one}
                        </Button>
                      )}
                    </li>
                  );
                })}
              </ul>
              {canWrite && step && (
                <Button
                  variant="outline"
                  size="lg"
                  disabled={busy}
                  onClick={() =>
                    void advance(
                      items.filter((i) => i.status === step.from),
                      step.to,
                    )
                  }
                >
                  {step.all}
                </Button>
              )}
            </li>
          );
        })}
      </ul>
      {board && (
        <details>
          <summary className="cursor-pointer text-lg font-semibold">
            เสิร์ฟแล้ววันนี้ ({cards(board.served).length})
          </summary>
          <ul>
            {cards(board.served).map(({ order, items }) => (
              <li key={order.id} className="border-b py-2">
                โต๊ะ {order.table_code} · {order.order_number} ·{" "}
                {items.map((i) => `${i.name} × ${i.quantity}`).join(", ")}
              </li>
            ))}
          </ul>
        </details>
      )}
    </main>
  );
}
