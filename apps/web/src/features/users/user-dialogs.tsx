"use client";

import { useState } from "react";

import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { api } from "@/lib/api-client";
import { errorMessage, ROLE_LABELS } from "@/lib/api-errors";
import type { components } from "@/lib/api/schema";

import { NativeSelect } from "./native-select";

export type User = components["schemas"]["User"];
export type Role = components["schemas"]["Role"];
export type Branch = components["schemas"]["BranchSummary"];

/** Branch checkboxes for the user form. The first checked branch in the list is the user's home branch. */
function BranchChecks({
  branches,
  value,
  onChange,
}: {
  branches: Branch[];
  value: string[];
  onChange: (ids: string[]) => void;
}) {
  return (
    <fieldset className="flex flex-col gap-2">
      <legend className="text-sm font-medium">สาขาที่เข้าได้</legend>
      {branches.map((b) => (
        <label key={b.id} className="flex items-center gap-2 text-sm">
          <input
            type="checkbox"
            checked={value.includes(b.id)}
            onChange={(e) =>
              onChange(
                branches
                  .map((x) => x.id)
                  .filter((id) => (id === b.id ? e.target.checked : value.includes(id))),
              )
            }
          />
          {b.name}
        </label>
      ))}
      <p className="text-muted-foreground text-xs">
        สาขาแรกในรายการที่เลือกคือสาขาหลัก เจ้าของและผู้ดูแลเข้าได้ทุกสาขาเสมอ
      </p>
    </fieldset>
  );
}

type BaseProps = { open: boolean; onOpenChange: (open: boolean) => void; onDone: () => void };

function RoleOptions({ roles }: { roles: Role[] }) {
  return roles.map((r) => (
    <option key={r.id} value={r.id}>
      {ROLE_LABELS[r.code] ?? r.name}
    </option>
  ));
}

