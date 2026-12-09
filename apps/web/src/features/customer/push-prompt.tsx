"use client";

import { useEffect, useState } from "react";

import { Button } from "@/components/ui/button";
import { customerApi } from "@/lib/customer-client";

type State = "hidden" | "ios-hint" | "offer" | "busy" | "on" | "denied" | "failed";

/** Offers the table's time warnings as phone notifications. */
export function PushPrompt() {
  const [state, setState] = useState<State>("hidden");
  const [key, setKey] = useState("");

  useEffect(() => {
    let live = true;
    void (async () => {
      const supported = "serviceWorker" in navigator && "PushManager" in window;
      // iOS has push only for pages added to the Home Screen.
      const ios = /iPhone|iPad|iPod/.test(navigator.userAgent);
      if (!supported && !ios) return;
      const res = await customerApi.GET("/customer/push").catch(() => null);
      const info = res?.data?.data;
      if (!live || !info?.enabled) return;
      setKey(info.public_key);
      setState(supported ? "offer" : "ios-hint");
    })();
    return () => {
      live = false;
    };
  }, []);

  async function subscribe() {
    setState("busy");
    try {
      if ((await Notification.requestPermission()) !== "granted") return setState("denied");
      await navigator.serviceWorker.register("/sw.js");
      const { pushManager } = await navigator.serviceWorker.ready;
      const sub = await pushManager.subscribe({
        userVisibleOnly: true,
        applicationServerKey: key,
      });
      const { response } = await customerApi.POST("/customer/push", {
        body: sub.toJSON() as { endpoint: string; keys: { p256dh: string; auth: string } },
      });
      setState(response.ok ? "on" : "failed");
    } catch {
      setState("failed");
    }
  }

  if (state === "hidden") return null;
  const text = {
    "ios-hint": "อยากรับแจ้งเตือนเวลา? กดแชร์ แล้วเลือก “เพิ่มไปยังหน้าจอโฮม” จากนั้นเปิดจากไอคอน",
    on: "เปิดการแจ้งเตือนเวลาแล้ว",
    denied: "เบราว์เซอร์ปิดการแจ้งเตือนอยู่ เวลาที่เหลือยังดูได้ในหน้านี้",
    failed: "เปิดการแจ้งเตือนไม่สำเร็จ",
  };
  if (state === "offer" || state === "busy" || state === "failed") {
    return (
      <div className="flex flex-col items-center gap-1">
        {state === "failed" && <p className="text-sm">{text.failed}</p>}
        <Button
          variant="outline"
          size="sm"
          disabled={state === "busy"}
          onClick={() => void subscribe()}
        >
          รับการแจ้งเตือนเวลา
        </Button>
      </div>
    );
  }
  return (
    <p role="status" className="text-muted-foreground text-center text-sm">
      {text[state]}
    </p>
  );
}
