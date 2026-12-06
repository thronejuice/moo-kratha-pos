"use client";

import { useParams } from "next/navigation";
import { useEffect, useState } from "react";

import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { api } from "@/lib/api-client";
import { errorMessage } from "@/lib/api-errors";
import type { components } from "@/lib/api/schema";

import { baht } from "./order-panel";

type Receipt = components["schemas"]["Receipt"];

function when(iso: string): string {
  return new Date(iso).toLocaleString("th-TH", {
    dateStyle: "short",
    timeStyle: "short",
    timeZone: "Asia/Bangkok",
  });
}

const METHODS = { cash: "เงินสด", transfer: "โอนเงิน" } as const;

/** Printable receipt (80 mm). It shows the bill exactly as it was settled, and is not a tax invoice. */
export function ReceiptView({ receipt: r }: { receipt: Receipt }) {
  const b = r.bill;
  return (
    <article
      aria-label={`ใบเสร็จ ${r.receipt_number}`}
      className="mx-auto w-full max-w-[80mm] bg-white p-3 font-mono text-xs text-black print:max-w-none print:p-0"
    >
      <header className="text-center">
        <h1 className="text-base font-bold">{r.restaurant_name}</h1>
        <p>{r.branch_name}</p>
        {r.branch_address && <p>{r.branch_address}</p>}
        {r.branch_phone && <p>โทร {r.branch_phone}</p>}
      </header>
      <hr className="my-2 border-dashed border-black" />
      <dl className="grid grid-cols-2 gap-x-2">
        <dt>เลขที่ใบเสร็จ</dt>
        <dd className="text-right">{r.receipt_number}</dd>
        <dt>โต๊ะ</dt>
        <dd className="text-right">{r.table_code}</dd>
        <dt>เปิดโต๊ะ</dt>
        <dd className="text-right">{when(r.started_at)}</dd>
        <dt>ปิดโต๊ะ</dt>
        <dd className="text-right">{when(r.closed_at)}</dd>
        {r.closed_by && (
          <>
            <dt>พนักงาน</dt>
            <dd className="text-right">{r.closed_by}</dd>
          </>
        )}
      </dl>
      <hr className="my-2 border-dashed border-black" />
      <ul>
        {b.lines.map((l, i) => (
          <li key={i} className="flex justify-between gap-2">
            <span>
              {l.description} × {l.quantity}
            </span>
            <span>{baht(l.amount)}</span>
          </li>
        ))}
      </ul>
      <hr className="my-2 border-dashed border-black" />
      <p className="flex justify-between">
        <span>รวม</span>
        <span>{baht(b.subtotal)}</span>
      </p>
      {b.discount > 0 && (
        <p className="flex justify-between">
          <span>ส่วนลด{b.discount_info ? ` (${b.discount_info.reason})` : ""}</span>
          <span>-{baht(b.discount)}</span>
        </p>
      )}
      {b.service_charge > 0 && (
        <p className="flex justify-between">
          <span>ค่าบริการ {b.service_charge_rate}%</span>
          <span>{baht(b.service_charge)}</span>
        </p>
      )}
      {b.rounding_adjustment !== 0 && (
        <p className="flex justify-between">
          <span>ปัดเศษ</span>
          <span>{baht(b.rounding_adjustment)}</span>
        </p>
      )}
      <p className="flex justify-between text-sm font-bold">
        <span>ยอดสุทธิ</span>
        <span data-testid="receipt-total">{baht(b.total)}</span>
      </p>
      <p className="text-[10px]">
        ราคารวม VAT {b.vat_rate}% แล้ว (VAT {baht(b.vat_included)})
      </p>
      <hr className="my-2 border-dashed border-black" />
      {r.payments.map((p) => (
        <div key={p.id}>
          <p className="flex justify-between">
            <span>
              ชำระ{METHODS[p.method]}
              {p.reference ? ` (${p.reference})` : ""}
            </span>
            <span>{baht(p.amount)}</span>
          </p>
          {p.received != null && (
            <>
              <p className="flex justify-between">
                <span>รับเงิน</span>
                <span>{baht(p.received)}</span>
              </p>
              <p className="flex justify-between">
                <span>เงินทอน</span>
                <span>{baht(p.change_amount)}</span>
              </p>
            </>
          )}
        </div>
      ))}
      <hr className="my-2 border-dashed border-black" />
      <p className="text-center">ขอบคุณที่ใช้บริการ</p>
      <p className="mt-1 text-center text-[10px]">ใบเสร็จรับเงิน ไม่ใช่ใบกำกับภาษี</p>
    </article>
  );
}

export function ReceiptPage() {
  const params = useParams<{ id: string }>();
  const id = params.id;
  const [receipt, setReceipt] = useState<Receipt | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let live = true;
    void (async () => {
      const res = await api.GET("/pos/sessions/{id}/receipt", { params: { path: { id } } });
      if (!live) return;
      if (res.error || !res.data) return setError(errorMessage(res.error));
      setReceipt(res.data.data);
    })();
    return () => {
      live = false;
    };
  }, [id]);

  return (
    <div className="flex flex-col gap-4">
      <div className="flex items-center gap-3 print:hidden">
        <h1 className="flex-1 text-2xl font-semibold">ใบเสร็จ</h1>
        <Button onClick={() => window.print()} disabled={!receipt}>
          พิมพ์ใบเสร็จ
        </Button>
      </div>
      {error && (
        <Alert variant="destructive" role="alert">
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      )}
      {receipt && <ReceiptView receipt={receipt} />}
    </div>
  );
}
