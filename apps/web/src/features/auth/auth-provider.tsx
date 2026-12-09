"use client";

import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useSyncExternalStore,
} from "react";

import { api } from "@/lib/api-client";
import { errorMessage } from "@/lib/api-errors";
import {
  clearSession,
  getState,
  refreshSession,
  setSession,
  subscribe,
  type AuthState,
} from "@/lib/auth/session";
import { BRANCH_CHOSEN_KEY } from "./branch";

type LoginResult = { ok: true } | { ok: false; message: string };

type AuthContextValue = AuthState & {
  login: (username: string, password: string) => Promise<LoginResult>;
  logout: () => Promise<void>;
  can: (permission: string) => boolean;
};

const AuthContext = createContext<AuthContextValue | null>(null);

export function AuthProvider({ children }: { children: React.ReactNode }) {
  const state = useSyncExternalStore(subscribe, getState, getState);

  // Recover the session after a page load from the HttpOnly refresh cookie.
  useEffect(() => {
    if (getState().status === "loading") {
      void refreshSession().then((ok) => {
        if (!ok && getState().status === "loading") clearSession();
      });
    }
  }, []);

  const login = useCallback(async (username: string, password: string): Promise<LoginResult> => {
    try {
      const { data, error } = await api.POST("/auth/login", { body: { username, password } });
      if (!data) return { ok: false, message: errorMessage(error) };
      sessionStorage.removeItem(BRANCH_CHOSEN_KEY);
      setSession(data.data.access_token, data.data.user);
      return { ok: true };
    } catch {
      return { ok: false, message: "เชื่อมต่อเซิร์ฟเวอร์ไม่ได้ กรุณาลองใหม่" };
    }
  }, []);

  const logout = useCallback(async () => {
    try {
      await api.POST("/auth/logout");
    } finally {
      sessionStorage.removeItem(BRANCH_CHOSEN_KEY);
      clearSession();
    }
  }, []);

  const value = useMemo<AuthContextValue>(
    () => ({
      ...state,
      login,
      logout,
      can: (permission) => state.user?.permissions.includes(permission) ?? false,
    }),
    [state, login, logout],
  );

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth(): AuthContextValue {
  const ctx = useContext(AuthContext);
  if (!ctx) throw new Error("useAuth must be used inside <AuthProvider>");
  return ctx;
}
