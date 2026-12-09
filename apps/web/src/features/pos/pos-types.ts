import type { components } from "@/lib/api/schema";

export type Dashboard = components["schemas"]["Dashboard"];
export type TableCardData = components["schemas"]["TableCard"];
export type DiningSession = components["schemas"]["DiningSession"];
export type TableStatus = TableCardData["status"];

export const STATUS_LABELS: Record<TableStatus, string> = {
  available: "ว่าง",
  occupied: "มีลูกค้า",
  warning: "ใกล้หมดเวลา",
  expired: "หมดเวลา",
  payment_pending: "รอชำระเงิน",
  cleaning: "รอทำความสะอาด",
  disabled: "ปิดใช้งาน",
};

export const STATUS_STYLES: Record<TableStatus, string> = {
  available: "border-green-600/40 bg-green-50 dark:bg-green-950/30",
  occupied: "border-blue-600/40 bg-blue-50 dark:bg-blue-950/30",
  warning: "border-amber-500/60 bg-amber-50 dark:bg-amber-950/30",
  expired: "border-red-600/60 bg-red-50 dark:bg-red-950/30",
  payment_pending: "border-purple-600/40 bg-purple-50 dark:bg-purple-950/30",
  cleaning: "border-slate-400/60 bg-slate-100 dark:bg-slate-900/40",
  disabled: "opacity-60",
};

/** Format seconds as H:MM:SS (or M:SS under an hour). */
export function formatCountdown(totalSeconds: number): string {
  const s = Math.max(0, Math.floor(totalSeconds));
  const h = Math.floor(s / 3600);
  const m = Math.floor((s % 3600) / 60);
  const sec = String(s % 60).padStart(2, "0");
  return h > 0 ? `${h}:${String(m).padStart(2, "0")}:${sec}` : `${m}:${sec}`;
}

/** Seconds left until an ISO deadline, measured on the server's clock so a wrong device clock cannot lie. */
export function secondsLeft(
  expiresAt: string,
  serverTime: string,
  fetchedAtMs: number,
  nowMs: number,
): number {
  const serverNow = new Date(serverTime).getTime() + (nowMs - fetchedAtMs);
  return Math.max(0, Math.floor((new Date(expiresAt).getTime() - serverNow) / 1000));
}

/** Thai time of day, e.g. 18:30. */
export function formatClock(iso: string): string {
  return new Date(iso).toLocaleTimeString("th-TH", {
    hour: "2-digit",
    minute: "2-digit",
    timeZone: "Asia/Bangkok",
    hour12: false,
  });
}
