"use client";

import { useEffect, useRef, useState } from "react";

import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { api } from "@/lib/api-client";
import { errorMessage } from "@/lib/api-errors";
import type { components } from "@/lib/api/schema";
import { newKey } from "@/lib/utils";

import { baht } from "./order-panel";

type MenuItem = components["schemas"]["MenuItem"];
type Category = components["schemas"]["MenuCategory"];

/** Pick dishes and quantities for one order. Included items are free; extra items show their price. */
export function OrderForm({
  sessionId,
  packageItemIds,
  onDone,
  onBack,
}: {
  sessionId: string;
  /** Items covered by the session's package. Included items outside it are hidden. */
  packageItemIds: Set<string>;
  onDone: () => void;
  onBack: () => void;
}) {
  const [cats, setCats] = useState<Category[]>([]);
  const [items, setItems] = useState<MenuItem[]>([]);
  const [qty, setQty] = useState<Record<string, number>>({});
  const [note, setNote] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  // One key per basket, so sending again after a lost answer cannot order twice.
  const attempt = useRef<{ key: string; basket: string } | null>(null);

  useEffect(() => {
    let live = true;
    void (async () => {
      const [c, i] = await Promise.all([
        api.GET("/admin/menu-categories"),
        api.GET("/admin/menu-items"),
      ]);
      if (!live) return;
      if (c.error || !c.data) return setError(errorMessage(c.error));
      if (i.error || !i.data) return setError(errorMessage(i.error));
      setCats(c.data.data.filter((x) => x.is_active));
      setItems(
        i.data.data.filter(
          (x) => x.is_active && (x.pricing_type === "extra" || packageItemIds.has(x.id)),
        ),
      );
    })();
    return () => {
      live = false;
    };
  }, [packageItemIds]);

  const chosen = Object.entries(qty).filter(([, n]) => n > 0);
  const total = chosen.reduce(
    (sum, [id, n]) => sum + (items.find((x) => x.id === id)?.price ?? 0) * n,
    0,
  );

  function change(id: string, delta: number) {
    setQty((q) => ({ ...q, [id]: Math.min(99, Math.max(0, (q[id] ?? 0) + delta)) }));
  }

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    if (chosen.length === 0) return setError("กรุณาเลือกรายการอย่างน้อย 1 อย่าง");
    setError(null);
    setBusy(true);
    const body = {
      note: note.trim() || undefined,
      items: chosen.map(([menu_item_id, quantity]) => ({ menu_item_id, quantity })),
    };
    const basket = JSON.stringify(body);
    if (attempt.current?.basket !== basket) attempt.current = { key: newKey(), basket };
    const res = await api
      .POST("/pos/sessions/{id}/orders", {
        params: { path: { id: sessionId }, header: { "Idempotency-Key": attempt.current.key } },
        body,
      })
      .catch(() => null);
    setBusy(false);
    if (!res) return setError("ส่งไม่สำเร็จ เครือข่ายขัดข้อง กดส่งอีกครั้งได้ ระบบจะไม่สั่งซ้ำ");
    if (res.error) return setError(errorMessage(res.error));
    onDone();
  }

  return (
    <form onSubmit={submit} className="flex flex-col gap-3" noValidate aria-label="สั่งอาหาร">
      {error && (
        <Alert variant="destructive" role="alert">
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      )}
      <div className="flex max-h-72 flex-col gap-3 overflow-y-auto">
        {cats.map((c) => {
          const list = items.filter((x) => x.category_id === c.id);
          if (list.length === 0) return null;
          return (
            <section key={c.id} aria-label={c.name}>
              <h4 className="text-muted-foreground mb-1 text-sm font-medium">{c.name}</h4>
              <ul className="flex flex-col gap-1">
                {list.map((x) => (
                  <li key={x.id} className="flex items-center gap-2 text-sm">
                    <span className="flex-1">
                      {x.name}
                      {x.pricing_type === "extra" && (
                        <span className="text-muted-foreground"> · {baht(x.price)}</span>
                      )}
                    </span>
                    <Button
                      type="button"
                      size="sm"
                      variant="outline"
                      aria-label={`ลด ${x.name}`}
                      onClick={() => change(x.id, -1)}
                    >
                      −
                    </Button>
                    <span className="w-6 text-center tabular-nums" aria-label={`จำนวน ${x.name}`}>
                      {qty[x.id] ?? 0}
                    </span>
                    <Button
                      type="button"
                      size="sm"
                      variant="outline"
                      aria-label={`เพิ่ม ${x.name}`}
                      onClick={() => change(x.id, 1)}
                    >
                      +
                    </Button>
                  </li>
                ))}
              </ul>
            </section>
          );
        })}
        {items.length === 0 && <p className="text-muted-foreground text-sm">ยังไม่มีเมนูที่สั่งได้</p>}
      </div>
      <Input
        aria-label="หมายเหตุ"
        placeholder="หมายเหตุ (ถ้ามี)"
        value={note}
        onChange={(e) => setNote(e.target.value)}
      />
      {total > 0 && <p className="text-sm">ส่วนที่คิดเงินเพิ่ม {baht(total)} บาท</p>}
      <div className="flex gap-2">
        <Button type="submit" disabled={busy || chosen.length === 0}>
          {busy ? "กำลังส่ง…" : "ส่งออเดอร์"}
        </Button>
        <Button type="button" variant="outline" onClick={onBack}>
          กลับ
        </Button>
      </div>
    </form>
  );
}
