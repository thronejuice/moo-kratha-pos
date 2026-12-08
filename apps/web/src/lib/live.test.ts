import { act, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";

import { useLive } from "./live";

class FakeSocket {
  static all: FakeSocket[] = [];
  onmessage?: (e: { data: string }) => void;
  onclose?: () => void;
  closed = false;
  constructor(public url: string) {
    FakeSocket.all.push(this);
  }
  send(type: string) {
    this.onmessage?.({ data: JSON.stringify({ type }) });
  }
  close() {
    this.closed = true;
  }
}

beforeEach(() => {
  FakeSocket.all = [];
  vi.useFakeTimers();
  vi.stubGlobal("WebSocket", FakeSocket);
});
afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

const wait = (ms: number) => act(() => vi.advanceTimersByTimeAsync(ms));

it("shares one socket, slows polling while up, reconnects and closes with the last listener", async () => {
  let n = 0;
  const ticket = () => Promise.resolve(`t${++n}`);
  const a = vi.fn();
  const b = vi.fn();
  const first = renderHook(() => useLive(ticket, a));
  const second = renderHook(() => useLive(ticket, b));
  await wait(0);
  expect(FakeSocket.all).toHaveLength(1);
  expect(first.result.current).toBe(5000);

  act(() => {
    FakeSocket.all[0].send("hello");
    FakeSocket.all[0].send("signal");
  });
  await wait(100);
  expect(a).toHaveBeenCalledTimes(1);
  expect(b).toHaveBeenCalledTimes(1);
  expect(second.result.current).toBe(30_000);

  act(() => FakeSocket.all[0].onclose?.());
  expect(first.result.current).toBe(5000);
  await wait(1000);
  expect(FakeSocket.all[1].url).toContain("ticket=t2");

  first.unmount();
  expect(FakeSocket.all[1].closed).toBe(false);
  second.unmount();
  expect(FakeSocket.all[1].closed).toBe(true);
});
