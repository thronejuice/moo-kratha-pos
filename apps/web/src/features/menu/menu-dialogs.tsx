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

export type Category = components["schemas"]["MenuCategory"];
export type MenuItem = components["schemas"]["MenuItem"];

const MAX_IMAGE_BYTES = 2 * 1024 * 1024;

type BaseProps = { open: boolean; onOpenChange: (open: boolean) => void; onDone: () => void };

function FormError({ message }: { message: string | null }) {
  if (!message) return null;
  return (
    <Alert variant="destructive" role="alert">
      <AlertDescription>{message}</AlertDescription>
    </Alert>
  );
}

function parseInteger(raw: string): number | null {
  return /^\d+$/.test(raw.trim()) ? Number(raw) : null;
}

/** Accepts "65", "65.5", "65.50"; rejects anything with more than two decimals. */
export function parsePrice(raw: string): number | null {
  const v = raw.trim();
  if (!/^\d{1,7}(\.\d{1,2})?$/.test(v)) return null;
  return Number(v);
}

export function CategoryDialog({
  category,
  open,
  onOpenChange,
  onDone,
}: BaseProps & { category?: Category }) {
  const [name, setName] = useState(category?.name ?? "");
  const [station, setStation] = useState(category?.station ?? "");
  const [sort, setSort] = useState(String(category?.sort_order ?? 0));
  const [active, setActive] = useState(category?.is_active ?? true);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    const sortOrder = parseInteger(sort);
    if (sortOrder === null) return setError("ลำดับต้องเป็นจำนวนเต็มตั้งแต่ 0");
    setError(null);
    setBusy(true);
    const res = category
      ? await api.PATCH("/admin/menu-categories/{id}", {
          params: { path: { id: category.id } },
          body: { name, station, sort_order: sortOrder, is_active: active },
        })
      : await api.POST("/admin/menu-categories", {
          body: { name, station, sort_order: sortOrder },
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
            <DialogTitle>{category ? "แก้ไขหมวดหมู่" : "เพิ่มหมวดหมู่"}</DialogTitle>
          </DialogHeader>
          <FormError message={error} />
          <div className="flex flex-col gap-2">
            <Label htmlFor="cat-name">ชื่อหมวดหมู่</Label>
            <Input id="cat-name" value={name} onChange={(e) => setName(e.target.value)} />
          </div>
          <div className="flex flex-col gap-2">
            <Label htmlFor="cat-station">สถานีครัว (เว้นว่างได้ เช่น ครัว, บาร์)</Label>
            <Input
              id="cat-station"
              maxLength={30}
              value={station}
              onChange={(e) => setStation(e.target.value)}
            />
          </div>
          <div className="flex flex-col gap-2">
            <Label htmlFor="cat-sort">ลำดับการแสดง</Label>
            <Input
              id="cat-sort"
              inputMode="numeric"
              value={sort}
              onChange={(e) => setSort(e.target.value)}
            />
          </div>
          {category && (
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

export function ItemDialog({
  item,
  categories,
  defaultCategoryId,
  open,
  onOpenChange,
  onDone,
}: BaseProps & { item?: MenuItem; categories: Category[]; defaultCategoryId?: string }) {
  const [name, setName] = useState(item?.name ?? "");
  const [description, setDescription] = useState(item?.description ?? "");
  const [categoryId, setCategoryId] = useState(
    item?.category_id ?? defaultCategoryId ?? categories[0]?.id ?? "",
  );
  const [pricing, setPricing] = useState<"included" | "extra">(item?.pricing_type ?? "included");
  const [price, setPrice] = useState(item ? String(item.price) : "0");
  const [sort, setSort] = useState(String(item?.sort_order ?? 0));
  const [active, setActive] = useState(item?.is_active ?? true);
  const [file, setFile] = useState<File | null>(null);
  const [removeImage, setRemoveImage] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  function pickFile(f: File | null) {
    setError(null);
    if (f && f.size > MAX_IMAGE_BYTES) {
      setFile(null);
      return setError(errorMessage({ error: { code: "IMAGE_TOO_LARGE" } }));
    }
    setFile(f);
    if (f) setRemoveImage(false);
  }

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    const sortOrder = parseInteger(sort);
    const amount = pricing === "extra" ? parsePrice(price) : 0;
    if (amount === null) return setError("ราคาต้องเป็นตัวเลข ทศนิยมไม่เกิน 2 ตำแหน่ง");
    if (sortOrder === null) return setError("ลำดับต้องเป็นจำนวนเต็มตั้งแต่ 0");
    setError(null);
    setBusy(true);

    const body = {
      category_id: categoryId,
      name,
      description,
      pricing_type: pricing,
      price: amount,
      sort_order: sortOrder,
    };
    const saved = item
      ? await api.PATCH("/admin/menu-items/{id}", {
          params: { path: { id: item.id } },
          body: { ...body, is_active: active },
        })
      : await api.POST("/admin/menu-items", { body });
    if (saved.error || !saved.data) {
      setBusy(false);
      return setError(errorMessage(saved.error));
    }

    // The item is saved; an image failure is reported but the dialog stays open so nothing is lost.
    const id = saved.data.data.id;
    let imageError: unknown;
    if (file) {
      const up = await api.PUT("/admin/menu-items/{id}/image", {
        params: { path: { id } },
        body: { image: file as unknown as string },
        bodySerializer: (b: { image: unknown }) => {
          const fd = new FormData();
          fd.append("image", b.image as Blob);
          return fd;
        },
      });
      imageError = up.error;
    } else if (removeImage && item?.image_url) {
      const rm = await api.DELETE("/admin/menu-items/{id}/image", { params: { path: { id } } });
      imageError = rm.error;
    }
    setBusy(false);
    onDone();
    if (imageError) {
      return setError(`บันทึกเมนูแล้ว แต่รูปมีปัญหา: ${errorMessage(imageError)}`);
    }
    onOpenChange(false);
  }

  const showCurrent = item?.image_url && !file && !removeImage;

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <form onSubmit={submit} className="flex flex-col gap-4" noValidate>
          <DialogHeader>
            <DialogTitle>{item ? "แก้ไขเมนู" : "เพิ่มเมนู"}</DialogTitle>
          </DialogHeader>
          <FormError message={error} />
          <div className="flex flex-col gap-2">
            <Label htmlFor="item-name">ชื่อเมนู</Label>
            <Input id="item-name" value={name} onChange={(e) => setName(e.target.value)} />
          </div>
          <div className="flex flex-col gap-2">
            <Label htmlFor="item-category">หมวดหมู่</Label>
            <NativeSelect
              id="item-category"
              value={categoryId}
              onChange={(e) => setCategoryId(e.target.value)}
            >
              {categories.map((c) => (
                <option key={c.id} value={c.id}>
                  {c.name}
                  {c.is_active ? "" : " (ปิดใช้งาน)"}
                </option>
              ))}
            </NativeSelect>
          </div>
          <div className="flex flex-col gap-2">
            <Label htmlFor="item-pricing">การคิดราคา</Label>
            <NativeSelect
              id="item-pricing"
              value={pricing}
              onChange={(e) => setPricing(e.target.value as "included" | "extra")}
            >
              <option value="included">รวมในแพ็กเกจบุฟเฟ่ต์</option>
              <option value="extra">คิดเพิ่ม</option>
            </NativeSelect>
          </div>
          {pricing === "extra" && (
            <div className="flex flex-col gap-2">
              <Label htmlFor="item-price">ราคา (บาท, รวม VAT)</Label>
              <Input
                id="item-price"
                inputMode="decimal"
                value={price}
                onChange={(e) => setPrice(e.target.value)}
              />
            </div>
          )}
          <div className="flex flex-col gap-2">
            <Label htmlFor="item-desc">รายละเอียด</Label>
            <Input
              id="item-desc"
              value={description}
              onChange={(e) => setDescription(e.target.value)}
            />
          </div>
          <div className="flex flex-col gap-2">
            <Label htmlFor="item-sort">ลำดับการแสดง</Label>
            <Input
              id="item-sort"
              inputMode="numeric"
              value={sort}
              onChange={(e) => setSort(e.target.value)}
            />
          </div>
          <div className="flex flex-col gap-2">
            <Label htmlFor="item-image">รูปภาพ (JPEG, PNG, WebP ไม่เกิน 2 MB)</Label>
            {showCurrent && (
              // eslint-disable-next-line @next/next/no-img-element -- served by the API, already resized
              <img
                src={item.image_url ?? ""}
                alt=""
                className="h-24 w-24 rounded-md object-cover"
              />
            )}
            <input
              id="item-image"
              type="file"
              accept="image/jpeg,image/png,image/webp"
              onChange={(e) => pickFile(e.target.files?.[0] ?? null)}
            />
            {item?.image_url && !file && (
              <label className="flex items-center gap-2 text-sm">
                <input
                  type="checkbox"
                  checked={removeImage}
                  onChange={(e) => setRemoveImage(e.target.checked)}
                />
                ลบรูปปัจจุบัน
              </label>
            )}
          </div>
          {item && (
            <label className="flex items-center gap-2 text-sm">
              <input
                type="checkbox"
                checked={active}
                onChange={(e) => setActive(e.target.checked)}
              />
              เปิดขาย
            </label>
          )}
          <DialogFooter>
            <Button type="submit" disabled={busy || !name.trim() || !categoryId}>
              {busy ? "กำลังบันทึก…" : "บันทึก"}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
