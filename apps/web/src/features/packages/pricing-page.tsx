"use client";

import { useEffect, useState } from "react";

import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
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
import { NativeSelect } from "@/features/users/native-select";
import { api } from "@/lib/api-client";
import { errorMessage } from "@/lib/api-errors";
import type { components } from "@/lib/api/schema";

type Package = components["schemas"]["Package"];
type GuestType = components["schemas"]["GuestType"];
type MenuItem = components["schemas"]["MenuItem"];
type Quote = components["schemas"]["Quote"];

const baht = new Intl.NumberFormat("th-TH", { style: "currency", currency: "THB" });

/** Whole number 0–999 from an input, or null when it is not one. */
function parseCount(raw: string): number | null {
  return /^\d{1,3}$/.test(raw.trim()) ? Number(raw) : null;
}

export function PricingPage() {
  const { can } = useAuth();
  const canRead = can("packages.read");
  const canSeeExtras = can("menu.read");
  const [packages, setPackages] = useState<Package[]>([]);
  const [guestTypes, setGuestTypes] = useState<GuestType[]>([]);
  const [extras, setExtras] = useState<MenuItem[]>([]);
  const [packageId, setPackageId] = useState("");
  const [guestCounts, setGuestCounts] = useState<Record<string, string>>({});
  const [extraCounts, setExtraCounts] = useState<Record<string, string>>({});
  const [quote, setQuote] = useState<Quote | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (!canRead) return;
    void (async () => {
      const [p, g, e] = await Promise.all([
        api.GET("/admin/packages"),
        api.GET("/admin/guest-types"),
        canSeeExtras
          ? api.GET("/admin/menu-items", {
              params: { query: { pricing_type: "extra", active: true } },
            })
          : Promise.resolve(null),
      ]);
      if (p.error || !p.data) return setError(errorMessage(p.error));
      if (g.error || !g.data) return setError(errorMessage(g.error));
      const activePackages = p.data.data.filter((x) => x.is_active);
      setPackages(activePackages);
      setGuestTypes(g.data.data.filter((x) => x.is_active));
      setPackageId(activePackages[0]?.id ?? "");
      if (e?.data) setExtras(e.data.data);
    })();
  }, [canRead, canSeeExtras]);

  if (!canRead) {
    return (
      <Alert role="alert">
        <AlertDescription>คุณไม่มีสิทธิ์คำนวณราคา</AlertDescription>
      </Alert>
    );
  }

  async function calculate(e: React.FormEvent) {
    e.preventDefault();
    setQuote(null);
    const guests = [];
    for (const g of guestTypes) {
      const count = parseCount(guestCounts[g.id] ?? "0");
      if (count === null) return setError(`จำนวน "${g.name}" ต้องเป็นจำนวนเต็ม 0–999`);
      if (count > 0) guests.push({ guest_type_id: g.id, count });
    }
    const picked = [];
    for (const x of extras) {
      const count = parseCount(extraCounts[x.id] ?? "0");
      if (count === null) return setError(`จำนวน "${x.name}" ต้องเป็นจำนวนเต็ม 0–999`);
      if (count > 0) picked.push({ menu_item_id: x.id, quantity: count });
    }
    if (guests.length === 0) return setError("ต้องมีลูกค้าอย่างน้อย 1 คน");
    setError(null);
    setBusy(true);
    const { data, error: err } = await api.POST("/admin/pricing/quote", {
      body: { package_id: packageId, guests, extras: picked },
    });
    setBusy(false);
    if (err || !data) return setError(errorMessage(err));
    setQuote(data.data);
  }

  return (
    <div className="mx-auto flex max-w-3xl flex-col gap-6">
      <h1 className="text-2xl font-semibold">คำนวณราคา</h1>
      {error && (
        <Alert variant="destructive" role="alert">
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      )}
      <form onSubmit={calculate} className="flex flex-col gap-4" noValidate>
        <div className="flex flex-col gap-2">
          <Label htmlFor="q-package">แพ็กเกจ</Label>
          <NativeSelect
            id="q-package"
            value={packageId}
            onChange={(e) => setPackageId(e.target.value)}
          >
            {packages.map((p) => (
              <option key={p.id} value={p.id}>
                {p.name} ({baht.format(p.price)})
              </option>
            ))}
          </NativeSelect>
        </div>
        <fieldset className="flex flex-col gap-2">
          <legend className="text-sm font-medium">จำนวนลูกค้า</legend>
          {guestTypes.map((g) => (
            <div key={g.id} className="flex items-center gap-3">
              <Label htmlFor={`g-${g.id}`} className="w-56">
                {g.name}
              </Label>
              <Input
                id={`g-${g.id}`}
                inputMode="numeric"
                className="w-24"
                value={guestCounts[g.id] ?? "0"}
                onChange={(e) => setGuestCounts({ ...guestCounts, [g.id]: e.target.value })}
              />
            </div>
          ))}
        </fieldset>
        {extras.length > 0 && (
          <fieldset className="flex flex-col gap-2">
            <legend className="text-sm font-medium">รายการคิดเพิ่ม</legend>
            {extras.map((x) => (
              <div key={x.id} className="flex items-center gap-3">
                <Label htmlFor={`x-${x.id}`} className="w-56">
                  {x.name} ({baht.format(x.price)})
                </Label>
                <Input
                  id={`x-${x.id}`}
                  inputMode="numeric"
                  className="w-24"
                  value={extraCounts[x.id] ?? "0"}
                  onChange={(e) => setExtraCounts({ ...extraCounts, [x.id]: e.target.value })}
                />
              </div>
            ))}
          </fieldset>
        )}
        <Button type="submit" disabled={busy || !packageId} className="self-start">
          {busy ? "กำลังคำนวณ…" : "คำนวณ"}
        </Button>
      </form>

      {quote && (
        <section aria-label="ผลการคำนวณ" className="flex flex-col gap-3">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>รายการ</TableHead>
                <TableHead className="text-right">ราคา/หน่วย</TableHead>
                <TableHead className="text-right">จำนวน</TableHead>
                <TableHead className="text-right">รวม</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {quote.lines.map((l, i) => (
                <TableRow key={i}>
                  <TableCell>{l.description}</TableCell>
                  <TableCell className="text-right">{baht.format(l.unit_price)}</TableCell>
                  <TableCell className="text-right">{l.quantity}</TableCell>
                  <TableCell className="text-right">{baht.format(l.amount)}</TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
          <dl className="grid grid-cols-[1fr_auto] gap-x-6 gap-y-1 self-end text-sm">
            <dt>รวมเป็นเงิน</dt>
            <dd className="text-right">{baht.format(quote.subtotal)}</dd>
            {quote.service_charge_rate > 0 && (
              <>
                <dt>ค่าบริการ {quote.service_charge_rate}%</dt>
                <dd className="text-right">{baht.format(quote.service_charge)}</dd>
              </>
            )}
            {quote.rounding_adjustment !== 0 && (
              <>
                <dt>ปัดเศษ</dt>
                <dd className="text-right">{baht.format(quote.rounding_adjustment)}</dd>
              </>
            )}
            <dt className="text-base font-semibold">ยอดสุทธิ</dt>
            <dd className="text-right text-base font-semibold">{baht.format(quote.total)}</dd>
            <dt className="text-muted-foreground">รวม VAT {quote.vat_rate}% แล้ว</dt>
            <dd className="text-muted-foreground text-right">{baht.format(quote.vat_included)}</dd>
          </dl>
        </section>
      )}
    </div>
  );
}
