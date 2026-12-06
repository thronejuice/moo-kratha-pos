import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";

import { baht } from "../pos/order-panel";
import { type Cart, cartCount, cartExtra, cartLines } from "./cart";

export function CartView({
  cart,
  note,
  canOrder,
  blockedReason,
  busy,
  error,
  max,
  onChange,
  onNote,
  onSubmit,
}: {
  cart: Cart;
  note: string;
  canOrder: boolean;
  blockedReason: string | null;
  busy: boolean;
  error: string | null;
  max: number;
  onChange: (id: string, quantity: number) => void;
  onNote: (note: string) => void;
  onSubmit: () => void;
}) {
  const lines = cartLines(cart);
  if (lines.length === 0) {
    return <p className="text-muted-foreground py-6 text-center">ตะกร้ายังว่าง เลือกเมนูได้ที่แท็บ “เมนู”</p>;
  }
  const extra = cartExtra(cart);
  return (
    <form
      className="flex flex-col gap-3"
      aria-label="ตะกร้า"
      onSubmit={(e) => {
        e.preventDefault();
        onSubmit();
      }}
    >
      {error && (
        <Alert variant="destructive" role="alert">
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      )}
      {blockedReason && (
        <Alert role="status">
          <AlertDescription>{blockedReason}</AlertDescription>
        </Alert>
      )}
      <ul className="flex flex-col gap-2">
        {lines.map((l) => (
          <li key={l.id} className="flex items-center gap-2 rounded-lg border p-2">
            <span className="flex-1">
              {l.name}
              <span className="text-muted-foreground block text-sm">
                {l.included ? "รวมในแพ็กเกจ" : `${baht(l.price)} บาท`}
              </span>
            </span>
            <Button
              type="button"
              size="sm"
              variant="outline"
              aria-label={`ลด ${l.name}`}
              onClick={() => onChange(l.id, l.quantity - 1)}
            >
              −
            </Button>
            <span className="w-6 text-center tabular-nums" aria-label={`จำนวน ${l.name}`}>
              {l.quantity}
            </span>
            <Button
              type="button"
              size="sm"
              variant="outline"
              aria-label={`เพิ่ม ${l.name}`}
              disabled={l.quantity >= max}
              onClick={() => onChange(l.id, l.quantity + 1)}
            >
              +
            </Button>
          </li>
        ))}
      </ul>
      <Input
        aria-label="หมายเหตุถึงครัว"
        placeholder="หมายเหตุ (ถ้ามี) เช่น ไม่เผ็ด"
        maxLength={500}
        value={note}
        onChange={(e) => onNote(e.target.value)}
      />
      <p className="text-sm">
        {extra > 0 ? `ส่วนที่คิดเงินเพิ่ม ${baht(extra)} บาท` : "ทั้งหมดรวมในแพ็กเกจ ไม่คิดเงินเพิ่ม"}
      </p>
      <Button type="submit" size="lg" disabled={!canOrder || busy || cartCount(cart) === 0}>
        {busy ? "กำลังส่ง…" : `ส่งออเดอร์ (${cartCount(cart)} รายการ)`}
      </Button>
    </form>
  );
}
