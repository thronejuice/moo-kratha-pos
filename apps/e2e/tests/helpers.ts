import { randomBytes } from "node:crypto";
import { deflateSync, crc32 } from "node:zlib";

import {
  type APIRequestContext,
  expect,
  type Locator,
  type Page,
  request as playwrightRequest,
} from "@playwright/test";

export const OWNER_USER = process.env.E2E_OWNER_USER ?? "e2eowner";

export function ownerPassword(): string {
  const pw = process.env.E2E_OWNER_PASSWORD;
  if (!pw)
    throw new Error(
      "E2E_OWNER_PASSWORD is not set. Run the suite with ./run.sh.",
    );
  return pw;
}

/** Short random suffix so names never collide with earlier runs. */
export const RUN = randomBytes(3).toString("hex");

export async function login(page: Page, username: string, password: string) {
  await page.goto("/login");
  await page.getByLabel("ชื่อผู้ใช้").fill(username);
  await page.getByLabel("รหัสผ่าน").fill(password);
  await page.getByRole("button", { name: "เข้าสู่ระบบ" }).click();
}

/** Opens an admin page from the top navigation, as a user would. */
export async function openFromNav(page: Page, link: string, heading: string) {
  await page
    .getByRole("navigation", { name: "เมนูหลัก" })
    .getByRole("link", { name: link })
    .click();
  await expect(
    page.getByRole("heading", { name: heading, level: 1 }),
  ).toBeVisible();
}

/** A valid PNG of the given size, built without any image library. */
export function png(width: number, height: number): Buffer {
  const chunk = (type: string, data: Buffer) => {
    const body = Buffer.concat([Buffer.from(type), data]);
    const out = Buffer.alloc(12 + data.length);
    out.writeUInt32BE(data.length, 0);
    body.copy(out, 4);
    out.writeUInt32BE(crc32(body), 8 + data.length);
    return out;
  };
  const header = Buffer.alloc(13);
  header.writeUInt32BE(width, 0);
  header.writeUInt32BE(height, 4);
  header.set([8, 6, 0, 0, 0], 8); // 8-bit RGBA
  const row = Buffer.concat([Buffer.from([0]), Buffer.alloc(width * 4, 0xc8)]);
  const raw = Buffer.concat(Array.from({ length: height }, () => row));
  return Buffer.concat([
    Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]),
    chunk("IHDR", header),
    chunk("IDAT", deflateSync(raw)),
    chunk("IEND", Buffer.alloc(0)),
  ]);
}

/** The page-level error alert. Next.js adds its own role="alert" route announcer, which must be skipped. */
export function pageAlert(page: Page): Locator {
  return page.locator('[role="alert"]:not(#__next-route-announcer__)');
}

type Json = Record<string, unknown>;

/** Calls the API as the owner to prepare data. The browser flow under test then uses it like a real user. */
export class OwnerApi {
  private constructor(
    private readonly ctx: APIRequestContext,
    private token: string,
  ) {}

  static async login(): Promise<OwnerApi> {
    const ctx = await playwrightRequest.newContext({
      baseURL: process.env.E2E_BASE_URL ?? "http://localhost:8088",
    });
    const res = await ctx.post("/api/v1/auth/login", {
      data: { username: OWNER_USER, password: ownerPassword() },
    });
    expect(res.ok(), "owner API login").toBeTruthy();
    const body = (await res.json()) as { data: { access_token: string } };
    return new OwnerApi(ctx, body.data.access_token);
  }

  private async send(
    method: "post" | "put" | "patch",
    path: string,
    data: Json,
  ): Promise<Json> {
    const res = await this.ctx[method](`/api/v1${path}`, {
      data,
      headers: { Authorization: `Bearer ${this.token}` },
    });
    expect(
      res.ok(),
      `${method.toUpperCase()} ${path}: ${await res.text()}`,
    ).toBeTruthy();
    return ((await res.json()) as { data: Json }).data;
  }

  async get(path: string): Promise<Json> {
    const res = await this.ctx.get(`/api/v1${path}`, {
      headers: { Authorization: `Bearer ${this.token}` },
    });
    expect(res.ok(), `GET ${path}: ${await res.text()}`).toBeTruthy();
    return ((await res.json()) as { data: Json }).data;
  }

  post = (path: string, data: Json) => this.send("post", path, data);
  put = (path: string, data: Json) => this.send("put", path, data);
  patch = (path: string, data: Json) => this.send("patch", path, data);

  async roleId(code: string): Promise<string> {
    const res = await this.ctx.get("/api/v1/admin/roles", {
      headers: { Authorization: `Bearer ${this.token}` },
    });
    const roles = (
      (await res.json()) as { data: { id: string; code: string }[] }
    ).data;
    const role = roles.find((r) => r.code === code);
    expect(role, `role ${code}`).toBeTruthy();
    return role!.id;
  }

  /** Moves this API session into another branch (the owner may enter any), like the branch switcher does. */
  async selectBranch(branchId: string): Promise<void> {
    const res = await this.ctx.post("/api/v1/auth/select-branch", {
      data: { branch_id: branchId },
      headers: { Authorization: `Bearer ${this.token}` },
    });
    expect(res.ok(), `select-branch: ${await res.text()}`).toBeTruthy();
    const body = (await res.json()) as { data: { access_token: string } };
    this.token = body.data.access_token;
  }

  dispose = () => this.ctx.dispose();
}
