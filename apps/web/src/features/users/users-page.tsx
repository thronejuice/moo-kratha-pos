"use client";

import { useCallback, useEffect, useState } from "react";

import { Alert, AlertDescription } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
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
import { api } from "@/lib/api-client";
import { errorMessage, ROLE_LABELS } from "@/lib/api-errors";

import {
  CreateUserDialog,
  EditUserDialog,
  ResetPasswordDialog,
  type Branch,
  type Role,
  type User,
} from "./user-dialogs";

const PAGE_SIZE = 20;

export function formatDateTime(iso?: string) {
  if (!iso) return "—";
  return new Date(iso).toLocaleString("th-TH", {
    timeZone: "Asia/Bangkok",
    dateStyle: "short",
    timeStyle: "short",
  });
}

function StatusBadge({ user }: { user: User }) {
  if (!user.is_active) return <Badge variant="secondary">ปิดใช้งาน</Badge>;
  if (user.locked_until && new Date(user.locked_until) > new Date()) {
    return <Badge variant="destructive">ถูกล็อก</Badge>;
  }
  return <Badge>ใช้งาน</Badge>;
}

export function UsersPage() {
  const { user: me, can } = useAuth();
  const [query, setQuery] = useState("");
  const [offset, setOffset] = useState(0);
  const [rows, setRows] = useState<User[]>([]);
  const [total, setTotal] = useState(0);
  const [roles, setRoles] = useState<Role[]>([]);
  const [branches, setBranches] = useState<Branch[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [creating, setCreating] = useState(false);
  const [editing, setEditing] = useState<User | null>(null);
  const [resetting, setResetting] = useState<User | null>(null);

  const canRead = can("users.read");
  const canWrite = can("users.write");
  const canReadRoles = can("roles.read");
  const canAssignBranches = can("branches.write");

  const load = useCallback(async () => {
    setLoading(true);
    const { data, error: err } = await api.GET("/admin/users", {
      params: { query: { q: query || undefined, limit: PAGE_SIZE, offset } },
    });
    setLoading(false);
    if (err || !data) return setError(errorMessage(err));
    setError(null);
    setRows(data.data);
    setTotal(data.meta.total);
  }, [query, offset]);

  useEffect(() => {
    if (!canRead) return;
    // Debounce typing in the search box.
    const t = setTimeout(() => void load(), 250);
    return () => clearTimeout(t);
  }, [canRead, load]);

  useEffect(() => {
    if (!canWrite || !canReadRoles) return;
    void api.GET("/admin/roles").then(({ data }) => {
      if (data) setRoles(data.data);
    });
  }, [canWrite, canReadRoles]);

  useEffect(() => {
    if (!canWrite || !canAssignBranches) return;
    void api.GET("/admin/branches").then(({ data }) => {
      if (data) setBranches(data.data);
    });
  }, [canWrite, canAssignBranches]);

  if (!canRead) {
    return (
      <Alert role="alert">
        <AlertDescription>คุณไม่มีสิทธิ์ดูรายชื่อผู้ใช้งาน</AlertDescription>
      </Alert>
    );
  }

  // You can only grant roles at or below your own privilege (roles arrive most privileged first).
  const myRoleIndex = roles.findIndex((r) => r.code === me?.role.code);
  const assignable = myRoleIndex >= 0 ? roles.slice(myRoleIndex) : [];
  const canManage = (u: User) => {
    const idx = roles.findIndex((r) => r.code === u.role.code);
    return canWrite && myRoleIndex >= 0 && idx >= myRoleIndex;
  };

  return (
    <div className="mx-auto flex max-w-5xl flex-col gap-4">
      <div className="flex flex-wrap items-center gap-3">
        <h1 className="flex-1 text-2xl font-semibold">ผู้ใช้งาน</h1>
        <Input
          aria-label="ค้นหาผู้ใช้"
          placeholder="ค้นหาชื่อผู้ใช้หรือชื่อที่แสดง"
          className="w-64"
          value={query}
          onChange={(e) => {
            setOffset(0);
            setQuery(e.target.value);
          }}
        />
        {canWrite && assignable.length > 0 && (
          <Button onClick={() => setCreating(true)}>เพิ่มผู้ใช้</Button>
        )}
      </div>

      {error && (
        <Alert variant="destructive" role="alert">
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      )}

      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>ชื่อผู้ใช้</TableHead>
            <TableHead>ชื่อที่แสดง</TableHead>
            <TableHead>บทบาท</TableHead>
            <TableHead>สาขา</TableHead>
            <TableHead>สถานะ</TableHead>
            <TableHead>เข้าใช้ล่าสุด</TableHead>
            <TableHead className="text-right">จัดการ</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {rows.map((u) => (
            <TableRow key={u.id}>
              <TableCell className="font-mono">{u.username}</TableCell>
              <TableCell>{u.display_name}</TableCell>
              <TableCell>{ROLE_LABELS[u.role.code] ?? u.role.name}</TableCell>
              <TableCell>
                {u.role.code === "owner" || u.role.code === "admin"
                  ? "ทุกสาขา"
                  : u.branches.map((b) => b.name).join(", ")}
              </TableCell>
              <TableCell>
                <StatusBadge user={u} />
              </TableCell>
              <TableCell>{formatDateTime(u.last_login_at)}</TableCell>
              <TableCell className="space-x-2 text-right">
                {canManage(u) && (
                  <>
                    <Button variant="outline" size="sm" onClick={() => setEditing(u)}>
                      แก้ไข
                    </Button>
                    {u.id !== me?.id && (
                      <Button variant="outline" size="sm" onClick={() => setResetting(u)}>
                        รีเซ็ตรหัสผ่าน
                      </Button>
                    )}
                  </>
                )}
              </TableCell>
            </TableRow>
          ))}
          {!loading && rows.length === 0 && (
            <TableRow>
              <TableCell colSpan={7} className="text-muted-foreground text-center">
                ไม่พบผู้ใช้งาน
              </TableCell>
            </TableRow>
          )}
        </TableBody>
      </Table>

      <div className="text-muted-foreground flex items-center justify-between text-sm">
        <span>ทั้งหมด {total} คน</span>
        <div className="flex gap-2">
          <Button
            variant="outline"
            size="sm"
            disabled={offset === 0}
            onClick={() => setOffset(Math.max(0, offset - PAGE_SIZE))}
          >
            ก่อนหน้า
          </Button>
          <Button
            variant="outline"
            size="sm"
            disabled={offset + PAGE_SIZE >= total}
            onClick={() => setOffset(offset + PAGE_SIZE)}
          >
            ถัดไป
          </Button>
        </div>
      </div>

      {creating && (
        <CreateUserDialog
          open
          onOpenChange={setCreating}
          onDone={() => void load()}
          roles={assignable}
          branches={branches}
          defaultBranch={me?.branch.id}
        />
      )}
      {editing && (
        <EditUserDialog
          key={editing.id}
          user={editing}
          isSelf={editing.id === me?.id}
          roles={assignable}
          branches={branches}
          open
          onOpenChange={(o) => !o && setEditing(null)}
          onDone={() => void load()}
        />
      )}
      {resetting && (
        <ResetPasswordDialog
          key={resetting.id}
          user={resetting}
          open
          onOpenChange={(o) => !o && setResetting(null)}
          onDone={() => void load()}
        />
      )}
    </div>
  );
}
