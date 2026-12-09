import Link from "next/link";

import { buttonVariants } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { ApiStatus } from "@/features/system/api-status";

export default function Home() {
  return (
    <main className="mx-auto flex min-h-screen max-w-2xl flex-col justify-center p-8">
      <Card>
        <CardHeader>
          <CardTitle className="text-3xl">Moo Kratha POS</CardTitle>
          <CardDescription>
            ระบบหน้าร้านหมูกะทะ สำหรับพนักงาน: เปิดโต๊ะ รับออเดอร์ และเก็บเงินในที่เดียว
          </CardDescription>
        </CardHeader>
        <CardContent>
          <ApiStatus />
          <Link href="/admin" className={`${buttonVariants()} mt-4`}>
            เข้าสู่ระบบพนักงาน
          </Link>
        </CardContent>
      </Card>
    </main>
  );
}
