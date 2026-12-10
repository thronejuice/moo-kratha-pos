"use client";

import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { useEffect, useState } from "react";

import {
  Armchair,
  Building2,
  Calculator,
  ChartColumn,
  ChefHat,
  ClipboardCheck,
  Flame,
  LayoutGrid,
  LogOut,
  type LucideIcon,
  Menu,
  Monitor,
  Package,
  ScrollText,
  Settings,
  UserRound,
  Users,
  UtensilsCrossed,
  X,
} from "lucide-react";

import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { ROLE_LABELS } from "@/lib/api-errors";
import { retrySession } from "@/lib/auth/session";

import { useAuth } from "./auth-provider";
import { BRANCH_CHOSEN_KEY, BranchPicker, BranchSwitcher } from "./branch";

type NavItem = { href: string; label: string; permission: string; icon: LucideIcon };

const NAV_GROUPS: { title: string; items: NavItem[] }[] = [
  {
    title: "หน้าร้าน",
    items: [
      { href: "/admin/pos", label: "โต๊ะ (POS)", permission: "sessions.read", icon: LayoutGrid },
      { href: "/monitor", label: "จอมอนิเตอร์", permission: "sessions.read", icon: Monitor },
      { href: "/kitchen", label: "จอครัว", permission: "orders.read", icon: ChefHat },
      {
        href: "/admin/approvals",
        label: "รออนุมัติ",
        permission: "approvals.decide",
        icon: ClipboardCheck,
      },
    ],
  },
  {
    title: "จัดการร้าน",
    items: [
      { href: "/admin/menu", label: "เมนูอาหาร", permission: "menu.read", icon: UtensilsCrossed },
      { href: "/admin/packages", label: "แพ็กเกจ", permission: "packages.read", icon: Package },
      { href: "/admin/pricing", label: "คำนวณราคา", permission: "packages.read", icon: Calculator },
      { href: "/admin/tables", label: "โต๊ะและโซน", permission: "tables.read", icon: Armchair },
      { href: "/admin/users", label: "ผู้ใช้งาน", permission: "users.read", icon: Users },
      { href: "/admin/branches", label: "สาขา", permission: "branches.read", icon: Building2 },
      { href: "/admin/settings", label: "ตั้งค่าร้าน", permission: "settings.read", icon: Settings },
    ],
  },
  {
    title: "รายงาน",
    items: [
      { href: "/admin/reports", label: "รายงาน", permission: "reports.read", icon: ChartColumn },
      { href: "/admin/audit", label: "บันทึกการใช้งาน", permission: "audit.read", icon: ScrollText },
    ],
  },
];

