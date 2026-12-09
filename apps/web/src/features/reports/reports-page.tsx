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
import { baht } from "@/features/pos/order-panel";
import { formatDateTime } from "@/features/users/users-page";
import { api } from "@/lib/api-client";
import { errorMessage } from "@/lib/api-errors";
import type { components } from "@/lib/api/schema";

import { type Cell, downloadCsv } from "./csv";

type Schemas = components["schemas"];
type Reports = {
  sales: Schemas["SalesReport"];
  menu: Schemas["MenuReport"];
  usage: Schemas["TableUsageReport"];
};

const METHOD_LABELS = { cash: "เงินสด", transfer: "โอน" };
const PRICING_LABELS = { included: "รวมในแพ็กเกจ", extra: "คิดเงินเพิ่ม" };

/** The business day at `now`: it starts at 04:00 Thai time, as in the API. */
export function businessDay(now: Date): string {
  return new Date(now.getTime() - 4 * 3_600_000).toLocaleDateString("en-CA", {
    timeZone: "Asia/Bangkok",
  });
}

function rangeError(from: string, to: string): string | null {
  if (!from || !to) return "เลือกวันที่ให้ครบ";
  const days = (Date.parse(to) - Date.parse(from)) / 86_400_000;
  if (days < 0) return "วันสิ้นสุดต้องไม่ก่อนวันเริ่ม";
  if (days >= 92) return "เลือกได้ไม่เกิน 92 วัน";
  return null;
}

export function ReportsPage() {
  const { can } = useAuth();
  const allowed = can("reports.read");
  const [from, setFrom] = useState(() => businessDay(new Date()));
  const [to, setTo] = useState(from);
  const [data, setData] = useState<Reports | null>(null);
  const [error, setError] = useState<string | null>(null);
  const invalid = rangeError(from, to);

  useEffect(() => {
    if (!allowed || invalid) return;
    let stale = false; // an older, slower answer must not replace a newer one
    void (async () => {
      const params = { params: { query: { from, to } } };
      const [sales, menu, usage] = await Promise.all([
        api.GET("/reports/sales", params),
        api.GET("/reports/menu-performance", params),
        api.GET("/reports/table-usage", params),
      ]);
      if (stale) return;
      if (!sales.data || !menu.data || !usage.data) {
        setData(null);
        return setError(errorMessage(sales.error ?? menu.error ?? usage.error));
      }
      setError(null);
      setData({ sales: sales.data.data, menu: menu.data.data, usage: usage.data.data });
    })();
    return () => {
      stale = true;
    };
  }, [allowed, invalid, from, to]);

  if (!allowed) {
    return (
      <Alert role="alert">
        <AlertDescription>คุณไม่มีสิทธิ์ดูรายงาน</AlertDescription>
      </Alert>
    );
  }

  // Never show numbers of another range under the dates on screen.
  const shown = !invalid && data?.sales.from === from && data.sales.to === to ? data : null;
  const message = invalid ?? error;

  return (
    <div className="mx-auto flex max-w-5xl flex-col gap-8">
      <div className="flex flex-wrap items-end gap-3">
        <h1 className="flex-1 text-2xl font-semibold">รายงาน</h1>
        <div className="flex flex-col gap-1">
          <Label htmlFor="report-from">ตั้งแต่วันที่</Label>
          <Input
            id="report-from"
            type="date"
            value={from}
            onChange={(e) => setFrom(e.target.value)}
          />
        </div>
        <div className="flex flex-col gap-1">
          <Label htmlFor="report-to">ถึงวันที่</Label>
          <Input id="report-to" type="date" value={to} onChange={(e) => setTo(e.target.value)} />
        </div>
        <p className="text-muted-foreground w-full text-sm">
          หนึ่งวันขายนับตั้งแต่ 04:00 ถึง 04:00 ของวันถัดไป และนับเฉพาะโต๊ะที่ปิดบิลแล้ว
        </p>
      </div>
      {message && (
        <Alert variant="destructive" role="alert">
          <AlertDescription>{message}</AlertDescription>
        </Alert>
      )}
      {!message && !shown && (
        <p role="status" className="text-muted-foreground">
          กำลังโหลด…
        </p>
      )}
      {shown && <Sections {...shown} />}
    </div>
  );
}

