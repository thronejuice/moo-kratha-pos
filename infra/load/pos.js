// A busy evening: 30 tables opened, 120 guests browsing and ordering from their phones, the kitchen clearing
// dishes and two staff screens refreshing. Guests poll every 5 s, the worst case (socket down).
// shortcut: HTTP only, add WebSocket connections when realtime delivery needs a measured number.
import { check, fail, sleep } from "k6";
import exec from "k6/execution";
import http from "k6/http";

const BASE = `${__ENV.BASE_URL}/api/v1`;
const TABLES = 30;
const GUESTS = 120;

export const options = {
  setupTimeout: "2m",
  scenarios: {
    // Guests arrive over 3 minutes: QR resolve is limited to 60 a minute for one shop address.
    guests: {
      executor: "per-vu-iterations",
      exec: "guest",
      vus: GUESTS,
      iterations: 1,
      maxDuration: "6m",
    },
    kitchen: { executor: "constant-vus", exec: "kitchen", vus: 1, duration: "5m" },
    screens: { executor: "constant-vus", exec: "screen", vus: 2, duration: "5m" },
  },
  thresholds: {
    http_req_duration: ["p(95)<500"],
    http_req_failed: ["rate<0.01"],
    checks: ["rate>0.99"],
  },
};

function call(method, path, token, body, headers = {}) {
  return http.request(method, BASE + path, body ? JSON.stringify(body) : null, {
    headers: {
      "Content-Type": "application/json",
      ...(token ? { Authorization: `Bearer ${token}` } : {}),
      ...headers,
    },
    // One metric per route, not per id.
    tags: { name: `${method} ${path.replace(/[0-9a-f]{8}-[0-9a-f-]{27}/g, ":id")}` },
  });
}

function must(res, what) {
  if (res.status >= 300) fail(`${what}: ${res.status} ${res.body}`);
  return res.json("data");
}

export function setup() {
  const login = must(
    call("POST", "/auth/login", null, {
      username: __ENV.OWNER_USER,
      password: __ENV.OWNER_PASSWORD,
    }),
    "login",
  );
  const staff = login.access_token;
  const get = (path) => must(call("GET", path, staff), path);
  const post = (path, body) => must(call("POST", path, staff, body), path);

  const pkg = get("/admin/packages")[0];
  const adult = get("/admin/guest-types")[0];
  const category = post("/admin/menu-categories", { name: "Load test" });
  const items = [];
  for (let i = 1; i <= 20; i++) {
    items.push(
      post("/admin/menu-items", {
        category_id: category.id,
        name: `Dish ${i}`,
        pricing_type: "extra",
        price: 20,
      }).id,
    );
  }
  const codes = [];
  for (let i = 1; i <= TABLES; i++) {
    const table = post("/admin/tables", { code: `L${i}`, seats: 4 });
    post(`/pos/tables/${table.id}/open`, {
      package_id: pkg.id,
      guests: [{ guest_type_id: adult.id, count: 4 }],
    });
    codes.push(get(`/admin/tables/${table.id}/qr`).token);
  }
  return { staff, items, codes };
}

export function guest(data) {
  const n = exec.vu.idInTest % GUESTS;
  sleep((n * 180) / GUESTS);
  const scan = must(call("POST", "/customer/resolve", null, { token: data.codes[n % TABLES] }), "scan");
  const token = scan.token;
  check(call("GET", "/customer/menu", token), { menu: (r) => r.status === 200 });
  // 2 minutes at the table, ordering once a minute.
  for (let i = 0; i < 24; i++) {
    if (i % 12 === 1) {
      const pick = () => ({ menu_item_id: data.items[Math.floor(Math.random() * data.items.length)], quantity: 1 });
      const res = call("POST", "/customer/orders", token, { items: [pick(), pick()] }, {
        "Idempotency-Key": uuid(),
      });
      check(res, { ordered: (r) => r.status === 201 });
    }
    check(call("GET", "/customer/session", token), { session: (r) => r.status === 200 });
    check(call("GET", "/customer/orders", token), { orders: (r) => r.status === 200 });
    sleep(5);
  }
}

export function kitchen(data) {
  const res = call("GET", "/pos/kitchen", data.staff);
  if (!check(res, { board: (r) => r.status === 200 })) return sleep(1);
  const waiting = res.json("data.orders").flatMap((o) => o.items).filter((i) => i.status === "pending");
  for (const item of waiting.slice(0, 20)) {
    for (const status of ["preparing", "served"]) {
      const moved = call("PATCH", `/pos/order-items/${item.id}/status`, data.staff, { status });
      check(moved, { moved: (r) => r.status === 200 });
    }
  }
  sleep(2);
}

export function screen(data) {
  check(call("GET", "/pos/tables", data.staff), { dashboard: (r) => r.status === 200 });
  sleep(5);
}

function uuid() {
  return "xxxxxxxx-xxxx-4xxx-8xxx-xxxxxxxxxxxx".replace(/x/g, () => Math.floor(Math.random() * 16).toString(16));
}
