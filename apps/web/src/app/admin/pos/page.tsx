import type { Metadata } from "next";
import { PosPage } from "@/features/pos/pos-page";

export const metadata: Metadata = { title: "โต๊ะ (POS)" };

export default function Page() {
  return <PosPage />;
}
