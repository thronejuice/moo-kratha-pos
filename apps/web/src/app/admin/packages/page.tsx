import type { Metadata } from "next";
import { PackagesPage } from "@/features/packages/packages-page";

export const metadata: Metadata = { title: "แพ็กเกจ" };

export default function Page() {
  return <PackagesPage />;
}
