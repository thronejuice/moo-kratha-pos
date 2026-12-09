import type { Metadata } from "next";
import { MenuPage } from "@/features/menu/menu-page";

export const metadata: Metadata = { title: "เมนูอาหาร" };

export default function Page() {
  return <MenuPage />;
}