export function CreateUserDialog({
  open,
  onOpenChange,
  onDone,
  roles,
  branches = [],
  defaultBranch,
}: BaseProps & { roles: Role[]; branches?: Branch[]; defaultBranch?: string }) {
  const [username, setUsername] = useState("");
  const [displayName, setDisplayName] = useState("");
  const [password, setPassword] = useState("");
  const [roleId, setRoleId] = useState(roles.at(-1)?.id ?? "");
  const [branchIds, setBranchIds] = useState<string[]>(defaultBranch ? [defaultBranch] : []);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setError(null);
    setBusy(true);
    const { error: err } = await api.POST("/admin/users", {
      body: {
        username,
        display_name: displayName,
        password,
        role_id: roleId || roles.at(-1)?.id || "",
        ...(branches.length > 0 ? { branch_ids: branchIds } : {}),
      },
    });
    setBusy(false);
    if (err) return setError(errorMessage(err));
    setUsername("");
    setDisplayName("");
    setPassword("");
    onDone();
    onOpenChange(false);
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <form onSubmit={submit} className="flex flex-col gap-4" noValidate>
          <DialogHeader>
            <DialogTitle>เพิ่มผู้ใช้งาน</DialogTitle>
            <DialogDescription>ชื่อผู้ใช้ใช้ตัวอักษร a-z ตัวเลข . _ - ยาว 3–50 ตัว</DialogDescription>
          </DialogHeader>
          {error && (
            <Alert variant="destructive" role="alert">
              <AlertDescription>{error}</AlertDescription>
            </Alert>
          )}
          <div className="flex flex-col gap-2">
            <Label htmlFor="new-username">ชื่อผู้ใช้</Label>
            <Input
              id="new-username"
              autoCapitalize="none"
              value={username}
              onChange={(e) => setUsername(e.target.value)}
              required
            />
          </div>
          <div className="flex flex-col gap-2">
            <Label htmlFor="new-display">ชื่อที่แสดง</Label>
            <Input
              id="new-display"
              value={displayName}
              onChange={(e) => setDisplayName(e.target.value)}
              required
            />
          </div>
          <div className="flex flex-col gap-2">
            <Label htmlFor="new-role">บทบาท</Label>
            <NativeSelect id="new-role" value={roleId} onChange={(e) => setRoleId(e.target.value)}>
              <RoleOptions roles={roles} />
            </NativeSelect>
          </div>
          <div className="flex flex-col gap-2">
            <Label htmlFor="new-password">รหัสผ่านเริ่มต้น (อย่างน้อย 10 ตัวอักษร)</Label>
            <Input
              id="new-password"
              type="password"
              autoComplete="new-password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              required
            />
          </div>
          {branches.length > 0 && (
            <BranchChecks branches={branches} value={branchIds} onChange={setBranchIds} />
          )}
          <DialogFooter>
            <Button
              type="submit"
              disabled={
                busy ||
                !username ||
                !displayName ||
                !password ||
                (branches.length > 0 && branchIds.length === 0)
              }
            >
              {busy ? "กำลังบันทึก…" : "สร้างผู้ใช้"}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

export function EditUserDialog({
  user,
  isSelf,
  roles,
  open,
  onOpenChange,
  onDone,
  branches = [],
}: BaseProps & { user: User; isSelf: boolean; roles: Role[]; branches?: Branch[] }) {
  const [displayName, setDisplayName] = useState(user.display_name);
  const [roleId, setRoleId] = useState(user.role.id);
  const [active, setActive] = useState(user.is_active);
  const [branchIds, setBranchIds] = useState(user.branches.map((b) => b.id));
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setError(null);
    const body: components["schemas"]["UpdateUserRequest"] = {};
    if (displayName.trim() !== user.display_name) body.display_name = displayName.trim();
    if (roleId !== user.role.id) body.role_id = roleId;
    if (active !== user.is_active) body.is_active = active;
    const before = user.branches.map((b) => b.id);
    if (
      branches.length > 0 &&
      (branchIds.length !== before.length || branchIds.some((id) => !before.includes(id)))
    ) {
      body.branch_ids = branchIds;
    }
    if (Object.keys(body).length === 0) return onOpenChange(false);

    setBusy(true);
    const { error: err } = await api.PATCH("/admin/users/{id}", {
      params: { path: { id: user.id } },
      body,
    });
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
            <DialogTitle>แก้ไข {user.username}</DialogTitle>
            <DialogDescription>
              {isSelf
                ? "คุณไม่สามารถเปลี่ยนบทบาทหรือปิดใช้งานบัญชีของตัวเองได้"
                : "การปิดใช้งานจะออกจากระบบทุกอุปกรณ์ของผู้ใช้ทันที"}
            </DialogDescription>
          </DialogHeader>
          {error && (
            <Alert variant="destructive" role="alert">
              <AlertDescription>{error}</AlertDescription>
            </Alert>
          )}
          <div className="flex flex-col gap-2">
            <Label htmlFor="edit-display">ชื่อที่แสดง</Label>
            <Input
              id="edit-display"
              value={displayName}
              onChange={(e) => setDisplayName(e.target.value)}
              required
            />
          </div>
          <div className="flex flex-col gap-2">
            <Label htmlFor="edit-role">บทบาท</Label>
            <NativeSelect
              id="edit-role"
              value={roleId}
              disabled={isSelf}
              onChange={(e) => setRoleId(e.target.value)}
            >
              <RoleOptions
                roles={roles.some((r) => r.id === user.role.id) ? roles : [user.role, ...roles]}
              />
            </NativeSelect>
          </div>
          <label className="flex items-center gap-2 text-sm">
            <input
              type="checkbox"
              checked={active}
              disabled={isSelf}
              onChange={(e) => setActive(e.target.checked)}
            />
            เปิดใช้งานบัญชี
          </label>
          {branches.length > 0 && (
            <BranchChecks branches={branches} value={branchIds} onChange={setBranchIds} />
          )}
          <DialogFooter>
            <Button
              type="submit"
              disabled={
                busy || !displayName.trim() || (branches.length > 0 && branchIds.length === 0)
              }
            >
              {busy ? "กำลังบันทึก…" : "บันทึก"}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

export function ResetPasswordDialog({
  user,
  open,
  onOpenChange,
  onDone,
}: BaseProps & { user: User }) {
  const [temporary, setTemporary] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  function close(next: boolean) {
    if (!next) setTemporary(null); // the temporary password is shown once and dropped on close
    setError(null);
    onOpenChange(next);
  }

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setError(null);
    setBusy(true);
    const { data, error: err } = await api.POST("/admin/users/{id}/reset-password", {
      params: { path: { id: user.id } },
    });
    setBusy(false);
    if (!data) return setError(errorMessage(err));
    setTemporary(data.data.temporary_password);
    onDone();
  }

  return (
    <Dialog open={open} onOpenChange={close}>
      <DialogContent>
        <form onSubmit={submit} className="flex flex-col gap-4" noValidate>
          <DialogHeader>
            <DialogTitle>รีเซ็ตรหัสผ่าน {user.username}</DialogTitle>
            <DialogDescription>
              ระบบจะสร้างรหัสผ่านชั่วคราวให้ ผู้ใช้จะถูกออกจากระบบทุกอุปกรณ์ บัญชีที่ถูกล็อกจะปลดล็อก
              และต้องตั้งรหัสผ่านใหม่เองเมื่อเข้าสู่ระบบ
            </DialogDescription>
          </DialogHeader>
          {error && (
            <Alert variant="destructive" role="alert">
              <AlertDescription>{error}</AlertDescription>
            </Alert>
          )}
          {temporary && (
            <div className="flex flex-col gap-2">
              <Label htmlFor="temporary-password">รหัสผ่านชั่วคราว (แสดงครั้งเดียว)</Label>
              <div className="flex gap-2">
                <Input id="temporary-password" readOnly value={temporary} className="font-mono" />
                <Button
                  type="button"
                  variant="outline"
                  onClick={() => void navigator.clipboard?.writeText(temporary)}
                >
                  คัดลอก
                </Button>
              </div>
              <p className="text-muted-foreground text-sm">ให้ผู้ใช้เปลี่ยนรหัสผ่านทันทีหลังเข้าสู่ระบบ</p>
            </div>
          )}
          <DialogFooter>
            {temporary ? (
              <Button type="button" onClick={() => close(false)}>
                เสร็จสิ้น
              </Button>
            ) : (
              <Button type="submit" disabled={busy}>
                {busy ? "กำลังบันทึก…" : "สร้างรหัสผ่านชั่วคราว"}
              </Button>
            )}
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
