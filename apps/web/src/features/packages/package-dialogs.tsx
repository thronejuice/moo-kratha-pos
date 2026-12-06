"use client";

import { useEffect, useState } from "react";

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
import { errorMessage } from "@/lib/api-errors";
import type { components } from "@/lib/api/schema";

import { parseMoney, parseOptionalWhole, parsePercent, parseWarnings, parseWhole } from "./parse";

export type Package = components["schemas"]["Package"];
export type GuestType = components["schemas"]["GuestType"];
type MenuItem = components["schemas"]["MenuItem"];

type BaseProps = { open: boolean; onOpenChange: (open: boolean) => void; onDone: () => void };

function FormError({ message }: { message: string | null }) {
  if (!message) return null;
  return (
    <Alert variant="destructive" role="alert">
      <AlertDescription>{message}</AlertDescription>
    </Alert>
  );
}

function Field({ id, label, children }: { id: string; label: string; children: React.ReactNode }) {
  return (
    <div className="flex flex-col gap-2">
      <Label htmlFor={id}>{label}</Label>
      {children}
    </div>
  );
}

export function PackageDialog({ pkg, open, onOpenChange, onDone }: BaseProps & { pkg?: Package }) {
  const [name, setName] = useState(pkg?.name ?? "");
  const [description, setDescription] = useState(pkg?.description ?? "");
  const [price, setPrice] = useState(pkg ? String(pkg.price) : "");
  const [duration, setDuration] = useState(pkg ? String(pkg.duration_minutes) : "90");
  const [warnings, setWarnings] = useState(pkg ? pkg.warning_offsets_minutes.join(", ") : "15, 5");
  const [sort, setSort] = useState(String(pkg?.sort_order ?? 0));
  const [active, setActive] = useState(pkg?.is_active ?? true);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    const amount = parseMoney(price);
    const minutes = parseWhole(duration);
    const offsets = parseWarnings(warnings);
    const sortOrder = parseWhole(sort);
    if (amount === null) return setError("ราคาต้องเป็นตัวเลข ทศนิยมไม่เกิน 2 ตำแหน่ง");
    if (minutes === null || minutes < 15 || minutes > 720) {
      return setError("ระยะเวลาต้องอยู่ระหว่าง 15–720 นาที");
    }
    if (offsets === null) return setError("เวลาแจ้งเตือนต้องเป็นตัวเลขนาที คั่นด้วยจุลภาค เช่น 15, 5");
    if (sortOrder === null) return setError("ลำดับต้องเป็นจำนวนเต็มตั้งแต่ 0");
    setError(null);
    setBusy(true);
    const body = {
      name,
      description,
      price: amount,
      duration_minutes: minutes,
      warning_offsets_minutes: offsets,
      sort_order: sortOrder,
    };
    const res = pkg
      ? await api.PATCH("/admin/packages/{id}", {
          params: { path: { id: pkg.id } },
          body: { ...body, is_active: active },
        })
      : await api.POST("/admin/packages", { body });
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
            <DialogTitle>{pkg ? "แก้ไขแพ็กเกจ" : "เพิ่มแพ็กเกจ"}</DialogTitle>
            <DialogDescription>ราคาต่อหัวของผู้ใหญ่ รวม VAT แล้ว</DialogDescription>
          </DialogHeader>
          <FormError message={error} />
          <Field id="pkg-name" label="ชื่อแพ็กเกจ">
            <Input id="pkg-name" value={name} onChange={(e) => setName(e.target.value)} />
          </Field>
          <Field id="pkg-desc" label="รายละเอียด">
            <Input
              id="pkg-desc"
              value={description}
              onChange={(e) => setDescription(e.target.value)}
            />
          </Field>
          <Field id="pkg-price" label="ราคา (บาทต่อหัว)">
            <Input
              id="pkg-price"
              inputMode="decimal"
              value={price}
              onChange={(e) => setPrice(e.target.value)}
            />
          </Field>
          <Field id="pkg-duration" label="ระยะเวลา (นาที)">
            <Input
              id="pkg-duration"
              inputMode="numeric"
              value={duration}
              onChange={(e) => setDuration(e.target.value)}
            />
          </Field>
          <Field id="pkg-warn" label="แจ้งเตือนก่อนหมดเวลา (นาที คั่นด้วยจุลภาค)">
            <Input id="pkg-warn" value={warnings} onChange={(e) => setWarnings(e.target.value)} />
          </Field>
          <Field id="pkg-sort" label="ลำดับการแสดง">
            <Input
              id="pkg-sort"
              inputMode="numeric"
              value={sort}
              onChange={(e) => setSort(e.target.value)}
            />
          </Field>
          {pkg && (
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
            <Button type="submit" disabled={busy || !name.trim() || !price.trim()}>
              {busy ? "กำลังบันทึก…" : "บันทึก"}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

export function PackageItemsDialog({
  pkg,
  open,
  onOpenChange,
  onDone,
}: BaseProps & { pkg: Package }) {
  const [items, setItems] = useState<MenuItem[] | null>(null);
  const [selected, setSelected] = useState<Set<string>>(new Set(pkg.item_ids));
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    void api
      .GET("/admin/menu-items", { params: { query: { pricing_type: "included" } } })
      .then(({ data, error: err }) => {
        if (err || !data) return setError(errorMessage(err));
        setItems(data.data);
      });
  }, []);

  function toggle(id: string) {
    setSelected((prev) => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
  }

  async function save() {
    setBusy(true);
    const { error: err } = await api.PUT("/admin/packages/{id}/items", {
      params: { path: { id: pkg.id } },
      body: { item_ids: [...selected] },
    });
    setBusy(false);
    if (err) return setError(errorMessage(err));
    onDone();
    onOpenChange(false);
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>เมนูในแพ็กเกจ {pkg.name}</DialogTitle>
          <DialogDescription>เลือกเมนูที่ลูกค้าแพ็กเกจนี้สั่งได้ (เฉพาะเมนูแบบรวมในแพ็กเกจ)</DialogDescription>
        </DialogHeader>
        <FormError message={error} />
        <ul className="flex max-h-72 flex-col gap-2 overflow-y-auto">
          {items?.map((it) => (
            <li key={it.id}>
              <label className="flex items-center gap-2 text-sm">
                <input
                  type="checkbox"
                  checked={selected.has(it.id)}
                  onChange={() => toggle(it.id)}
                />
                {it.name}
                {!it.is_active && <span className="text-muted-foreground">(ปิดขาย)</span>}
              </label>
            </li>
          ))}
          {items?.length === 0 && (
            <li className="text-muted-foreground text-sm">ยังไม่มีเมนูแบบรวมในแพ็กเกจ</li>
          )}
        </ul>
        <DialogFooter>
          <Button disabled={busy || items === null} onClick={() => void save()}>
            {busy ? "กำลังบันทึก…" : "บันทึก"}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

export function GuestTypeDialog({
  guestType,
  open,
  onOpenChange,
  onDone,
}: BaseProps & { guestType?: GuestType }) {
  const [name, setName] = useState(guestType?.name ?? "");
  const [percent, setPercent] = useState(guestType ? String(guestType.price_percent) : "100");
  const [minH, setMinH] = useState(
    guestType?.min_height_cm != null ? String(guestType.min_height_cm) : "",
  );
  const [maxH, setMaxH] = useState(
    guestType?.max_height_cm != null ? String(guestType.max_height_cm) : "",
  );
  const [sort, setSort] = useState(String(guestType?.sort_order ?? 0));
  const [active, setActive] = useState(guestType?.is_active ?? true);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    const pct = parsePercent(percent);
    const min = parseOptionalWhole(minH);
    const max = parseOptionalWhole(maxH);
    const sortOrder = parseWhole(sort);
    if (pct === null) return setError("เปอร์เซ็นต์ต้องอยู่ระหว่าง 0–100 ทศนิยมไม่เกิน 2 ตำแหน่ง");
    if (min === null || max === null) return setError("ความสูงต้องเป็นจำนวนเต็ม (ซม.) หรือเว้นว่าง");
    if (sortOrder === null) return setError("ลำดับต้องเป็นจำนวนเต็มตั้งแต่ 0");
    if (min !== undefined && max !== undefined && max <= min) {
      return setError("ความสูงสูงสุดต้องมากกว่าความสูงต่ำสุด");
    }
    setError(null);
    setBusy(true);
    const res = guestType
      ? await api.PATCH("/admin/guest-types/{id}", {
          params: { path: { id: guestType.id } },
          body: {
            name,
            price_percent: pct,
            sort_order: sortOrder,
            is_active: active,
            ...(min === undefined ? { clear_min_height: true } : { min_height_cm: min }),
            ...(max === undefined ? { clear_max_height: true } : { max_height_cm: max }),
          },
        })
      : await api.POST("/admin/guest-types", {
          body: {
            name,
            price_percent: pct,
            sort_order: sortOrder,
            ...(min === undefined ? {} : { min_height_cm: min }),
            ...(max === undefined ? {} : { max_height_cm: max }),
          },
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
            <DialogTitle>{guestType ? "แก้ไขประเภทลูกค้า" : "เพิ่มประเภทลูกค้า"}</DialogTitle>
            <DialogDescription>
              ลูกค้าจ่ายตามเปอร์เซ็นต์ของราคาแพ็กเกจ (100 = เต็มราคา, 0 = ฟรี) ช่วงความสูงเว้นว่างได้ (ต่ำสุดรวมค่านั้น
              สูงสุดไม่รวม)
            </DialogDescription>
          </DialogHeader>
          <FormError message={error} />
          <Field id="gt-name" label="ชื่อประเภท">
            <Input id="gt-name" value={name} onChange={(e) => setName(e.target.value)} />
          </Field>
          <Field id="gt-percent" label="ราคา (% ของแพ็กเกจ)">
            <Input
              id="gt-percent"
              inputMode="decimal"
              value={percent}
              onChange={(e) => setPercent(e.target.value)}
            />
          </Field>
          <Field id="gt-min" label="ความสูงต่ำสุด (ซม.)">
            <Input
              id="gt-min"
              inputMode="numeric"
              value={minH}
              onChange={(e) => setMinH(e.target.value)}
            />
          </Field>
          <Field id="gt-max" label="ความสูงสูงสุด (ซม.)">
            <Input
              id="gt-max"
              inputMode="numeric"
              value={maxH}
              onChange={(e) => setMaxH(e.target.value)}
            />
          </Field>
          <Field id="gt-sort" label="ลำดับการแสดง">
            <Input
              id="gt-sort"
              inputMode="numeric"
              value={sort}
              onChange={(e) => setSort(e.target.value)}
            />
          </Field>
          {guestType && (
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
