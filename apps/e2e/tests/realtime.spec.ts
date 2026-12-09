import { expect, type Page, test, type WebSocketRoute } from "@playwright/test";

import {
  login,
  openFromNav,
  OwnerApi,
  OWNER_USER,
  ownerPassword,
  RUN,
} from "./helpers";

// The screens follow the WebSocket (through nginx), fall back to polling when it drops, and pick it up again.
// While connected a screen polls only every 30 s, so a change that shows within 3 s came through the socket.
test.describe.configure({ mode: "serial" });

const table = (n: number) => `R${n}-${RUN}`;
const FAST = { timeout: 3000 };

type Message = { type: string; kind?: string; session_id?: string };

/** Sits between a page and the server's socket: records what arrives, and can cut the line. */
async function tap(page: Page) {
  const line = {
    down: false,
    messages: [] as Message[],
    sockets: [] as WebSocketRoute[],
    hellos: () => line.messages.filter((m) => m.type === "hello").length,
    async cut() {
      line.down = true;
      await Promise.all(line.sockets.splice(0).map((s) => s.close()));
    },
  };
  await page.routeWebSocket(/\/api\/v1\/ws/, (ws) => {
    if (line.down) return void ws.close();
    const server = ws.connectToServer();
    server.onMessage((data) => {
      line.messages.push(JSON.parse(String(data)) as Message);
      ws.send(data);
    });
    line.sockets.push(ws);
  });
  return line;
}

let api: OwnerApi;
let staff: Page;
let staffLine: Awaited<ReturnType<typeof tap>>;
const tableIds: string[] = [];
let openBody: Record<string, unknown>;
let menuItemId: string;

const open = async (n: number) =>
  String((await api.post(`/pos/tables/${tableIds[n]}/open`, openBody)).id);

test.beforeAll(async ({ browser }) => {
  api = await OwnerApi.login();
  for (let n = 0; n < 4; n++) {
    const t = await api.post("/admin/tables", { code: table(n), seats: 4 });
    tableIds.push(String(t.id));
  }
  const cat = await api.post("/admin/menu-categories", {
    name: `หมวดสด ${RUN}`,
  });
  const item = await api.post("/admin/menu-items", {
    category_id: cat.id,
    name: `น้ำแข็ง ${RUN}`,
  });
  menuItemId = String(item.id);
  // 15 minutes with a warning at 14 left: the shortest package, warned about one minute after opening.
  const pkg = await api.post("/admin/packages", {
    name: `แพ็กเรียลไทม์ ${RUN}`,
    price: 199,
    duration_minutes: 15,
    warning_offsets_minutes: [14],
  });
  await api.put(`/admin/packages/${pkg.id}/items`, { item_ids: [item.id] });
  const guestType = await api.post("/admin/guest-types", {
    name: `ลูกค้าสด ${RUN}`,
    price_percent: 100,
  });
  openBody = {
    package_id: pkg.id,
    guests: [{ guest_type_id: guestType.id, count: 1 }],
  };

  staff = await browser.newPage();
  staffLine = await tap(staff);
  await login(staff, OWNER_USER, ownerPassword());
  await openFromNav(staff, "โต๊ะ (POS)", "โต๊ะ");
});
test.afterAll(async () => {
  await staff.close();
  await api.dispose();
});

const countdown = (n: number) => staff.getByTestId(`countdown-${table(n)}`);

test("the table board follows the socket, survives losing it and takes it up again", async () => {
  await expect.poll(staffLine.hellos).toBeGreaterThan(0);
  await staff.waitForTimeout(1000); // let the reload that follows connecting finish
  await open(0);
  await expect(countdown(0)).toBeVisible(FAST);

  await staffLine.cut();
  await open(1);
  // back to polling every 5 s
  await expect(countdown(1)).toBeVisible({ timeout: 8000 });

  const before = staffLine.hellos();
  staffLine.down = false;
  await expect
    .poll(staffLine.hellos, { timeout: 40_000 })
    .toBeGreaterThan(before);
  await staff.waitForTimeout(1000);
  await open(2);
  await expect(countdown(2)).toBeVisible(FAST);
});

test("the guest page follows the kitchen, and both sides are warned that time is running out", async ({
  browser,
}) => {
  test.setTimeout(150_000);
  const sessionId = await open(3);
  const qr = await api.get(`/admin/tables/${tableIds[3]}/qr`);
  const guest = await browser.newPage();
  const guestLine = await tap(guest);
  await guest.goto(`/t/${String(qr.token)}`);
  await expect.poll(guestLine.hellos).toBeGreaterThan(0);
  await guest.getByRole("tab", { name: "ออเดอร์" }).click();
  await guest.waitForTimeout(1000);

  await api.post(`/pos/sessions/${sessionId}/orders`, {
    items: [{ menu_item_id: menuItemId, quantity: 1 }],
  });
  await expect(guest.getByRole("listitem", { name: /^ออเดอร์ O-/ })).toBeVisible(
    FAST,
  );

  for (const line of [staffLine, guestLine]) {
    await expect
      .poll(
        () =>
          line.messages.some(
            (m) => m.kind === "session.warning" && m.session_id === sessionId,
          ),
        { timeout: 90_000 },
      )
      .toBe(true);
  }
  await guest.close();
});
