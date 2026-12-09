import type { Metadata } from "next";
import { Suspense } from "react";

import { MonitorPage } from "@/features/monitor/monitor-page";

export const metadata: Metadata = { title: "จอมอนิเตอร์" };

export default function Page() {
  return (
    <Suspense fallback={<p className="text-muted-foreground p-8">กำลังโหลด…</p>}>
      <MonitorPage />
    </Suspense>
  );
}
