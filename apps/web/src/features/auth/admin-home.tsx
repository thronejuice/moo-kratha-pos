"use client";

import { useRouter } from "next/navigation";
import { useEffect } from "react";

import { useAuth } from "./auth-provider";

/** /admin lands each role on the first page it can use: floor staff on the table board, kitchen on its screen, others on users. */
export function AdminHome() {
  const { status, can } = useAuth();
  const router = useRouter();
  useEffect(() => {
    if (status !== "authenticated") return;
    router.replace(
      can("sessions.read") ? "/admin/pos" : can("orders.read") ? "/kitchen" : "/admin/users",
    );
  }, [status, can, router]);
  return (
    <p role="status" className="text-muted-foreground">
      กำลังโหลด…
    </p>
  );
}