// The few screens floor staff switch between all day; everything else sits behind "เพิ่มเติม" on a phone.
const TABS: NavItem[] = [
  { href: "/admin/pos", label: "โต๊ะ", permission: "sessions.read", icon: LayoutGrid },
  { href: "/kitchen", label: "ครัว", permission: "orders.read", icon: ChefHat },
  { href: "/admin/approvals", label: "อนุมัติ", permission: "approvals.decide", icon: ClipboardCheck },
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

  const groups = mustChange
    ? []
    : NAV_GROUPS.map((g) => ({ ...g, items: g.items.filter((n) => can(n.permission)) })).filter(
        (g) => g.items.length > 0,
      );
  const tabs = mustChange ? [] : TABS.filter((t) => can(t.permission));
  const active = (href: string) => pathname.startsWith(href);

  return (
    <div className="bg-background min-h-screen md:grid md:grid-cols-[15rem_minmax(0,1fr)]">
      <a
        href="#main"
        className="bg-background sr-only rounded-md border px-3 py-2 focus:not-sr-only focus:absolute focus:top-2 focus:left-2 focus:z-50 print:hidden"
      >
        ข้ามไปเนื้อหา
      </a>
      <aside
        id="admin-nav"
        className={`${menuOpen ? "fixed inset-0 z-40 flex" : "hidden"} bg-sidebar text-sidebar-foreground border-sidebar-border flex-col gap-4 overflow-y-auto border-r p-3 md:sticky md:top-0 md:flex md:h-screen print:hidden`}
      >
        <div className="flex items-center gap-2 px-2 pt-1">
          <Link href="/admin" className="flex items-center gap-2 font-semibold">
            <span className="bg-primary text-primary-foreground flex size-8 items-center justify-center rounded-lg">
              <Flame className="size-4" aria-hidden />
            </span>
            Moo Kratha POS
          </Link>
          <Button
            variant="ghost"
            size="icon"
            className="ml-auto md:hidden"
            aria-label="ปิดเมนู"
            onClick={() => setMenuOpen(false)}
          >
            <X aria-hidden />
          </Button>
        </div>
        <nav aria-label="เมนูหลัก" className="flex flex-col gap-4 text-sm">
          {groups.map((g) => (
            <div key={g.title} className="flex flex-col gap-0.5">
              <p className="text-muted-foreground px-2 pb-1 text-xs">{g.title}</p>
              {g.items.map((n) => (
                <Link
                  key={n.href}
                  href={n.href}
                  aria-current={active(n.href) ? "page" : undefined}
                  onClick={() => setMenuOpen(false)}
                  className={`flex min-h-10 items-center gap-2.5 rounded-md px-2 md:min-h-8 ${
                    active(n.href)
                      ? "bg-card text-primary font-medium shadow-xs"
                      : "hover:bg-sidebar-accent text-sidebar-foreground/80"
                  }`}
                >
                  <n.icon className="size-4 shrink-0" aria-hidden />
                  {n.label}
                </Link>
              ))}
            </div>
          ))}
        </nav>
        <div className="border-sidebar-border mt-auto flex flex-col gap-2 border-t pt-3 text-sm">
          {severalBranches && !mustChange ? (
            <BranchSwitcher branches={branches} current={user.branch.id} />
          ) : (
            <span className="text-muted-foreground px-2">{user.branch.name}</span>
          )}
          <Link
            href={ACCOUNT_PATH}
            onClick={() => setMenuOpen(false)}
            className="hover:bg-sidebar-accent flex min-h-10 items-center gap-2.5 rounded-md px-2 md:min-h-8"
          >
            <UserRound className="size-4 shrink-0" aria-hidden />
            <span className="truncate">
              {user.display_name} · {ROLE_LABELS[user.role.code] ?? user.role.name}
            </span>
          </Link>
          <Button variant="outline" size="sm" onClick={() => void logout()}>
            <LogOut aria-hidden />
            ออกจากระบบ
          </Button>
        </div>
      </aside>

      <div className="flex min-w-0 flex-col">
        <header className="bg-sidebar border-sidebar-border flex items-center gap-2 border-b px-4 py-2.5 md:hidden print:hidden">
          <span className="bg-primary text-primary-foreground flex size-7 items-center justify-center rounded-md">
            <Flame className="size-4" aria-hidden />
          </span>
          <span className="font-semibold">Moo Kratha POS</span>
          <span className="text-muted-foreground ml-auto truncate text-sm">{user.branch.name}</span>
        </header>
        <main
          id="main"
          tabIndex={-1}
          className="flex-1 p-4 pb-24 outline-none md:p-6 md:pb-6 print:p-0"
        >
          {mustChange && (
            <Alert role="alert" className="mx-auto mb-4 max-w-md">
              <AlertDescription>ต้องเปลี่ยนรหัสผ่านก่อนใช้งานต่อ</AlertDescription>
            </Alert>
          )}
          {mustChange && pathname !== ACCOUNT_PATH ? null : children}
        </main>
      </div>

      <nav
        aria-label="เมนูลัด"
        className="bg-card fixed inset-x-0 bottom-0 z-30 grid border-t pb-[env(safe-area-inset-bottom)] md:hidden print:hidden"
        style={{ gridTemplateColumns: `repeat(${tabs.length + 1}, minmax(0, 1fr))` }}
      >
        {tabs.map((t) => (
          <Link
            key={t.href}
            href={t.href}
            aria-current={active(t.href) ? "page" : undefined}
            className={`flex min-h-14 flex-col items-center justify-center gap-0.5 text-xs ${
              active(t.href) ? "text-primary font-medium" : "text-muted-foreground"
            }`}
          >
            <t.icon className="size-5" aria-hidden />
            {t.label}
          </Link>
        ))}
        <button
          type="button"
          aria-expanded={menuOpen}
          aria-controls="admin-nav"
          onClick={() => setMenuOpen((v) => !v)}
          className="text-muted-foreground flex min-h-14 flex-col items-center justify-center gap-0.5 text-xs"
        >
          <Menu className="size-5" aria-hidden />
          เพิ่มเติม
        </button>
      </nav>
    </div>
  );
}
