import { Suspense } from "react";

import { MonitorPage } from "@/features/monitor/monitor-page";

export default function Page() {
  return (
    <Suspense fallback={<p className="text-muted-foreground p-8">กำลังโหลด…</p>}>
      <MonitorPage />
    </Suspense>
  );
}
