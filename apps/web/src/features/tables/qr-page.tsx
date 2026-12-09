"use client";

import QRCode from "qrcode";
import { useParams } from "next/navigation";
import { useCallback, useEffect, useState } from "react";

import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { useAuth } from "@/features/auth/auth-provider";
import { api } from "@/lib/api-client";
import { errorMessage } from "@/lib/api-errors";
import type { components } from "@/lib/api/schema";

type QR = components["schemas"]["QRCode"];

/** Printable QR sign for one table. The code points at the guest page, /t/<token>, on this site. */
export function QrPage() {
  const { id } = useParams<{ id: string }>();
  const { can } = useAuth();
  const canWrite = can("tables.write");
  const [qr, setQr] = useState<QR | null>(null);
  const [svg, setSvg] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [confirm, setConfirm] = useState(false);
  const [busy, setBusy] = useState(false);

  const show = useCallback(async (next: QR) => {
    const url = `${window.location.origin}${next.path}`;
    setSvg(await QRCode.toString(url, { type: "svg", margin: 1, errorCorrectionLevel: "M" }));
    setQr(next);
  }, []);

  useEffect(() => {
    if (!canWrite) return;
    let live = true;
    const t = setTimeout(() => {
      void (async () => {
        const { data, error: err } = await api.GET("/admin/tables/{id}/qr", {
          params: { path: { id } },
        });
        if (!live) return;
        if (err || !data) return setError(errorMessage(err));
        await show(data.data);
      })();
    }, 0);
    return () => {
      live = false;
      clearTimeout(t);
    };
  }, [id, canWrite, show]);

  async function rotate() {
    setBusy(true);
    const { data, error: err } = await api.POST("/admin/tables/{id}/qr/rotate", {
      params: { path: { id } },
    });
    setBusy(false);
    setConfirm(false);
    if (err || !data) return setError(errorMessage(err));
    setError(null);
    await show(data.data);
  }

  if (!canWrite) {
    return (
      <Alert role="alert">
        <AlertDescription>คุณไม่มีสิทธิ์จัดการ QR ของโต๊ะ</AlertDescription>
      </Alert>
    );
  }

  return (
    <div className="mx-auto flex max-w-md flex-col items-center gap-4">
      {error && (
        <Alert variant="destructive" role="alert" className="print:hidden">
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      )}
      {qr && (
        <section
          aria-label={`QR โต๊ะ ${qr.code}`}
          className="flex w-full flex-col items-center gap-3 rounded-xl border p-6 print:border-0"
        >
          <h1 className="text-4xl font-bold">โต๊ะ {qr.code}</h1>
          <div
            role="img"
            aria-label={`QR code ของโต๊ะ ${qr.code}`}
            className="w-full max-w-72 [&>svg]:h-auto [&>svg]:w-full"
            dangerouslySetInnerHTML={{ __html: svg }}
          />
          <p className="text-lg">สแกนเพื่อดูเมนูและสั่งอาหาร</p>
          <p className="text-muted-foreground text-xs break-all">{`${window.location.origin}${qr.path}`}</p>
        </section>
      )}
      <div className="flex gap-2 print:hidden">
        <Button onClick={() => window.print()} disabled={!qr}>
          พิมพ์
        </Button>
        <Button variant="outline" onClick={() => setConfirm(true)} disabled={!qr}>
          สร้าง QR ใหม่
        </Button>
      </div>
      <Dialog open={confirm} onOpenChange={setConfirm}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>สร้าง QR ใหม่</DialogTitle>
          </DialogHeader>
          <p className="text-sm">
            QR ที่พิมพ์ไว้แล้วจะใช้งานไม่ได้ทันที ต้องพิมพ์ใหม่และเปลี่ยนที่โต๊ะ ควรทำเมื่อสงสัยว่า QR ถูกนำไปใช้ผิดวัตถุประสงค์
          </p>
          <DialogFooter>
            <Button variant="outline" onClick={() => setConfirm(false)}>
              ยกเลิก
            </Button>
            <Button variant="destructive" disabled={busy} onClick={() => void rotate()}>
              {busy ? "กำลังสร้าง…" : "สร้างใหม่"}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
