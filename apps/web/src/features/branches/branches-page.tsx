"use client";

import { useCallback, useEffect, useState } from "react";

import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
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
import { errorMessage } from "@/lib/api-errors";
import type { components } from "@/lib/api/schema";

type Branch = components["schemas"]["BranchSummary"];

function BranchDialog({
  branch,
  open,
  onOpenChange,
  onDone,
}: {
  branch: Branch | null;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onDone: () => void;
}) {
  const [name, setName] = useState(branch?.name ?? "");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setError(null);
    setBusy(true);
    const { error: err } = branch
      ? await api.PATCH("/admin/branches/{id}", {
          params: { path: { id: branch.id } },
          body: { name: name.trim() },
        })
      : await api.POST("/admin/branches", { body: { name: name.trim() } });
    setBusy(false);
    if (err) return setError(errorMessage(err));
    onDone();
    onOpenChange(false);
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <form onSubmit={submit} className="flex flex-col gap-4" noValidate>
          <DialogHeader>
            <DialogTitle>{branch ? "เปลี่ยนชื่อสาขา" : "เพิ่มสาขา"}</DialogTitle>
          </DialogHeader>
          {error && (
            <Alert variant="destructive" role="alert">
              <AlertDescription>{error}</AlertDescription>
            </Alert>
          )}
          <div className="flex flex-col gap-2">
            <Label htmlFor="branch-name">ชื่อสาขา</Label>
            <Input
              id="branch-name"
              value={name}
              maxLength={255}
              onChange={(e) => setName(e.target.value)}
              required
            />
          </div>
          <DialogFooter>
            <Button type="submit" disabled={busy || !name.trim()}>
              {busy ? "กำลังบันทึก…" : "บันทึก"}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

export function BranchesPage() {
  const { can } = useAuth();
  const canRead = can("branches.read");
  const canWrite = can("branches.write");
  const [rows, setRows] = useState<Branch[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [dialog, setDialog] = useState<{ branch: Branch | null } | null>(null);

  const [reloads, setReloads] = useState(0);
  const load = useCallback(() => setReloads((n) => n + 1), []);

  useEffect(() => {
    if (!canRead) return;
    void api.GET("/admin/branches").then(({ data, error: err }) => {
      if (err || !data) return setError(errorMessage(err));
      setError(null);
      setRows(data.data);
    });
  }, [canRead, reloads]);

  if (!canRead) {
    return (
      <Alert role="alert">
        <AlertDescription>คุณไม่มีสิทธิ์ดูสาขา</AlertDescription>
      </Alert>
    );
  }

  return (
    <div className="mx-auto flex max-w-3xl flex-col gap-4">
      <div className="flex items-center gap-3">
        <h1 className="flex-1 text-2xl font-semibold">สาขา</h1>
        {canWrite && <Button onClick={() => setDialog({ branch: null })}>เพิ่มสาขา</Button>}
      </div>
      {error && (
        <Alert variant="destructive" role="alert">
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      )}
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>ชื่อสาขา</TableHead>
            {canWrite && <TableHead className="text-right">จัดการ</TableHead>}
          </TableRow>
        </TableHeader>
        <TableBody>
          {rows.map((b) => (
            <TableRow key={b.id}>
              <TableCell>{b.name}</TableCell>
              {canWrite && (
                <TableCell className="text-right">
                  <Button variant="outline" size="sm" onClick={() => setDialog({ branch: b })}>
                    เปลี่ยนชื่อ
                  </Button>
                </TableCell>
              )}
            </TableRow>
          ))}
        </TableBody>
      </Table>
      {dialog && (
        <BranchDialog
          key={dialog.branch?.id ?? "new"}
          branch={dialog.branch}
          open
          onOpenChange={(open) => !open && setDialog(null)}
          onDone={load}
        />
      )}
    </div>
  );
}
