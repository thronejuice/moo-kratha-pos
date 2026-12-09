import type { components } from "@/lib/api/schema";

export type Me = components["schemas"]["Me"];
export type AuthStatus = "loading" | "authenticated" | "anonymous" | "unreachable";
export type AuthState = { status: AuthStatus; user: Me | null };

// The access token lives only in memory (never localStorage). The refresh token is an HttpOnly cookie
// that JavaScript cannot read, so a page reload recovers the session through /auth/refresh.
let accessToken: string | null = null;
let state: AuthState = { status: "loading", user: null };
let refreshing: Promise<boolean> | null = null;
const listeners = new Set<() => void>();

function setState(next: AuthState) {
  state = next;
  listeners.forEach((l) => l());
}

export function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

export function getState(): AuthState {
  return state;
}

export function getAccessToken() {
  return accessToken;
}

export function setSession(token: string, user: Me) {
  accessToken = token;
  setState({ status: "authenticated", user });
}

export function clearSession() {
  accessToken = null;
  setState({ status: "anonymous", user: null });
}

/** The server cannot be reached while we still do not know who the user is: say so instead of showing the login page. */
function markUnreachable() {
  if (state.status === "loading" || state.status === "unreachable") {
    setState({ status: "unreachable", user: null });
  }
}

/** Try again after an "unreachable" screen. */
export function retrySession(): Promise<boolean> {
  if (state.status === "unreachable") setState({ status: "loading", user: null });
  return refreshSession().then((ok) => {
    if (!ok && state.status === "loading") clearSession();
    return ok;
  });
}

/** Test helper: back to the initial state. */
export function resetSession() {
  accessToken = null;
  refreshing = null;
  state = { status: "loading", user: null };
}

/**
 * Exchange the refresh cookie for a new access token. Calls are single-flight because the server
 * treats a second use of a rotated refresh token as theft and revokes the whole session.
 */
export function refreshSession(): Promise<boolean> {
  refreshing ??= doRefresh().finally(() => {
    refreshing = null;
  });
  return refreshing;
}

async function doRefresh(): Promise<boolean> {
  try {
    const res = await fetch("/api/v1/auth/refresh", { method: "POST", credentials: "same-origin" });
    if (res.status >= 500) {
      markUnreachable();
      return false;
    }
    if (!res.ok) {
      clearSession();
      return false;
    }
    const body = (await res.json()) as { data: { access_token: string; user: Me } };
    const before = state.status === "authenticated" ? state.user?.branch.id : undefined;
    setSession(body.data.access_token, body.data.user);
    // The refresh cookie is shared by every tab. If another tab moved the session to a different branch, this
    // tab's screens and sockets still show the old one: start over rather than act in a branch we are not showing.
    if (before && before !== body.data.user.branch.id) window.location.reload();
    return true;
  } catch {
    // Network error: do not sign the user out, they may just be offline for a moment.
    markUnreachable();
    return false;
  }
}

/**
 * Move the session to another branch. Runs in the single-flight slot so no refresh can rotate the cookie at the same
 * time (that would look like token theft). Returns an error message, or null on success.
 */
export async function selectBranchSession(branchId: string): Promise<string | null> {
  await refreshing?.catch(() => undefined);
  let message: string | null = null;
  const attempt = async (): Promise<Response> =>
    fetch("/api/v1/auth/select-branch", {
      method: "POST",
      credentials: "same-origin",
      headers: {
        "Content-Type": "application/json",
        ...(accessToken ? { Authorization: `Bearer ${accessToken}` } : {}),
      },
      body: JSON.stringify({ branch_id: branchId }),
    });
  refreshing = (async () => {
    try {
      let res = await attempt();
      if (res.status === 401 && (await doRefresh())) res = await attempt(); // the access token had expired
      const body = (await res.json().catch(() => null)) as {
        data?: { access_token: string; user: Me };
        error?: { message?: string };
      } | null;
      if (!res.ok || !body?.data) {
        message = body?.error?.message ?? "สลับสาขาไม่ได้ กรุณาลองใหม่";
        return false;
      }
      setSession(body.data.access_token, body.data.user);
      return true;
    } catch {
      message = "เชื่อมต่อเซิร์ฟเวอร์ไม่ได้ กรุณาลองใหม่";
      return false;
    }
  })().finally(() => {
    refreshing = null;
  });
  await refreshing;
  return message;
}

const NO_RETRY_PATHS = ["/api/v1/auth/login", "/api/v1/auth/refresh", "/api/v1/auth/logout"];

function withToken(request: Request): Request {
  if (!accessToken) return request;
  const headers = new Headers(request.headers);
  headers.set("Authorization", `Bearer ${accessToken}`);
  return new Request(request, { headers });
}

/** fetch for the API client: adds the bearer token and retries once after a 401 by refreshing. */
export async function authFetch(request: Request): Promise<Response> {
  const retryCopy = request.clone();
  const response = await fetch(withToken(request));
  if (response.status !== 401 || NO_RETRY_PATHS.includes(new URL(request.url).pathname)) {
    return response;
  }
  const refreshed = await refreshSession();
  return refreshed ? fetch(withToken(retryCopy)) : response;
}
