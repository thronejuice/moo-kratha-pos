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
          <CardDescription>ระบบบริหารจัดการร้านหมูกะทะ (Phase 0: Foundation)</CardDescription>
        </CardHeader>
        <CardContent>
          <ApiStatus />
          <Link href="/admin/users" className={`${buttonVariants()} mt-4`}>
            เข้าสู่ระบบพนักงาน
          </Link>
        </CardContent>
      </Card>
    </main>
  );
}
