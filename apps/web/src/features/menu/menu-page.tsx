"use client";

import { useCallback, useEffect, useState } from "react";

import { Alert, AlertDescription } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { useAuth } from "@/features/auth/auth-provider";
import { ConfirmDeleteDialog } from "@/features/tables/table-dialogs";
import { NativeSelect } from "@/features/users/native-select";
import { api } from "@/lib/api-client";
import { errorMessage } from "@/lib/api-errors";

import { type Category, CategoryDialog, ItemDialog, type MenuItem } from "./menu-dialogs";

type Dialogs =
  | { kind: "none" }
  | { kind: "category"; category?: Category }
  | { kind: "item"; item?: MenuItem }
  | { kind: "delete-category"; category: Category }
  | { kind: "delete-item"; item: MenuItem };

const baht = new Intl.NumberFormat("th-TH", { style: "currency", currency: "THB" });

export function MenuPage() {
  const { can } = useAuth();
  const canRead = can("menu.read");
  const canWrite = can("menu.write");
  const [categories, setCategories] = useState<Category[]>([]);
  const [items, setItems] = useState<MenuItem[]>([]);
  const [filter, setFilter] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [dialog, setDialog] = useState<Dialogs>({ kind: "none" });

  const load = useCallback(async () => {
    const [c, i] = await Promise.all([
      api.GET("/admin/menu-categories"),
      api.GET("/admin/menu-items"),
    ]);
    setLoading(false);
    if (c.error || !c.data) return setError(errorMessage(c.error));
    if (i.error || !i.data) return setError(errorMessage(i.error));
    setError(null);
    setCategories(c.data.data);
    setItems(i.data.data);
  }, []);

  useEffect(() => {
    if (!canRead) return;
    const t = setTimeout(() => void load(), 0);
    return () => clearTimeout(t);
  }, [canRead, load]);

  if (!canRead) {
    return (
      <Alert role="alert">
        <AlertDescription>คุณไม่มีสิทธิ์ดูเมนู</AlertDescription>
      </Alert>
    );
  }

  const close = () => setDialog({ kind: "none" });
  const categoryName = (id: string) => categories.find((c) => c.id === id)?.name ?? "—";
  const visible = filter ? items.filter((i) => i.category_id === filter) : items;
  const selected = categories.find((c) => c.id === filter);

  return (
    <div className="mx-auto flex max-w-5xl flex-col gap-4">
      <div className="flex flex-wrap items-center gap-3">
        <h1 className="flex-1 text-2xl font-semibold">เมนูอาหาร</h1>
        <NativeSelect
          aria-label="กรองตามหมวดหมู่"
          className="w-56"
          value={filter}
          onChange={(e) => setFilter(e.target.value)}
        >
          <option value="">ทุกหมวดหมู่</option>
          {categories.map((c) => (
            <option key={c.id} value={c.id}>
              {c.name}
            </option>
          ))}
        </NativeSelect>
        {canWrite && (
          <>
            <Button variant="outline" onClick={() => setDialog({ kind: "category" })}>
              เพิ่มหมวดหมู่
            </Button>
            <Button disabled={categories.length === 0} onClick={() => setDialog({ kind: "item" })}>
              เพิ่มเมนู
            </Button>
          </>
        )}
      </div>

      {canWrite && selected && (
        <div className="flex items-center gap-2 text-sm">
          <span>หมวดหมู่ {selected.name}</span>
          {!selected.is_active && <Badge variant="secondary">ปิดใช้งาน</Badge>}
          <Button
            variant="outline"
            size="sm"
            onClick={() => setDialog({ kind: "category", category: selected })}
          >
            แก้ไขหมวดหมู่
          </Button>
          <Button
            variant="outline"
            size="sm"
            onClick={() => setDialog({ kind: "delete-category", category: selected })}
          >
            ลบหมวดหมู่
          </Button>
        </div>
      )}

      {error && (
        <Alert variant="destructive" role="alert">
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      )}

      <Table>
        <TableHeader>
          <TableRow>
            <TableHead className="w-16">รูป</TableHead>
            <TableHead>ชื่อเมนู</TableHead>
            <TableHead>หมวดหมู่</TableHead>
            <TableHead>ราคา</TableHead>
            <TableHead>สถานะ</TableHead>
            {canWrite && <TableHead className="text-right">จัดการ</TableHead>}
          </TableRow>
        </TableHeader>
        <TableBody>
          {visible.map((it) => (
            <TableRow key={it.id}>
              <TableCell>
                {it.image_url ? (
                  // eslint-disable-next-line @next/next/no-img-element -- served by the API, already resized
                  <img
                    src={it.image_url}
                    alt={it.name}
                    className="h-10 w-10 rounded object-cover"
                  />
                ) : (
                  <span className="text-muted-foreground">—</span>
                )}
              </TableCell>
              <TableCell>{it.name}</TableCell>
              <TableCell>{categoryName(it.category_id)}</TableCell>
              <TableCell>
                {it.pricing_type === "extra" ? baht.format(it.price) : "รวมในแพ็กเกจ"}
              </TableCell>
              <TableCell>
                {it.is_active ? <Badge>เปิดขาย</Badge> : <Badge variant="secondary">ปิดขาย</Badge>}
              </TableCell>
              {canWrite && (
                <TableCell className="space-x-2 text-right">
                  <Button
                    variant="outline"
                    size="sm"
                    onClick={() => setDialog({ kind: "item", item: it })}
                  >
                    แก้ไข
                  </Button>
                  <Button
                    variant="outline"
                    size="sm"
                    onClick={() => setDialog({ kind: "delete-item", item: it })}
                  >
                    ลบ
                  </Button>
                </TableCell>
              )}
            </TableRow>
          ))}
          {!loading && visible.length === 0 && (
            <TableRow>
              <TableCell colSpan={canWrite ? 6 : 5} className="text-muted-foreground text-center">
                ยังไม่มีเมนู
              </TableCell>
            </TableRow>
          )}
        </TableBody>
      </Table>

      {dialog.kind === "category" && (
        <CategoryDialog
          key={dialog.category?.id ?? "new"}
          category={dialog.category}
          open
          onOpenChange={(o) => !o && close()}
          onDone={() => void load()}
        />
      )}
      {dialog.kind === "item" && (
        <ItemDialog
          key={dialog.item?.id ?? "new"}
          item={dialog.item}
          categories={categories}
          defaultCategoryId={filter || undefined}
          open
          onOpenChange={(o) => !o && close()}
          onDone={() => void load()}
        />
      )}
      {dialog.kind === "delete-item" && (
        <ConfirmDeleteDialog
          open
          onOpenChange={(o) => !o && close()}
          title={`ลบเมนู ${dialog.item.name}`}
          description="การลบไม่สามารถย้อนกลับได้ (รูปจะถูกลบด้วย) หากเคยมีการสั่งเมนูนี้แล้วให้ปิดขายแทน"
          onConfirm={async () => {
            const { error: err } = await api.DELETE("/admin/menu-items/{id}", {
              params: { path: { id: dialog.item.id } },
            });
            if (err) return errorMessage(err);
            void load();
            return null;
          }}
        />
      )}
      {dialog.kind === "delete-category" && (
        <ConfirmDeleteDialog
          open
          onOpenChange={(o) => !o && close()}
          title={`ลบหมวดหมู่ ${dialog.category.name}`}
          description="ลบได้เฉพาะหมวดหมู่ที่ไม่มีเมนู และไม่สามารถย้อนกลับได้"
          onConfirm={async () => {
            const { error: err } = await api.DELETE("/admin/menu-categories/{id}", {
              params: { path: { id: dialog.category.id } },
            });
            if (err) return errorMessage(err);
            setFilter("");
            void load();
            return null;
          }}
        />
      )}
    </div>
  );
}
