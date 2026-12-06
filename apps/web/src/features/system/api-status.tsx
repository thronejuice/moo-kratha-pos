"use client";

import { useEffect, useState } from "react";

import { api } from "@/lib/api-client";

type State =
  { kind: "loading" } | { kind: "ready"; serverTime: string } | { kind: "error"; message: string };

export function ApiStatus() {
  const [state, setState] = useState<State>({ kind: "loading" });

  useEffect(() => {
    let cancelled = false;
    api
      .GET("/ready")
      .then(({ data, error }) => {
        if (cancelled) return;
        if (data?.success) {
          setState({ kind: "ready", serverTime: data.data.server_time });
        } else {
          setState({ kind: "error", message: error?.error.message ?? "API is not ready" });
        }
      })
      .catch(() => {
        if (!cancelled) setState({ kind: "error", message: "Cannot reach API" });
      });
    return () => {
      cancelled = true;
    };
  }, []);

  if (state.kind === "loading") {
    return <p role="status">กำลังตรวจสอบระบบ…</p>;
  }
  if (state.kind === "error") {
    return (
      <p role="status" className="text-red-600">
        ระบบไม่พร้อม: {state.message}
      </p>
    );
  }
  return (
    <p role="status" className="text-green-700">
      API และฐานข้อมูลพร้อมใช้งาน (เวลาเซิร์ฟเวอร์{" "}
      {new Date(state.serverTime).toLocaleString("th-TH", { timeZone: "Asia/Bangkok" })})
    </p>
  );
}
