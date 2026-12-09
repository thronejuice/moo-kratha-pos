"use client";

import { useState } from "react";

import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { api } from "@/lib/api-client";
import { errorMessage } from "@/lib/api-errors";

const MIN_LENGTH = 10;

export function AccountPage() {
  const [current, setCurrent] = useState("");
  const [next, setNext] = useState("");
  const [confirm, setConfirm] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setError(null);
    if (next.length < MIN_LENGTH) return setError(`รหัสผ่านใหม่ต้องมีอย่างน้อย ${MIN_LENGTH} ตัวอักษร`);
    if (next !== confirm) return setError("รหัสผ่านใหม่และการยืนยันไม่ตรงกัน");
    setBusy(true);
    const { error: err } = await api.POST("/auth/change-password", {
      body: { current_password: current, new_password: next },
    });
    setBusy(false);
    if (err) return setError(errorMessage(err));
    // The server signed every session out, ours included. A full page load drops the stale in-memory token
    // without the admin shell racing us to /login?next=...
    // eslint-disable-next-line @next/next/no-location-assign-relative-destination -- full reload is intended
    window.location.assign("/login?changed=1");
  }

  return (
    <form onSubmit={submit} className="mx-auto flex max-w-md flex-col gap-4" noValidate>
      <h1 className="text-2xl font-semibold">เปลี่ยนรหัสผ่าน</h1>
      {error && (
        <Alert variant="destructive" role="alert">
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      )}
      <div className="flex flex-col gap-2">
        <Label htmlFor="current-password">รหัสผ่านปัจจุบัน</Label>
        <Input
          id="current-password"
          type="password"
          autoComplete="current-password"
          value={current}
          onChange={(e) => setCurrent(e.target.value)}
        />
      </div>
      <div className="flex flex-col gap-2">
        <Label htmlFor="new-password">รหัสผ่านใหม่ (อย่างน้อย {MIN_LENGTH} ตัวอักษร)</Label>
        <Input
          id="new-password"
          type="password"
          autoComplete="new-password"
          value={next}
          onChange={(e) => setNext(e.target.value)}
        />
      </div>
      <div className="flex flex-col gap-2">
        <Label htmlFor="confirm-password">ยืนยันรหัสผ่านใหม่</Label>
        <Input
          id="confirm-password"
          type="password"
          autoComplete="new-password"
          value={confirm}
          onChange={(e) => setConfirm(e.target.value)}
        />
      </div>
      <Button type="submit" disabled={busy || !current || !next || !confirm}>
        {busy ? "กำลังบันทึก…" : "เปลี่ยนรหัสผ่าน"}
      </Button>
      <p className="text-muted-foreground text-sm">
        เมื่อเปลี่ยนแล้วจะถูกออกจากระบบทุกอุปกรณ์และต้องเข้าสู่ระบบใหม่
      </p>
    </form>
  );
}
