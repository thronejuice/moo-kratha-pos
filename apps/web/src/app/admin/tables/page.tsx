import type { Metadata } from "next";
import { TablesPage } from "@/features/tables/tables-page";

export const metadata: Metadata = { title: "โต๊ะและโซน" };

export default function Page() {
  return <TablesPage />;
}
