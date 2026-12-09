import type { Metadata } from "next";
import { BranchesPage } from "@/features/branches/branches-page";

export const metadata: Metadata = { title: "สาขา" };

export default function Page() {
  return <BranchesPage />;
}
