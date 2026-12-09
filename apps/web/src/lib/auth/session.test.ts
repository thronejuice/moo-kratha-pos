import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import {
  authFetch,
  clearSession,
  getAccessToken,
  getState,
  refreshSession,
  resetSession,
  selectBranchSession,
  setSession,
} from "./session";

const user = {
  id: "00000000-0000-4000-8000-000000000001",
  username: "owner",
  display_name: "Owner",
  role: { id: "r1", code: "owner" as const, name: "Owner" },
  permissions: ["users.read"],
  must_change_password: false,
  branch: { id: "b1", name: "สาขา 1" },
  branches: [{ id: "b1", name: "สาขา 1" }],
};

const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
const refreshOk = (token: string) => json(200, { data: { access_token: token, user } });
const url = (path: string) => `http://localhost/api/v1${path}`;

const fetchMock = vi.fn<typeof fetch>();

beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  fetchMock.mockReset();
  resetSession();
});
afterEach(() => vi.unstubAllGlobals());

const authHeader = (call: number) =>
  (fetchMock.mock.calls[call][0] as Request).headers.get("Authorization");

describe("session state", () => {
  it("keeps the access token in memory and exposes the user", () => {
    expect(getState().status).toBe("loading");
    setSession("tok", user);
    expect(getAccessToken()).toBe("tok");
    expect(getState()).toEqual({ status: "authenticated", user });
    clearSession();
    expect(getAccessToken()).toBeNull();
    expect(getState().status).toBe("anonymous");
  });
});

describe("authFetch", () => {
  it("adds the bearer token", async () => {
    setSession("tok", user);
    fetchMock.mockResolvedValue(json(200, {}));
    await authFetch(new Request(url("/admin/users")));
    expect(authHeader(0)).toBe("Bearer tok");
  });

  it("sends no Authorization header before login", async () => {
    fetchMock.mockResolvedValue(json(200, {}));
    await authFetch(new Request(url("/ready")));
    expect(authHeader(0)).toBeNull();
  });

  it("refreshes once after a 401 and retries with the new token, including the request body", async () => {
    setSession("old", user);
    fetchMock
      .mockResolvedValueOnce(json(401, {}))
      .mockResolvedValueOnce(refreshOk("new"))
      .mockResolvedValueOnce(json(200, { ok: true }));

    const res = await authFetch(
      new Request(url("/admin/users"), { method: "POST", body: '{"a":1}' }),
    );

    expect(res.status).toBe(200);
    expect(fetchMock).toHaveBeenCalledTimes(3);
    expect(String(fetchMock.mock.calls[1][0])).toBe("/api/v1/auth/refresh");
    expect(authHeader(2)).toBe("Bearer new");
    expect(await (fetchMock.mock.calls[2][0] as Request).text()).toBe('{"a":1}');
  });

  it("sends only one refresh request when several calls get a 401 at once", async () => {
    setSession("old", user);
    let refreshCalls = 0;
    fetchMock.mockImplementation(async (input) => {
      if (typeof input === "string") {
        refreshCalls++;
        await new Promise((r) => setTimeout(r, 10));
        return refreshOk("new");
      }
      return (input as Request).headers.get("Authorization") === "Bearer new"
        ? json(200, {})
        : json(401, {});
    });

    const results = await Promise.all(
      [1, 2, 3].map(() => authFetch(new Request(url("/admin/users")))),
    );

    expect(results.map((r) => r.status)).toEqual([200, 200, 200]);
    expect(refreshCalls).toBe(1);
  });

  it("returns the original 401 and signs out when the refresh fails", async () => {
    setSession("old", user);
    fetchMock.mockResolvedValueOnce(json(401, { x: 1 })).mockResolvedValueOnce(json(401, {}));
    const res = await authFetch(new Request(url("/admin/users")));
    expect(res.status).toBe(401);
    expect(getState().status).toBe("anonymous");
    expect(getAccessToken()).toBeNull();
  });

  it("does not try to refresh when login itself returns 401", async () => {
    fetchMock.mockResolvedValue(json(401, {}));
    const res = await authFetch(new Request(url("/auth/login"), { method: "POST", body: "{}" }));
    expect(res.status).toBe(401);
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });
});

describe("refreshSession", () => {
  it("reports an unreachable server instead of signing out", async () => {
    fetchMock.mockResolvedValue(json(504, {}));
    expect(await refreshSession()).toBe(false);
    expect(getState().status).toBe("unreachable");
  });

  it("keeps the user signed in on a network error", async () => {
    setSession("tok", user);
    fetchMock.mockRejectedValue(new TypeError("offline"));
    expect(await refreshSession()).toBe(false);
    expect(getState().status).toBe("authenticated");
  });
});

describe("branches", () => {
  const other = {
    ...user,
    branch: { id: "b2", name: "สาขา 2" },
    branches: [...user.branches, { id: "b2", name: "สาขา 2" }],
  };

  it("reloads the page when a silent refresh lands in another branch", async () => {
    const reload = vi.fn();
    vi.stubGlobal("location", { reload });
    setSession("old", user);
    fetchMock.mockResolvedValueOnce(json(200, { data: { access_token: "new", user: other } }));
    await refreshSession();
    expect(reload).toHaveBeenCalled();
  });

  it("does not reload when the branch is unchanged", async () => {
    const reload = vi.fn();
    vi.stubGlobal("location", { reload });
    setSession("old", user);
    fetchMock.mockResolvedValueOnce(refreshOk("new"));
    await refreshSession();
    expect(reload).not.toHaveBeenCalled();
  });

  it("selects a branch after an in-flight refresh instead of racing it", async () => {
    setSession("old", user);
    let finishRefresh!: (r: Response) => void;
    fetchMock.mockImplementationOnce(() => new Promise<Response>((r) => (finishRefresh = r)));
    const refresh = refreshSession();
    fetchMock.mockResolvedValueOnce(json(200, { data: { access_token: "picked", user: other } }));
    const select = selectBranchSession("b2");
    await Promise.resolve();
    expect(fetchMock).toHaveBeenCalledTimes(1); // the select has not been sent yet
    finishRefresh(refreshOk("refreshed"));
    await refresh;
    expect(await select).toBeNull();
    expect(fetchMock).toHaveBeenCalledTimes(2);
    expect(getAccessToken()).toBe("picked");
    expect(getState().user?.branch.id).toBe("b2");
  });

  it("returns the server message when the branch is refused", async () => {
    setSession("old", user);
    fetchMock.mockResolvedValueOnce(
      json(403, {
        success: false,
        error: { code: "BRANCH_FORBIDDEN", message: "You cannot enter that branch" },
      }),
    );
    expect(await selectBranchSession("b9")).toBe("You cannot enter that branch");
    expect(getAccessToken()).toBe("old");
  });
});
