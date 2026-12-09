"use client";

import { useEffect, useRef, useState } from "react";

import { api } from "./api-client";
import { customerApi } from "./customer-client";

type GetTicket = () => Promise<string | undefined>;
type Listener = { reload: () => void; status: (up: boolean) => void };

export const staffTicket: GetTicket = async () =>
  (await api.POST("/pos/ws-ticket")).data?.data.ticket;
export const guestTicket: GetTicket = async () =>
  (await customerApi.POST("/customer/ws-ticket")).data?.data.ticket;

// One socket per tab, shared by every screen part that listens: the server limits connections per user.
const listeners = new Set<Listener>();
let up = false;
let stop = () => {};

function connect(getTicket: GetTicket) {
  let ws: WebSocket | undefined;
  let retry: ReturnType<typeof setTimeout>;
  let burst: ReturnType<typeof setTimeout>;
  let attempt = 0;
  let done = false;

  const setUp = (v: boolean) => {
    up = v;
    listeners.forEach((l) => l.status(v));
  };
  const later = () => {
    retry = setTimeout(() => void open(), Math.min(30_000, 1000 * 2 ** attempt++));
  };

  async function open() {
    const ticket = await getTicket().catch(() => undefined);
    if (done) return;
    if (!ticket) return later();
    const scheme = location.protocol === "https:" ? "wss" : "ws";
    ws = new WebSocket(`${scheme}://${location.host}/api/v1/ws?ticket=${ticket}`);
    // Every message means "look again", hello included: that is the snapshot after a reconnect.
    // One write sends two signals, so wait a moment and reload once.
    ws.onmessage = (e) => {
      if ((JSON.parse(e.data as string) as { type: string }).type === "hello") {
        attempt = 0;
        setUp(true);
      }
      clearTimeout(burst);
      burst = setTimeout(() => listeners.forEach((l) => l.reload()), 100);
    };
    ws.onclose = () => {
      if (done) return;
      setUp(false);
      later();
    };
  }
  void open();

  return () => {
    done = true;
    up = false;
    clearTimeout(retry);
    clearTimeout(burst);
    ws?.close();
  };
}

/**
 * Calls reload when the server says something changed, and returns how often to poll anyway.
 * restartKey opens a new connection (a guest whose table has a new session needs a new room).
 * shortcut: a silently dead network is noticed only when the browser closes the socket, the slow poll covers it.
 */
export function useLive(getTicket: GetTicket, reload: () => unknown, restartKey = ""): number {
  const [connected, setConnected] = useState(() => up);
  const latest = useRef(reload);
  useEffect(() => {
    latest.current = reload;
  });
  useEffect(() => {
    const listener = { reload: () => void latest.current(), status: setConnected };
    listeners.add(listener);
    if (listeners.size === 1) stop = connect(getTicket);
    return () => {
      listeners.delete(listener);
      if (listeners.size === 0) {
        stop();
        setConnected(false);
      }
    };
  }, [getTicket, restartKey]);
  return connected ? 30_000 : 5000;
}
