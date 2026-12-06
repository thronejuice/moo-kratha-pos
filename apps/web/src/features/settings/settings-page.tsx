"use client";

import { useEffect, useState } from "react";

import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { useAuth } from "@/features/auth/auth-provider";
import { NativeSelect } from "@/features/users/native-select";
import { api } from "@/lib/api-client";
import { errorMessage } from "@/lib/api-errors";
import type { components } from "@/lib/api/schema";

type Settings = components["schemas"]["Settings"];

function Notice({ error, saved }: { error: string | null; saved: boolean }) {
  if (error)
    return (
      <Alert variant="destructive" role="alert">
        <AlertDescription>{error}</AlertDescription>
      </Alert>
    );
  if (saved) return <p role="status">บันทึกแล้ว</p>;
  return null;
}

function Field({ id, label, children }: { id: string; label: string; children: React.ReactNode }) {
  return (
    <div className="flex flex-col gap-2">
      <Label htmlFor={id}>{label}</Label>
      {children}
    </div>
  );
}

function RestaurantForm({
  value,
  canWrite,
  onSaved,
}: {
  value: Settings["restaurant"];
  canWrite: boolean;
  onSaved: (s: Settings) => void;
}) {
  const [name, setName] = useState(value.name);
  const [vat, setVat] = useState(String(value.vat_rate));
  const [service, setService] = useState(String(value.service_charge_rate));
  const [rounding, setRounding] = useState<string>(value.rounding_mode);
  const [cleaning, setCleaning] = useState(value.require_cleaning);
  const [qrQty, setQrQty] = useState(String(value.qr_max_item_quantity));
  const [qrPending, setQrPending] = useState(String(value.qr_max_pending_items));
  const [qrCancel, setQrCancel] = useState(String(value.qr_cancel_window_seconds));
  const [error, setError] = useState<string | null>(null);
  const [saved, setSaved] = useState(false);
  const [busy, setBusy] = useState(false);

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setError(null);
    setSaved(false);
    const vatRate = Number(vat);
    const serviceRate = Number(service);
    if (
      vat.trim() === "" ||
      service.trim() === "" ||
      Number.isNaN(vatRate) ||
      Number.isNaN(serviceRate)
    ) {
      return setError("กรุณากรอกอัตราเป็นตัวเลข");
    }
    const limits = [
      { v: qrQty, min: 1, max: 99, label: "จำนวนสูงสุดต่อรายการ" },
      { v: qrPending, min: 1, max: 500, label: "รายการรอทำสูงสุดต่อโต๊ะ" },
      { v: qrCancel, min: 0, max: 3600, label: "เวลาที่ลูกค้ายกเลิกเองได้" },
    ].map((l) => ({ ...l, n: Number(l.v) }));
    const bad = limits.find(
      (l) => l.v.trim() === "" || !Number.isInteger(l.n) || l.n < l.min || l.n > l.max,
    );
    if (bad) return setError(`${bad.label} ต้องเป็นจำนวนเต็มระหว่าง ${bad.min} ถึง ${bad.max}`);
    setBusy(true);
    const { data, error: err } = await api.PATCH("/admin/settings/restaurant", {
      body: {
        name,
        vat_rate: vatRate,
        service_charge_rate: serviceRate,
        rounding_mode: rounding as "none" | "baht",
        require_cleaning: cleaning,
        qr_max_item_quantity: limits[0].n,
        qr_max_pending_items: limits[1].n,
        qr_cancel_window_seconds: limits[2].n,
      },
    });
    setBusy(false);
    if (err || !data) return setError(errorMessage(err));
    setSaved(true);
    onSaved(data.data);
  }

  return (
    <form onSubmit={submit} className="flex flex-col gap-4" noValidate aria-label="ตั้งค่าร้าน">
      <h2 className="text-lg font-medium">ร้านอาหาร</h2>
      <Notice error={error} saved={saved} />
      <Field id="r-name" label="ชื่อร้าน">
        <Input
          id="r-name"
          value={name}
          onChange={(e) => setName(e.target.value)}
          disabled={!canWrite}
        />
      </Field>
      <Field id="r-vat" label="VAT (%) — ราคาในเมนูรวม VAT แล้ว">
        <Input
          id="r-vat"
          inputMode="decimal"
          value={vat}
          onChange={(e) => setVat(e.target.value)}
          disabled={!canWrite}
        />
      </Field>
      <Field id="r-service" label="ค่าบริการ (%)">
        <Input
          id="r-service"
          inputMode="decimal"
          value={service}
          onChange={(e) => setService(e.target.value)}
          disabled={!canWrite}
        />
      </Field>
      <Field id="r-rounding" label="การปัดเศษยอดสุทธิ">
        <NativeSelect
          id="r-rounding"
          value={rounding}
          onChange={(e) => setRounding(e.target.value)}
          disabled={!canWrite}
        >
          <option value="none">ไม่ปัด</option>
          <option value="baht">ปัดเป็นบาท</option>
        </NativeSelect>
      </Field>
      <label className="flex items-center gap-2 text-sm">
        <input
          type="checkbox"
          checked={cleaning}
          onChange={(e) => setCleaning(e.target.checked)}
          disabled={!canWrite}
        />
        หลังปิดโต๊ะให้รอทำความสะอาดก่อนเปิดโต๊ะใหม่
      </label>
      <h3 className="pt-2 font-medium">สั่งอาหารผ่าน QR</h3>
      <Field id="r-qr-qty" label="จำนวนสูงสุดต่อรายการ (ต่อครั้ง)">
        <Input
          id="r-qr-qty"
          inputMode="numeric"
          value={qrQty}
          onChange={(e) => setQrQty(e.target.value)}
          disabled={!canWrite}
        />
      </Field>
      <Field id="r-qr-pending" label="รายการรอทำสูงสุดต่อโต๊ะ">
        <Input
          id="r-qr-pending"
          inputMode="numeric"
          value={qrPending}
          onChange={(e) => setQrPending(e.target.value)}
          disabled={!canWrite}
        />
      </Field>
      <Field id="r-qr-cancel" label="เวลาที่ลูกค้ายกเลิกเองได้ (วินาที)">
        <Input
          id="r-qr-cancel"
          inputMode="numeric"
          value={qrCancel}
          onChange={(e) => setQrCancel(e.target.value)}
          disabled={!canWrite}
        />
      </Field>
      {canWrite && (
        <Button type="submit" disabled={busy} className="self-start">
          {busy ? "กำลังบันทึก…" : "บันทึก"}
        </Button>
      )}
    </form>
  );
}

