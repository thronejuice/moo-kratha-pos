import type { Metadata } from "next";
import { Suspense } from "react";

import { CustomerPage } from "@/features/customer/customer-page";

// A table's QR code leads here. Keep it out of search results.
export const metadata: Metadata = {
  title: "สั่งอาหาร · Moo Kratha POS",
  robots: { index: false, follow: false },
};

export default function Page() {
  return (
    <Suspense
      fallback={
        <p role="status" className="text-muted-foreground py-10 text-center">
          กำลังโหลด…
        </p>
      }
    >
      <CustomerPage />
    </Suspense>
  );
}
