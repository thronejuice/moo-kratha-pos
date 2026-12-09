import type { Metadata } from "next";
import { AuditPage } from "@/features/audit/audit-page";

export const metadata: Metadata = { title: "บันทึกการใช้งาน" };

export default function Page() {
  return <AuditPage />;
}
