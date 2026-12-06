"use client";

import { useCallback, useEffect, useState } from "react";

import { Alert, AlertDescription } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { useAuth } from "@/features/auth/auth-provider";
import { ConfirmDeleteDialog } from "@/features/tables/table-dialogs";
import { api } from "@/lib/api-client";
import { errorMessage } from "@/lib/api-errors";

import {
  type GuestType,
  GuestTypeDialog,
  type Package,
  PackageDialog,
  PackageItemsDialog,
} from "./package-dialogs";

type Dialogs =
  | { kind: "none" }
  | { kind: "package"; pkg?: Package }
  | { kind: "items"; pkg: Package }
  | { kind: "delete-package"; pkg: Package }
  | { kind: "guest"; guestType?: GuestType }
  | { kind: "delete-guest"; guestType: GuestType };

const baht = new Intl.NumberFormat("th-TH", { style: "currency", currency: "THB" });

export function heightLabel(g: GuestType): string {
  const { min_height_cm: min, max_height_cm: max } = g;
  if (min == null && max == null) return "ทุกความสูง";
  if (min == null) return `ต่ำกว่า ${max} ซม.`;
  if (max == null) return `ตั้งแต่ ${min} ซม.`;
  return `${min}–${max} ซม.`;
}

export function PackagesPage() {
  const { can } = useAuth();
  const canRead = can("packages.read");
  const canWrite = can("packages.write");
  const canPickItems = canWrite && can("menu.read");
  const [packages, setPackages] = useState<Package[]>([]);
  const [guestTypes, setGuestTypes] = useState<GuestType[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [dialog, setDialog] = useState<Dialogs>({ kind: "none" });

  const load = useCallback(async () => {
    const [p, g] = await Promise.all([api.GET("/admin/packages"), api.GET("/admin/guest-types")]);
    setLoading(false);
    if (p.error || !p.data) return setError(errorMessage(p.error));
    if (g.error || !g.data) return setError(errorMessage(g.error));
    setError(null);
    setPackages(p.data.data);
    setGuestTypes(g.data.data);
  }, []);

  useEffect(() => {
    if (!canRead) return;
    const t = setTimeout(() => void load(), 0);
    return () => clearTimeout(t);
  }, [canRead, load]);

  if (!canRead) {
    return (
      <Alert role="alert">
        <AlertDescription>คุณไม่มีสิทธิ์ดูแพ็กเกจ</AlertDescription>
      </Alert>
    );
  }

  const close = () => setDialog({ kind: "none" });

  return (
    <div className="mx-auto flex max-w-5xl flex-col gap-8">
      {error && (
        <Alert variant="destructive" role="alert">
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      )}

      <section aria-label="แพ็กเกจ" className="flex flex-col gap-3">
        <div className="flex items-center gap-3">
          <h1 className="flex-1 text-2xl font-semibold">แพ็กเกจบุฟเฟ่ต์</h1>
          {canWrite && <Button onClick={() => setDialog({ kind: "package" })}>เพิ่มแพ็กเกจ</Button>}
        </div>
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>ชื่อ</TableHead>
              <TableHead>ราคา/หัว</TableHead>
              <TableHead>ระยะเวลา</TableHead>
              <TableHead>แจ้งเตือน</TableHead>
              <TableHead>เมนู</TableHead>
              <TableHead>สถานะ</TableHead>
              {canWrite && <TableHead className="text-right">จัดการ</TableHead>}
            </TableRow>
          </TableHeader>
          <TableBody>
            {packages.map((p) => (
              <TableRow key={p.id}>
                <TableCell>{p.name}</TableCell>
                <TableCell>{baht.format(p.price)}</TableCell>
                <TableCell>{p.duration_minutes} นาที</TableCell>
                <TableCell>
                  {p.warning_offsets_minutes.length
                    ? p.warning_offsets_minutes.map((m) => `${m} นาที`).join(", ")
                    : "—"}
                </TableCell>
                <TableCell>{p.item_ids.length} รายการ</TableCell>
                <TableCell>
                  {p.is_active ? <Badge>ใช้งาน</Badge> : <Badge variant="secondary">ปิดใช้งาน</Badge>}
                </TableCell>
                {canWrite && (
                  <TableCell className="space-x-2 text-right">
                    {canPickItems && (
                      <Button
                        variant="outline"
                        size="sm"
                        onClick={() => setDialog({ kind: "items", pkg: p })}
                      >
                        เลือกเมนู
                      </Button>
                    )}
                    <Button
                      variant="outline"
                      size="sm"
                      onClick={() => setDialog({ kind: "package", pkg: p })}
                    >
                      แก้ไข
                    </Button>
                    <Button
                      variant="outline"
                      size="sm"
                      onClick={() => setDialog({ kind: "delete-package", pkg: p })}
                    >
                      ลบ
                    </Button>
                  </TableCell>
                )}
              </TableRow>
            ))}
            {!loading && packages.length === 0 && (
              <TableRow>
                <TableCell colSpan={canWrite ? 7 : 6} className="text-muted-foreground text-center">
                  ยังไม่มีแพ็กเกจ
                </TableCell>
              </TableRow>
            )}
          </TableBody>
        </Table>
      </section>

      <section aria-label="ประเภทลูกค้า" className="flex flex-col gap-3">
        <div className="flex items-center gap-3">
          <h2 className="flex-1 text-xl font-semibold">ประเภทลูกค้า</h2>
          {canWrite && (
            <Button variant="outline" onClick={() => setDialog({ kind: "guest" })}>
              เพิ่มประเภทลูกค้า
            </Button>
          )}
        </div>
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>ชื่อ</TableHead>
              <TableHead>ราคา</TableHead>
              <TableHead>ความสูง</TableHead>
              <TableHead>สถานะ</TableHead>
              {canWrite && <TableHead className="text-right">จัดการ</TableHead>}
            </TableRow>
          </TableHeader>
          <TableBody>
            {guestTypes.map((g) => (
              <TableRow key={g.id}>
                <TableCell>{g.name}</TableCell>
                <TableCell>
                  {g.price_percent === 0 ? "ฟรี" : `${g.price_percent}% ของแพ็กเกจ`}
                </TableCell>
                <TableCell>{heightLabel(g)}</TableCell>
                <TableCell>
                  {g.is_active ? <Badge>ใช้งาน</Badge> : <Badge variant="secondary">ปิดใช้งาน</Badge>}
                </TableCell>
                {canWrite && (
                  <TableCell className="space-x-2 text-right">
                    <Button
                      variant="outline"
                      size="sm"
                      onClick={() => setDialog({ kind: "guest", guestType: g })}
                    >
                      แก้ไข
                    </Button>
                    <Button
                      variant="outline"
                      size="sm"
                      onClick={() => setDialog({ kind: "delete-guest", guestType: g })}
                    >
                      ลบ
                    </Button>
                  </TableCell>
                )}
              </TableRow>
            ))}
            {!loading && guestTypes.length === 0 && (
              <TableRow>
                <TableCell colSpan={canWrite ? 5 : 4} className="text-muted-foreground text-center">
                  ยังไม่มีประเภทลูกค้า
                </TableCell>
              </TableRow>
            )}
          </TableBody>
        </Table>
      </section>

      {dialog.kind === "package" && (
        <PackageDialog
          key={dialog.pkg?.id ?? "new"}
          pkg={dialog.pkg}
          open
          onOpenChange={(o) => !o && close()}
          onDone={() => void load()}
        />
      )}
      {dialog.kind === "items" && (
        <PackageItemsDialog
          key={dialog.pkg.id}
          pkg={dialog.pkg}
          open
          onOpenChange={(o) => !o && close()}
          onDone={() => void load()}
        />
      )}
      {dialog.kind === "guest" && (
        <GuestTypeDialog
          key={dialog.guestType?.id ?? "new"}
          guestType={dialog.guestType}
          open
          onOpenChange={(o) => !o && close()}
          onDone={() => void load()}
        />
      )}
      {dialog.kind === "delete-package" && (
        <ConfirmDeleteDialog
          open
          onOpenChange={(o) => !o && close()}
          title={`ลบแพ็กเกจ ${dialog.pkg.name}`}
          description="การลบไม่สามารถย้อนกลับได้ หากเคยมีการใช้งานแพ็กเกจนี้แล้วให้ปิดใช้งานแทน"
          onConfirm={async () => {
            const { error: err } = await api.DELETE("/admin/packages/{id}", {
              params: { path: { id: dialog.pkg.id } },
            });
            if (err) return errorMessage(err);
            void load();
            return null;
          }}
        />
      )}
      {dialog.kind === "delete-guest" && (
        <ConfirmDeleteDialog
          open
          onOpenChange={(o) => !o && close()}
          title={`ลบประเภทลูกค้า ${dialog.guestType.name}`}
          description="การลบไม่สามารถย้อนกลับได้ หากเคยมีการใช้งานแล้วให้ปิดใช้งานแทน"
          onConfirm={async () => {
            const { error: err } = await api.DELETE("/admin/guest-types/{id}", {
              params: { path: { id: dialog.guestType.id } },
            });
            if (err) return errorMessage(err);
            void load();
            return null;
          }}
        />
      )}
    </div>
  );
}
