"use client";

import { useCallback, useEffect, useState } from "react";

import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { useAuth } from "@/features/auth/auth-provider";
import { formatDateTime } from "@/features/users/users-page";
import { api } from "@/lib/api-client";
import { errorMessage } from "@/lib/api-errors";
import type { components } from "@/lib/api/schema";

type AuditLog = components["schemas"]["AuditLog"];
const PAGE_SIZE = 25;

export function AuditPage() {
  const { can } = useAuth();
  const [action, setAction] = useState("");
  const [offset, setOffset] = useState(0);
  const [rows, setRows] = useState<AuditLog[]>([]);
  const [total, setTotal] = useState(0);
  const [error, setError] = useState<string | null>(null);
  const allowed = can("audit.read");

  const load = useCallback(async () => {
    const { data, error: err } = await api.GET("/admin/audit-logs", {
      params: { query: { action: action || undefined, limit: PAGE_SIZE, offset } },
    });
    if (err || !data) return setError(errorMessage(err));
    setError(null);
    setRows(data.data);
    setTotal(data.meta.total);
  }, [action, offset]);

  useEffect(() => {
    if (!allowed) return;
    const t = setTimeout(() => void load(), 250);
    return () => clearTimeout(t);
  }, [allowed, load]);

  if (!allowed) {
    return (
      <Alert role="alert">
        <AlertDescription>คุณไม่มีสิทธิ์ดูบันทึกการใช้งาน</AlertDescription>
      </Alert>
    );
  }

  return (
    <div className="mx-auto flex max-w-5xl flex-col gap-4">
      <div className="flex flex-wrap items-center gap-3">
        <h1 className="flex-1 text-2xl font-semibold">บันทึกการใช้งาน</h1>
        <Input
          aria-label="กรองตามการกระทำ"
          placeholder="เช่น user.create"
          className="w-64"
          value={action}
          onChange={(e) => {
            setOffset(0);
            setAction(e.target.value.trim());
          }}
        />
      </div>
      {error && (
        <Alert variant="destructive" role="alert">
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      )}
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>เวลา</TableHead>
            <TableHead>การกระทำ</TableHead>
            <TableHead>ข้อมูล</TableHead>
            <TableHead>IP</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {rows.map((r) => (
            <TableRow key={r.id}>
              <TableCell>{formatDateTime(r.created_at)}</TableCell>
              <TableCell className="font-mono text-xs">{r.action}</TableCell>
              <TableCell className="font-mono text-xs">
                {r.entity_type}
                {r.entity_id ? ` ${r.entity_id.slice(0, 8)}` : ""}
              </TableCell>
              <TableCell className="font-mono text-xs">{r.ip ?? "—"}</TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
      <div className="text-muted-foreground flex items-center justify-between text-sm">
        <span>ทั้งหมด {total} รายการ</span>
        <div className="flex gap-2">
          <Button
            variant="outline"
            size="sm"
            disabled={offset === 0}
            onClick={() => setOffset(Math.max(0, offset - PAGE_SIZE))}
          >
            ใหม่กว่า
          </Button>
          <Button
            variant="outline"
            size="sm"
            disabled={offset + PAGE_SIZE >= total}
            onClick={() => setOffset(offset + PAGE_SIZE)}
          >
            เก่ากว่า
          </Button>
        </div>
      </div>
    </div>
  );
}