function Sections({ sales, menu, usage }: Reports) {
  const range = `${sales.from}_${sales.to}`;
  const salesRow = (label: string, r: Schemas["SalesRow"]): Cell[] => [
    label,
    r.bills,
    r.guests,
    r.subtotal,
    r.discount,
    r.service_charge,
    r.rounding,
    r.total,
    r.cash,
    r.transfer,
  ];
  const usageRow = (label: string, r: Schemas["UsageRow"]): Cell[] => [
    label,
    r.sessions,
    r.guests,
    r.avg_minutes,
    r.min_minutes,
    r.max_minutes,
    r.overtime,
    r.extended,
  ];
  const money = new Set([3, 4, 5, 6, 7, 8, 9]);

  return (
    <>
      <Report
        title="ยอดขายรายวัน"
        file={`sales_${range}.csv`}
        head={["วันที่", "บิล", "ลูกค้า", "ก่อนลด", "ส่วนลด", "ค่าบริการ", "ปัดเศษ", "ยอดสุทธิ", "เงินสด", "โอน"]}
        rows={sales.days.map((d) => salesRow(d.date ?? "", d))}
        total={salesRow("รวม", sales.totals)}
        money={money}
      />
      <Report
        title="การชำระเงินที่ยกเลิก (void)"
        file={`voids_${range}.csv`}
        head={["เวลายกเลิก", "โต๊ะ", "ช่องทาง", "จำนวนเงิน", "เหตุผล", "ผู้ยกเลิก"]}
        rows={sales.voids.map((v) => [
          formatDateTime(v.voided_at),
          v.table_code,
          METHOD_LABELS[v.method],
          v.amount,
          v.reason,
          v.voided_by,
        ])}
        money={new Set([3])}
      />
      <Report
        title="เมนูที่สั่ง"
        file={`menu_${range}.csv`}
        head={["เมนู", "ประเภท", "จำนวน", "รายได้ส่วนคิดเพิ่ม"]}
        rows={menu.items.map((m) => [
          m.name,
          PRICING_LABELS[m.pricing_type],
          m.quantity,
          m.revenue,
        ])}
        money={new Set([3])}
      />
      <Report
        title="การใช้โต๊ะและระยะเวลานั่ง"
        file={`tables_${range}.csv`}
        head={["โต๊ะ", "รอบ", "ลูกค้า", "เฉลี่ย (นาที)", "สั้นสุด", "นานสุด", "เกินเวลา", "ต่อเวลา"]}
        rows={usage.tables.map((t) => usageRow(t.table_code ?? "", t))}
        total={usage.totals.sessions ? usageRow("รวม", usage.totals) : undefined}
      />
    </>
  );
}

function Report({
  title,
  file,
  head,
  rows,
  total,
  money,
}: {
  title: string;
  file: string;
  head: string[];
  rows: Cell[][];
  total?: Cell[];
  money?: Set<number>;
}) {
  const line = (r: Cell[], key: React.Key, bold?: boolean) => (
    <TableRow key={key} className={bold ? "font-semibold" : undefined}>
      {r.map((v, i) => (
        <TableCell
          key={i}
          className={typeof v === "number" ? "text-right tabular-nums" : undefined}
        >
          {typeof v === "number" && money?.has(i) ? baht(v) : v}
        </TableCell>
      ))}
    </TableRow>
  );
  return (
    <section aria-label={title} className="flex flex-col gap-2">
      <div className="flex items-center justify-between gap-3">
        <h2 className="text-lg font-semibold">{title}</h2>
        <Button
          variant="outline"
          size="sm"
          disabled={rows.length === 0}
          aria-label={`ดาวน์โหลด CSV ${title}`}
          onClick={() => downloadCsv(file, [head, ...rows, ...(total ? [total] : [])])}
        >
          ดาวน์โหลด CSV
        </Button>
      </div>
      {rows.length === 0 ? (
        <p className="text-muted-foreground text-sm">ไม่มีข้อมูลในช่วงนี้</p>
      ) : (
        <Table>
          <TableHeader>
            <TableRow>
              {head.map((h, i) => (
                <TableHead key={h} className={typeof rows[0][i] === "number" ? "text-right" : ""}>
                  {h}
                </TableHead>
              ))}
            </TableRow>
          </TableHeader>
          <TableBody>
            {rows.map((r, i) => line(r, i))}
            {total && line(total, "total", true)}
          </TableBody>
        </Table>
      )}
    </section>
  );
}
