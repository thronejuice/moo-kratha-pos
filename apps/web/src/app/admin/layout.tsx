import { Suspense } from "react";

import { AdminShell } from "@/features/auth/admin-shell";

export default function AdminLayout({ children }: { children: React.ReactNode }) {
  // Dynamic routes such as /admin/pos/receipt/[id] cannot be prerendered, and the shell reads the pathname.
  return (
    <Suspense fallback={<p className="text-muted-foreground p-8">กำลังโหลด…</p>}>
      <AdminShell>{children}</AdminShell>
    </Suspense>
  );
}
