import type { Metadata } from "next";
import { UsersPage } from "@/features/users/users-page";

export const metadata: Metadata = { title: "ผู้ใช้งาน" };

export default function Page() {
  return <UsersPage />;
}
