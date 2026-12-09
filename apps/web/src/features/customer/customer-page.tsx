"use client";

import { newKey } from "@/lib/utils";
import { useParams } from "next/navigation";
import { useCallback, useEffect, useRef, useState } from "react";

import { Alert, AlertDescription } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { guestTicket, useLive } from "@/lib/live";
import { customerApi, setCustomerToken } from "@/lib/customer-client";
import type { components } from "@/lib/api/schema";

import { formatCountdown, secondsLeft } from "../pos/pos-types";
import {
  addToCart,
  type Cart,
  cartCount,
  cartSignature,
  emptyCart,
  loadCart,
  saveCart,
  setQuantity,
} from "./cart";
import { CartView } from "./cart-view";
import { customerError, customerErrorCode } from "./messages";
import { MenuList } from "./menu-list";
import { OrdersView } from "./orders-view";
import { CallStaff } from "./call-staff";
import { PushPrompt } from "./push-prompt";

type CustomerSession = components["schemas"]["CustomerSession"];
type Category = components["schemas"]["CustomerMenuCategory"];
type Order = components["schemas"]["CustomerOrder"];

type Tab = "menu" | "cart" | "orders";

/** The page a guest lands on after scanning the QR code on the table. No sign-in. */
export function CustomerPage() {
  const { token: qr } = useParams<{ token: string }>();
  const [session, setSession] = useState<CustomerSession | null>(null);
  const [problem, setProblem] = useState<string | null>(null);
  const [menu, setMenu] = useState<Category[]>([]);
  const [orders, setOrders] = useState<Order[]>([]);
  const [cart, setCart] = useState<Cart>(() => emptyCart(""));
  const [note, setNote] = useState("");
  const [tab, setTab] = useState<Tab>("menu");
  const [busy, setBusy] = useState(false);
  const [formError, setFormError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [now, setNow] = useState(() => Date.now());
  const [fetchedAt, setFetchedAt] = useState(() => Date.now());
  // One key per basket: a retry after a dropped connection reuses it, so the kitchen gets one order.
  const attempt = useRef<{ key: string; signature: string } | null>(null);

  const hasSession = useRef(false);

  const applySession = useCallback((s: CustomerSession) => {
    setFetchedAt(Date.now());
    hasSession.current = true;
    setSession(s);
    // A basket from an earlier party at this table must not carry over to the next one.
    const id = s.timer.session_id;
    setCart((c) => (c.sessionId && c.sessionId !== id ? emptyCart(id) : c));
  }, []);

  /** Scan the QR code: get a customer token for the table's current session. */
  const resolve = useCallback(async (): Promise<CustomerSession | null> => {
    setCustomerToken(null);
    const res = await customerApi
      .POST("/customer/resolve", { body: { token: qr } })
      .catch(() => null);
    if (!res) {
      // Offline: keep showing what we have; the next poll tries again.
      if (!hasSession.current) setProblem("เชื่อมต่อเซิร์ฟเวอร์ไม่ได้ กรุณาลองอีกครั้ง");
      return null;
    }
    const { data, error } = res;
    if (!data) {
      // After the page was open, a table that cannot be scanned any more (closed and paid, or its QR was
      // replaced meanwhile) means this visit is over.
      const code = customerErrorCode(error);
      const ended = hasSession.current && (code === "NO_ACTIVE_SESSION" || code === "QR_NOT_FOUND");
      setProblem(
        ended ? customerError({ error: { code: "SESSION_ENDED" } }) : customerError(error),
      );
      return null;
    }
    setCustomerToken(data.data.token);
    setProblem(null);
    applySession(data.data.session);
    return data.data.session;
  }, [qr, applySession]);

  const refresh = useCallback(async () => {
    const [s, o] = await Promise.all([
      customerApi.GET("/customer/session"),
      customerApi.GET("/customer/orders"),
    ]).catch(() => [null, null] as const);
    if (!s || !o) return; // offline; try again on the next poll
    if (s.response?.status === 401 || o.response?.status === 401) {
      // The session ended, or a new party sat down; scan again (this fails once the table is closed).
      await resolve();
      return;
    }
    if (s.data) applySession(s.data.data);
    if (o.data) setOrders(o.data.data);
  }, [resolve, applySession]);

  // First load: resolve, then fetch the menu and orders, and restore this device's basket.
  useEffect(() => {
    let live = true;
    const t = setTimeout(() => {
      void (async () => {
        const s = await resolve();
        if (!s || !live) return;
        const [m, o] = await Promise.all([
          customerApi.GET("/customer/menu"),
          customerApi.GET("/customer/orders"),
        ]);
        if (!live) return;
        if (m.data) setMenu(m.data.data);
        if (o.data) setOrders(o.data.data);
        setCart(loadCart(qr, s.timer.session_id));
      })();
    }, 0);
    return () => {
      live = false;
      clearTimeout(t);
    };
  }, [qr, resolve]);

  // Before the first resolve there is no token, so the ticket request fails and is retried.
  const pollMs = useLive(guestTicket, refresh, session?.timer.session_id);

  // Poll the table's state, and tick the clock for the countdown.
  const ready = session !== null;
  useEffect(() => {
    if (!ready) return;
    const poll = setInterval(() => void refresh(), pollMs);
    const tick = setInterval(() => setNow(Date.now()), 1000);
    return () => {
      clearInterval(poll);
      clearInterval(tick);
    };
  }, [ready, refresh, pollMs]);

  const sessionId = session?.timer.session_id ?? "";
  const max = session?.max_item_quantity ?? 1;

  function updateCart(next: Cart) {
    setCart(next);
    saveCart(qr, next);
  }

  if (problem && !session) {
    return (
      <Screen>
        <Alert role="alert">
          <AlertDescription>{problem}</AlertDescription>
        </Alert>
        <Button className="mt-4" onClick={() => void resolve()}>
          ลองอีกครั้ง
        </Button>
      </Screen>
    );
  }
  if (!session) {
    return (
      <Screen>
        <p role="status" className="text-muted-foreground py-10 text-center">
          กำลังโหลด…
        </p>
      </Screen>
    );
  }
  if (problem) {
    // The table was closed while the page was open.
    return (
      <Screen>
        <Alert role="status">
          <AlertDescription>{problem}</AlertDescription>
        </Alert>
      </Screen>
    );
  }

  const left = secondsLeft(session.timer.expires_at, session.timer.server_time, fetchedAt, now);
  const serverNow = new Date(session.timer.server_time).getTime() + (now - fetchedAt);
  const status = session.timer.status;
  const expired = left <= 0;
  const blockedReason = status === "payment_pending" ? "โต๊ะกำลังเช็คบิล สั่งอาหารเพิ่มไม่ได้" : null;
  const canOrder = blockedReason === null;

  async function submit() {
    const sig = cartSignature(cart, note);
    if (attempt.current?.signature !== sig) attempt.current = { key: newKey(), signature: sig };
    setBusy(true);
    setFormError(null);
    const { data, error, response } = await customerApi
      .POST("/customer/orders", {
        params: { header: { "Idempotency-Key": attempt.current.key } },
        body: {
          note: note.trim() || undefined,
          items: Object.values(cart.lines).map((l) => ({
            menu_item_id: l.id,
            quantity: l.quantity,
          })),
        },
      })
      .catch(() => ({ data: undefined, error: undefined, response: undefined }));
    setBusy(false);
    if (!data) {
      if (!response) return setFormError("ส่งไม่สำเร็จ เครือข่ายขัดข้อง กดส่งอีกครั้งได้ ระบบจะไม่สั่งซ้ำ");
      if (customerErrorCode(error) !== "IDEMPOTENCY_KEY_REUSED") attempt.current = null;
      return setFormError(customerError(error));
    }
    attempt.current = null;
    updateCart(emptyCart(sessionId));
    setNote("");
    setNotice("ส่งออเดอร์ให้ครัวแล้ว");
    setTab("orders");
    void refresh();
  }

  async function cancel(itemId: string, name: string) {
    const { error } = await customerApi.POST("/customer/order-items/{id}/cancel", {
      params: { path: { id: itemId } },
    });
    setNotice(error ? customerError(error) : `ยกเลิก ${name} แล้ว`);
    void refresh();
  }

  async function call(reason: "staff" | "bill") {
    const { error } = await customerApi.POST("/customer/calls", { body: { reason } });
    setNotice(error ? customerError(error) : "แจ้งพนักงานแล้ว");
    void refresh();
  }

  const warn = status === "warning" || (status === "occupied" && left <= 600);
  return (
    <Screen>
      <header className="bg-background sticky top-0 z-10 -mx-4 flex flex-col gap-2 border-b px-4 pb-3">
        <div className="flex items-center gap-2">
          <h1 className="flex-1 text-xl font-semibold">โต๊ะ {session.table_code}</h1>
          <Badge variant="outline">{session.package_name}</Badge>
        </div>
        <p
          className={`text-center text-2xl font-semibold tabular-nums ${
            expired ? "text-red-600" : warn ? "text-amber-600" : ""
          }`}
          aria-label="เวลาที่เหลือ"
        >
          {expired ? "หมดเวลาแล้ว" : `เหลือ ${formatCountdown(left)}`}
        </p>
        <PushPrompt key={sessionId} />
        <CallStaff calls={session.calls} onCall={(r) => void call(r)} />
        <div role="tablist" aria-label="ส่วนของหน้า" className="grid grid-cols-3 gap-1">
          {(
            [
              ["menu", "เมนู"],
              ["cart", `ตะกร้า${cartCount(cart) > 0 ? ` (${cartCount(cart)})` : ""}`],
              ["orders", "ออเดอร์"],
            ] as const
          ).map(([id, label]) => (
            <Button
              key={id}
              role="tab"
              aria-selected={tab === id}
              variant={tab === id ? "default" : "outline"}
              onClick={() => {
                setTab(id);
                setNotice(null);
              }}
            >
              {label}
            </Button>
          ))}
        </div>
      </header>

      {notice && (
        <Alert role="status">
          <AlertDescription>{notice}</AlertDescription>
        </Alert>
      )}
      {expired && !blockedReason && (
        <Alert role="status">
          <AlertDescription>
            หมดเวลารับประทานแล้ว โต๊ะยังเปิดอยู่และสั่งเพิ่มได้จนกว่าพนักงานจะปิดโต๊ะ
          </AlertDescription>
        </Alert>
      )}
      {blockedReason && tab !== "cart" && (
        <Alert role="status">
          <AlertDescription>{blockedReason}</AlertDescription>
        </Alert>
      )}

      {tab === "menu" && (
        <MenuList
          categories={menu}
          cart={cart}
          canOrder={canOrder}
          onAdd={(x) =>
            updateCart(
              addToCart(
                cart.sessionId ? cart : emptyCart(sessionId),
                { id: x.id, name: x.name, price: x.price, included: x.pricing_type === "included" },
                max,
              ),
            )
          }
        />
      )}
      {tab === "cart" && (
        <CartView
          cart={cart}
          note={note}
          canOrder={canOrder}
          blockedReason={blockedReason}
          busy={busy}
          error={formError}
          max={max}
          onChange={(id, q) => updateCart(setQuantity(cart, id, q, max))}
          onNote={setNote}
          onSubmit={() => void submit()}
        />
      )}
      {tab === "orders" && (
        <OrdersView
          orders={orders}
          nowMs={serverNow}
          cancelWindowSeconds={session.cancel_window_seconds}
          canCancel={status === "occupied" || status === "warning"}
          onCancel={(id, name) => void cancel(id, name)}
        />
      )}
    </Screen>
  );
}

function Screen({ children }: { children: React.ReactNode }) {
  return (
    <main className="mx-auto flex w-full max-w-md flex-1 flex-col gap-3 px-4 py-4">{children}</main>
  );
}
