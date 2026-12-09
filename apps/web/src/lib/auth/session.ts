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
    setSession(body.data.access_token, body.data.user);
    return true;
  } catch {
    // Network error: do not sign the user out, they may just be offline for a moment.
    markUnreachable();
    return false;
  }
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
