import type { Metadata } from "next";
import { PricingPage } from "@/features/packages/pricing-page";

export const metadata: Metadata = { title: "คำนวณราคา" };

export default function Page() {
  return <PricingPage />;
}
