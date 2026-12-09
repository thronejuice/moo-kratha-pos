"use client";

import Link from "next/link";
import { useCallback, useEffect, useState } from "react";

import { Alert, AlertDescription } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { useAuth } from "@/features/auth/auth-provider";
import { api } from "@/lib/api-client";
import { errorMessage } from "@/lib/api-errors";

import {
  ConfirmDeleteDialog,
  type FloorTable,
  TableDialog,
  type Zone,
  ZoneDialog,
} from "./table-dialogs";

type Dialogs =
  | { kind: "none" }
  | { kind: "zone"; zone?: Zone }
  | { kind: "table"; table?: FloorTable }
  | { kind: "delete-zone"; zone: Zone }
  | { kind: "delete-table"; table: FloorTable };

function TableCard({
  table,
  canWrite,
  onEdit,
  onDelete,
}: {
  table: FloorTable;
  canWrite: boolean;
  onEdit: () => void;
  onDelete: () => void;
}) {
  return (
    <li
      className={`flex flex-col gap-2 rounded-lg border p-3 ${table.is_active ? "" : "opacity-60"}`}
      aria-label={`โต๊ะ ${table.code}`}
    >
      <div className="flex items-center justify-between">
        <span className="text-lg font-semibold">{table.code}</span>
        {!table.is_active && <Badge variant="secondary">ปิดใช้งาน</Badge>}
      </div>
      <span className="text-muted-foreground text-sm">{table.seats} ที่นั่ง</span>
      {canWrite && (
        <div className="flex gap-2">
          <Button variant="outline" size="sm" onClick={onEdit}>
            แก้ไข
          </Button>
          <Button
            variant="outline"
            size="sm"
            render={
              <Link href={`/admin/tables/${table.id}/qr`} aria-label={`ป้าย QR ${table.code}`} />
            }
          >
            QR
          </Button>
          <Button variant="outline" size="sm" onClick={onDelete}>
            ลบ
          </Button>
        </div>
      )}
    </li>
  );
}

export function TablesPage() {
  const { can } = useAuth();
  const canRead = can("tables.read");
  const canWrite = can("tables.write");
  const [zones, setZones] = useState<Zone[]>([]);
  const [tables, setTables] = useState<FloorTable[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [dialog, setDialog] = useState<Dialogs>({ kind: "none" });

  const load = useCallback(async () => {
    const [z, t] = await Promise.all([api.GET("/admin/zones"), api.GET("/admin/tables")]);
    setLoading(false);
    if (z.error || !z.data) return setError(errorMessage(z.error));
    if (t.error || !t.data) return setError(errorMessage(t.error));
    setError(null);
    setZones(z.data.data);
    setTables(t.data.data);
  }, []);

  useEffect(() => {
    if (!canRead) return;
    const t = setTimeout(() => void load(), 0);
    return () => clearTimeout(t);
  }, [canRead, load]);

  if (!canRead) {
    return (
      <Alert role="alert">
        <AlertDescription>คุณไม่มีสิทธิ์ดูโต๊ะและโซน</AlertDescription>
      </Alert>
    );
  }

  const close = () => setDialog({ kind: "none" });
  type Group = { key: string; zone?: Zone; tables: FloorTable[] };
  const all: Group[] = [
    ...zones.map((z) => ({ key: z.id, zone: z, tables: tables.filter((t) => t.zone_id === z.id) })),
    { key: "none", tables: tables.filter((t) => !t.zone_id) },
  ];
  const groups = all.filter((g) => g.zone || g.tables.length > 0);

  return (
    <div className="mx-auto flex max-w-5xl flex-col gap-6">
      <div className="flex flex-wrap items-center gap-3">
        <h1 className="flex-1 text-2xl font-semibold">โต๊ะและโซน</h1>
        {canWrite && (
          <>
            <Button variant="outline" onClick={() => setDialog({ kind: "zone" })}>
              เพิ่มโซน
            </Button>
            <Button onClick={() => setDialog({ kind: "table" })}>เพิ่มโต๊ะ</Button>
          </>
        )}
      </div>

      {error && (
        <Alert variant="destructive" role="alert">
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      )}

      {!loading && !error && tables.length === 0 && zones.length === 0 && (
        <p className="text-muted-foreground">ยังไม่มีโต๊ะหรือโซน</p>
      )}

      {groups.map((g) => (
        <section
          key={g.key}
          aria-label={g.zone?.name ?? "ไม่ระบุโซน"}
          className="flex flex-col gap-3"
        >
          <div className="flex items-center gap-2">
            <h2 className="text-lg font-medium">{g.zone?.name ?? "ไม่ระบุโซน"}</h2>
            {g.zone && !g.zone.is_active && <Badge variant="secondary">ปิดใช้งาน</Badge>}
            {canWrite && g.zone && (
              <>
                <Button
                  variant="outline"
                  size="sm"
                  onClick={() => setDialog({ kind: "zone", zone: g.zone })}
                >
                  แก้ไขโซน
                </Button>
                <Button
                  variant="outline"
                  size="sm"
                  onClick={() => setDialog({ kind: "delete-zone", zone: g.zone as Zone })}
                >
                  ลบโซน
                </Button>
              </>
            )}
          </div>
          {g.tables.length === 0 ? (
            <p className="text-muted-foreground text-sm">ยังไม่มีโต๊ะในโซนนี้</p>
          ) : (
            <ul className="grid grid-cols-2 gap-3 sm:grid-cols-3 md:grid-cols-4">
              {g.tables.map((t) => (
                <TableCard
                  key={t.id}
                  table={t}
                  canWrite={canWrite}
                  onEdit={() => setDialog({ kind: "table", table: t })}
                  onDelete={() => setDialog({ kind: "delete-table", table: t })}
                />
              ))}
            </ul>
          )}
        </section>
      ))}

      {dialog.kind === "zone" && (
        <ZoneDialog
          key={dialog.zone?.id ?? "new"}
          zone={dialog.zone}
          open
          onOpenChange={(o) => !o && close()}
          onDone={() => void load()}
        />
      )}
      {dialog.kind === "table" && (
        <TableDialog
          key={dialog.table?.id ?? "new"}
          table={dialog.table}
          zones={zones}
          open
          onOpenChange={(o) => !o && close()}
          onDone={() => void load()}
        />
      )}
      {dialog.kind === "delete-table" && (
        <ConfirmDeleteDialog
          open
          onOpenChange={(o) => !o && close()}
          title={`ลบโต๊ะ ${dialog.table.code}`}
          description="การลบไม่สามารถย้อนกลับได้ หากเคยมีการใช้งานโต๊ะนี้แล้วให้ปิดใช้งานแทน"
          onConfirm={async () => {
            const { error: err } = await api.DELETE("/admin/tables/{id}", {
              params: { path: { id: dialog.table.id } },
            });
            if (err) return errorMessage(err);
            void load();
            return null;
          }}
        />
      )}
      {dialog.kind === "delete-zone" && (
        <ConfirmDeleteDialog
          open
          onOpenChange={(o) => !o && close()}
          title={`ลบโซน ${dialog.zone.name}`}
          description="ลบได้เฉพาะโซนที่ไม่มีโต๊ะอยู่ และไม่สามารถย้อนกลับได้"
          onConfirm={async () => {
            const { error: err } = await api.DELETE("/admin/zones/{id}", {
              params: { path: { id: dialog.zone.id } },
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
