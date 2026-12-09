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
  const [from, setFrom] = useState("");
  const [to, setTo] = useState("");
  const [actor, setActor] = useState<{ id: string; name: string } | null>(null);
  const [offset, setOffset] = useState(0);
  const [rows, setRows] = useState<AuditLog[]>([]);
  const [total, setTotal] = useState(0);
  const [error, setError] = useState<string | null>(null);
  const allowed = can("audit.read");

  const load = useCallback(async () => {
    const { data, error: err } = await api.GET("/admin/audit-logs", {
      params: {
        query: {
          action: action || undefined,
          actor_user_id: actor?.id,
          from: from || undefined,
          to: to || undefined,
          limit: PAGE_SIZE,
          offset,
        },
      },
    });
    if (err || !data) return setError(errorMessage(err));
    setError(null);
    setRows(data.data);
    setTotal(data.meta.total);
  }, [action, actor, from, to, offset]);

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

  // Any filter change starts again from the newest records.
  const filter = (set: (v: string) => void) => (e: React.ChangeEvent<HTMLInputElement>) => {
    setOffset(0);
    set(e.target.value.trim());
  };

  return (
    <div className="mx-auto flex max-w-5xl flex-col gap-4">
      <div className="flex flex-wrap items-center gap-3">
        <h1 className="flex-1 text-2xl font-semibold">บันทึกการใช้งาน</h1>
        <label className="flex items-center gap-2 text-sm">
          ตั้งแต่วันที่
          <Input type="date" className="w-40" value={from} onChange={filter(setFrom)} />
        </label>
        <label className="flex items-center gap-2 text-sm">
          ถึงวันที่
          <Input type="date" className="w-40" value={to} onChange={filter(setTo)} />
        </label>
        <Input
          aria-label="กรองตามการกระทำ"
          placeholder="เช่น user.create"
          className="w-64"
          value={action}
          onChange={filter(setAction)}
        />
      </div>
      {actor && (
        <Button
          variant="outline"
          size="sm"
          className="self-start"
          onClick={() => {
            setOffset(0);
            setActor(null);
          }}
        >
          ผู้ใช้: {actor.name} ✕ เลิกกรอง
        </Button>
      )}
      {error && (
        <Alert variant="destructive" role="alert">
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      )}
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>เวลา</TableHead>
            <TableHead>ผู้ใช้</TableHead>
            <TableHead>การกระทำ</TableHead>
            <TableHead>ข้อมูล</TableHead>
            <TableHead>IP</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {rows.map((r) => (
            <TableRow key={r.id}>
              <TableCell>{formatDateTime(r.created_at)}</TableCell>
              <TableCell>
                {r.actor_user_id && r.actor_name ? (
                  <button
                    type="button"
                    className="underline"
                    title="ดูเฉพาะผู้ใช้นี้"
                    onClick={() => {
                      setOffset(0);
                      setActor({ id: r.actor_user_id!, name: r.actor_name! });
                    }}
                  >
                    {r.actor_name}
                  </button>
                ) : (
                  "—"
                )}
              </TableCell>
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
