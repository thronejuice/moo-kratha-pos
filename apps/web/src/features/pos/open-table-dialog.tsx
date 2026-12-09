"use client";

import { useEffect, useState } from "react";

import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Label } from "@/components/ui/label";
import { NativeSelect } from "@/features/users/native-select";
import { api } from "@/lib/api-client";
import { errorMessage } from "@/lib/api-errors";
import type { components } from "@/lib/api/schema";

import { GuestCounts, type GuestType, toGuestInputs } from "./guest-counts";
import type { TableCardData } from "./pos-types";

type Pkg = components["schemas"]["Package"];

export function OpenTableDialog({
  table,
  open,
  onOpenChange,
  onDone,
}: {
  table: TableCardData;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onDone: (sessionId: string) => void;
}) {
  const [pkgs, setPkgs] = useState<Pkg[]>([]);
  const [types, setTypes] = useState<GuestType[]>([]);
  const [pkgId, setPkgId] = useState("");
  const [counts, setCounts] = useState<Record<string, string>>({});
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    let live = true;
    void (async () => {
      const [p, g] = await Promise.all([api.GET("/admin/packages"), api.GET("/admin/guest-types")]);
      if (!live) return;
      if (p.error || !p.data) return setError(errorMessage(p.error));
      if (g.error || !g.data) return setError(errorMessage(g.error));
      const activePkgs = p.data.data.filter((x) => x.is_active);
      const activeTypes = g.data.data.filter((x) => x.is_active);
      setPkgs(activePkgs);
      setTypes(activeTypes);
      setPkgId(activePkgs[0]?.id ?? "");
    })();
    return () => {
      live = false;
    };
  }, []);

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    const guests = toGuestInputs(counts);
    if (!guests) return setError("กรุณาระบุจำนวนลูกค้าอย่างน้อย 1 คน (จำนวนเต็ม 1–500)");
    setError(null);
    setBusy(true);
    const res = await api.POST("/pos/tables/{id}/open", {
      params: { path: { id: table.id } },
      body: { package_id: pkgId, guests },
    });
    setBusy(false);
    if (res.error || !res.data) return setError(errorMessage(res.error));
    onDone(res.data.data.id);
  }

  const pkg = pkgs.find((p) => p.id === pkgId);
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <form onSubmit={submit} className="flex flex-col gap-4" noValidate>
          <DialogHeader>
            <DialogTitle>เปิดโต๊ะ {table.code}</DialogTitle>
          </DialogHeader>
          {error && (
            <Alert variant="destructive" role="alert">
              <AlertDescription>{error}</AlertDescription>
            </Alert>
          )}
          <div className="flex flex-col gap-2">
            <Label htmlFor="open-package">แพ็กเกจ</Label>
            <NativeSelect
              id="open-package"
              value={pkgId}
              onChange={(e) => setPkgId(e.target.value)}
            >
              {pkgs.map((p) => (
                <option key={p.id} value={p.id}>
                  {p.name} — {p.price} บาท ({p.duration_minutes} นาที)
                </option>
              ))}
            </NativeSelect>
            {pkgs.length === 0 && (
              <p className="text-muted-foreground text-sm">ยังไม่มีแพ็กเกจที่เปิดใช้งาน</p>
            )}
          </div>
          <GuestCounts types={types} counts={counts} onChange={setCounts} />
          {pkg && (
            <p className="text-muted-foreground text-sm">
              เวลารับประทาน {pkg.duration_minutes} นาที นับจากกดเปิดโต๊ะ
            </p>
          )}
          <DialogFooter>
            <Button type="submit" disabled={busy || !pkgId}>
              {busy ? "กำลังเปิดโต๊ะ…" : "เปิดโต๊ะ"}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
