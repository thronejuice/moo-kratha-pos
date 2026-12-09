"use client";

import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { useEffect, useState } from "react";

import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { ROLE_LABELS } from "@/lib/api-errors";
import { retrySession } from "@/lib/auth/session";

import { useAuth } from "./auth-provider";
import { BRANCH_CHOSEN_KEY, BranchPicker, BranchSwitcher } from "./branch";

const NAV = [
  { href: "/admin/pos", label: "โต๊ะ (POS)", permission: "sessions.read" },
  { href: "/monitor", label: "จอมอนิเตอร์", permission: "sessions.read" },
  { href: "/kitchen", label: "จอครัว", permission: "orders.read" },
  { href: "/admin/approvals", label: "รออนุมัติ", permission: "approvals.decide" },
  { href: "/admin/users", label: "ผู้ใช้งาน", permission: "users.read" },
  { href: "/admin/branches", label: "สาขา", permission: "branches.read" },
  { href: "/admin/menu", label: "เมนูอาหาร", permission: "menu.read" },
  { href: "/admin/packages", label: "แพ็กเกจ", permission: "packages.read" },
  { href: "/admin/pricing", label: "คำนวณราคา", permission: "packages.read" },
  { href: "/admin/tables", label: "โต๊ะและโซน", permission: "tables.read" },
  { href: "/admin/settings", label: "ตั้งค่าร้าน", permission: "settings.read" },
  { href: "/admin/reports", label: "รายงาน", permission: "reports.read" },
  { href: "/admin/audit", label: "บันทึกการใช้งาน", permission: "audit.read" },
];

const ACCOUNT_PATH = "/admin/account";

/** Client-side guard and chrome for /admin/*. The API enforces permissions; this only shapes the UI. */
export function AdminShell({ children }: { children: React.ReactNode }) {
  const { status, user, can, logout } = useAuth();
  const router = useRouter();
  const pathname = usePathname();
  const [menuOpen, setMenuOpen] = useState(false);

  const mustChange = user?.must_change_password === true;
  useEffect(() => {
    if (status === "anonymous") router.replace(`/login?next=${encodeURIComponent(pathname)}`);
    if (mustChange && pathname !== ACCOUNT_PATH) router.replace(ACCOUNT_PATH);
  }, [status, mustChange, pathname, router]);

  if (status === "unreachable") {
    return (
      <div className="mx-auto flex max-w-md flex-col gap-4 p-8">
        <Alert variant="destructive" role="alert">
          <AlertDescription>เชื่อมต่อเซิร์ฟเวอร์ไม่ได้ กรุณาตรวจสอบเครือข่ายหรือแจ้งผู้ดูแลระบบ</AlertDescription>
        </Alert>
        <Button onClick={() => void retrySession()}>ลองอีกครั้ง</Button>
      </div>
    );
  }

  if (status !== "authenticated" || !user) {
    return (
      <p role="status" className="text-muted-foreground p-8">
        กำลังตรวจสอบสิทธิ์…
      </p>
    );
  }

  const branches = user.branches;
  const severalBranches = branches.length > 1;
  // Someone who may work in several branches chooses one per browser session (not while forced to change password).
  if (severalBranches && !mustChange && !sessionStorage.getItem(BRANCH_CHOSEN_KEY)) {
    return <BranchPicker branches={branches} />;
  }

  return (
    <div className="flex min-h-screen flex-col">
      <a
        href="#main"
        className="bg-background sr-only rounded-md border px-3 py-2 focus:not-sr-only focus:absolute focus:top-2 focus:left-2 focus:z-50 print:hidden"
      >
        ข้ามไปเนื้อหา
      </a>
      <header className="flex flex-wrap items-center gap-4 border-b px-6 py-3 print:hidden">
        <Link href="/admin" className="font-semibold">
          Moo Kratha POS
        </Link>
        <Button
          variant="outline"
          size="sm"
          className="ml-auto md:hidden"
          aria-expanded={menuOpen}
          aria-controls="admin-nav"
          onClick={() => setMenuOpen((v) => !v)}
        >
          {menuOpen ? "ปิดเมนู" : "เมนู"}
        </Button>
        <nav
          id="admin-nav"
          aria-label="เมนูหลัก"
          className={`${menuOpen ? "flex" : "hidden"} w-full flex-col gap-1 text-sm md:flex md:w-auto md:flex-1 md:flex-row md:flex-wrap md:gap-x-4 md:gap-y-1`}
        >
          {NAV.filter((n) => !mustChange && can(n.permission)).map((n) => (
            <Link
              key={n.href}
              href={n.href}
              aria-current={pathname.startsWith(n.href) ? "page" : undefined}
              onClick={() => setMenuOpen(false)}
              className={`py-2 whitespace-nowrap md:py-0 ${pathname.startsWith(n.href) ? "font-medium" : "text-muted-foreground"}`}
            >
              {n.label}
            </Link>
          ))}
        </nav>
        {severalBranches && !mustChange && (
          <BranchSwitcher branches={branches} current={user.branch.id} />
        )}
        {!severalBranches && (
          <span className="text-muted-foreground text-sm">{user.branch.name}</span>
        )}
        <Link
          href={ACCOUNT_PATH}
          className="text-muted-foreground text-sm underline-offset-4 hover:underline"
        >
          {user.display_name} · {ROLE_LABELS[user.role.code] ?? user.role.name}
        </Link>
        <Button variant="outline" size="sm" onClick={() => void logout()}>
          ออกจากระบบ
        </Button>
      </header>
      <main id="main" tabIndex={-1} className="flex-1 p-6 outline-none print:p-0">
        {mustChange && (
          <Alert role="alert" className="mx-auto mb-4 max-w-md">
            <AlertDescription>ต้องเปลี่ยนรหัสผ่านก่อนใช้งานต่อ</AlertDescription>
          </Alert>
        )}
        {mustChange && pathname !== ACCOUNT_PATH ? null : children}
      </main>
    </div>
  );
}