function BranchForm({
  value,
  canWrite,
  onSaved,
}: {
  value: Settings["branch"];
  canWrite: boolean;
  onSaved: (s: Settings) => void;
}) {
  const [name, setName] = useState(value.name);
  const [address, setAddress] = useState(value.address);
  const [phone, setPhone] = useState(value.phone);
  const [error, setError] = useState<string | null>(null);
  const [saved, setSaved] = useState(false);
  const [busy, setBusy] = useState(false);

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setError(null);
    setSaved(false);
    setBusy(true);
    const { data, error: err } = await api.PATCH("/admin/settings/branch", {
      body: { name, address, phone },
    });
    setBusy(false);
    if (err || !data) return setError(errorMessage(err));
    setSaved(true);
    onSaved(data.data);
  }

  return (
    <form onSubmit={submit} className="flex flex-col gap-4" noValidate aria-label="ข้อมูลสาขา">
      <h2 className="text-lg font-medium">สาขา</h2>
      <Notice error={error} saved={saved} />
      <Field id="b-name" label="ชื่อสาขา">
        <Input
          id="b-name"
          value={name}
          onChange={(e) => setName(e.target.value)}
          disabled={!canWrite}
        />
      </Field>
      <Field id="b-address" label="ที่อยู่">
        <Input
          id="b-address"
          value={address}
          onChange={(e) => setAddress(e.target.value)}
          disabled={!canWrite}
        />
      </Field>
      <Field id="b-phone" label="เบอร์โทร">
        <Input
          id="b-phone"
          value={phone}
          onChange={(e) => setPhone(e.target.value)}
          disabled={!canWrite}
        />
      </Field>
      {canWrite && (
        <Button type="submit" disabled={busy} className="self-start">
          {busy ? "กำลังบันทึก…" : "บันทึก"}
        </Button>
      )}
    </form>
  );
}

export function SettingsPage() {
  const { can } = useAuth();
  const canRead = can("settings.read");
  const canWrite = can("settings.write");
  const [settings, setSettings] = useState<Settings | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!canRead) return;
    void api.GET("/admin/settings").then(({ data, error: err }) => {
      if (err || !data) return setError(errorMessage(err));
      setSettings(data.data);
    });
  }, [canRead]);

  if (!canRead) {
    return (
      <Alert role="alert">
        <AlertDescription>คุณไม่มีสิทธิ์ดูการตั้งค่าร้าน</AlertDescription>
      </Alert>
    );
  }

  return (
    <div className="mx-auto flex max-w-xl flex-col gap-8">
      <h1 className="text-2xl font-semibold">ตั้งค่าร้าน</h1>
      {error && (
        <Alert variant="destructive" role="alert">
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      )}
      {settings && (
        <>
          <RestaurantForm value={settings.restaurant} canWrite={canWrite} onSaved={setSettings} />
          <BranchForm value={settings.branch} canWrite={canWrite} onSaved={setSettings} />
        </>
      )}
    </div>
  );
}
