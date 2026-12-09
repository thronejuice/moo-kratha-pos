import type { Metadata } from "next";
import { Suspense } from "react";

import { KitchenPage } from "@/features/kitchen/kitchen-page";

export const metadata: Metadata = { title: "จอครัว" };

export default function Page() {
  return (
    <Suspense fallback={<p className="text-muted-foreground p-8">กำลังโหลด…</p>}>
      <KitchenPage />
    </Suspense>
  );
}
