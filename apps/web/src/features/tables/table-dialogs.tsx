"use client";

import { useState } from "react";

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
import { NativeSelect } from "@/features/users/native-select";
import { api } from "@/lib/api-client";
import { errorMessage } from "@/lib/api-errors";
import type { components } from "@/lib/api/schema";

export type Zone = components["schemas"]["Zone"];
export type FloorTable = components["schemas"]["Table"];

type BaseProps = { open: boolean; onOpenChange: (open: boolean) => void; onDone: () => void };

function FormError({ message }: { message: string | null }) {
  if (!message) return null;
  return (
    <Alert variant="destructive" role="alert">
      <AlertDescription>{message}</AlertDescription>
    </Alert>
  );
}

function intOrNull(raw: string): number | null {
  if (!/^\d+$/.test(raw.trim())) return null;
  return Number(raw);
}

export function ZoneDialog({ zone, open, onOpenChange, onDone }: BaseProps & { zone?: Zone }) {
  const [name, setName] = useState(zone?.name ?? "");
  const [sort, setSort] = useState(String(zone?.sort_order ?? 0));
  const [active, setActive] = useState(zone?.is_active ?? true);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    const sortOrder = intOrNull(sort);
    if (sortOrder === null) return setError("ลำดับต้องเป็นจำนวนเต็มตั้งแต่ 0");
    setError(null);
    setBusy(true);
    const res = zone
      ? await api.PATCH("/admin/zones/{id}", {
          params: { path: { id: zone.id } },
          body: { name, sort_order: sortOrder, is_active: active },
        })
      : await api.POST("/admin/zones", { body: { name, sort_order: sortOrder } });
    setBusy(false);
    if (res.error) return setError(errorMessage(res.error));
    onDone();
    onOpenChange(false);
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <form onSubmit={submit} className="flex flex-col gap-4" noValidate>
          <DialogHeader>
            <DialogTitle>{zone ? "แก้ไขโซน" : "เพิ่มโซน"}</DialogTitle>
          </DialogHeader>
          <FormError message={error} />
          <div className="flex flex-col gap-2">
            <Label htmlFor="zone-name">ชื่อโซน</Label>
            <Input id="zone-name" value={name} onChange={(e) => setName(e.target.value)} />
          </div>
          <div className="flex flex-col gap-2">
            <Label htmlFor="zone-sort">ลำดับการแสดง</Label>
            <Input
              id="zone-sort"
              inputMode="numeric"
              value={sort}
              onChange={(e) => setSort(e.target.value)}
            />
          </div>
          {zone && (
            <label className="flex items-center gap-2 text-sm">
              <input
                type="checkbox"
                checked={active}
                onChange={(e) => setActive(e.target.checked)}
              />
              เปิดใช้งาน
            </label>
          )}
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

export function TableDialog({
  table,
  zones,
  open,
  onOpenChange,
  onDone,
}: BaseProps & { table?: FloorTable; zones: Zone[] }) {
  const [code, setCode] = useState(table?.code ?? "");
  const [seats, setSeats] = useState(String(table?.seats ?? 4));
  const [zoneId, setZoneId] = useState(table?.zone_id ?? "");
  const [sort, setSort] = useState(String(table?.sort_order ?? 0));
  const [active, setActive] = useState(table?.is_active ?? true);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    const seatCount = intOrNull(seats);
    const sortOrder = intOrNull(sort);
    if (seatCount === null || seatCount < 1 || seatCount > 100) {
      return setError("จำนวนที่นั่งต้องอยู่ระหว่าง 1–100");
    }
    if (sortOrder === null) return setError("ลำดับต้องเป็นจำนวนเต็มตั้งแต่ 0");
    setError(null);
    setBusy(true);
    const res = table
      ? await api.PATCH("/admin/tables/{id}", {
          params: { path: { id: table.id } },
          body: {
            code,
            seats: seatCount,
            sort_order: sortOrder,
            is_active: active,
            ...(zoneId ? { zone_id: zoneId } : { clear_zone: true }),
          },
        })
      : await api.POST("/admin/tables", {
          body: { code, seats: seatCount, sort_order: sortOrder, zone_id: zoneId || null },
        });
    setBusy(false);
    if (res.error) return setError(errorMessage(res.error));
    onDone();
    onOpenChange(false);
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <form onSubmit={submit} className="flex flex-col gap-4" noValidate>
          <DialogHeader>
            <DialogTitle>{table ? "แก้ไขโต๊ะ" : "เพิ่มโต๊ะ"}</DialogTitle>
          </DialogHeader>
          <FormError message={error} />
          <div className="flex flex-col gap-2">
            <Label htmlFor="table-code">รหัสโต๊ะ</Label>
            <Input id="table-code" value={code} onChange={(e) => setCode(e.target.value)} />
          </div>
          <div className="flex flex-col gap-2">
            <Label htmlFor="table-seats">จำนวนที่นั่ง</Label>
            <Input
              id="table-seats"
              inputMode="numeric"
              value={seats}
              onChange={(e) => setSeats(e.target.value)}
            />
          </div>
          <div className="flex flex-col gap-2">
            <Label htmlFor="table-zone">โซน</Label>
            <NativeSelect
              id="table-zone"
              value={zoneId}
              onChange={(e) => setZoneId(e.target.value)}
            >
              <option value="">ไม่ระบุโซน</option>
              {zones.map((z) => (
                <option key={z.id} value={z.id}>
                  {z.name}
                  {z.is_active ? "" : " (ปิดใช้งาน)"}
                </option>
              ))}
            </NativeSelect>
          </div>
          <div className="flex flex-col gap-2">
            <Label htmlFor="table-sort">ลำดับการแสดง</Label>
            <Input
              id="table-sort"
              inputMode="numeric"
              value={sort}
              onChange={(e) => setSort(e.target.value)}
            />
          </div>
          {table && (
            <label className="flex items-center gap-2 text-sm">
              <input
                type="checkbox"
                checked={active}
                onChange={(e) => setActive(e.target.checked)}
              />
              เปิดใช้งาน
            </label>
          )}
          <DialogFooter>
            <Button type="submit" disabled={busy || !code.trim()}>
              {busy ? "กำลังบันทึก…" : "บันทึก"}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

/** Confirmation for deleting a table or a zone. */
export function ConfirmDeleteDialog({
  title,
  description,
  onConfirm,
  open,
  onOpenChange,
}: {
  title: string;
  description: string;
  onConfirm: () => Promise<string | null>;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function confirm() {
    setBusy(true);
    const msg = await onConfirm();
    setBusy(false);
    if (msg) return setError(msg);
    onOpenChange(false);
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
        </DialogHeader>
        <p className="text-sm">{description}</p>
        <FormError message={error} />
        <DialogFooter>
          <Button variant="outline" onClick={() => onOpenChange(false)}>
            ยกเลิก
          </Button>
          <Button variant="destructive" disabled={busy} onClick={() => void confirm()}>
            {busy ? "กำลังลบ…" : "ลบ"}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
