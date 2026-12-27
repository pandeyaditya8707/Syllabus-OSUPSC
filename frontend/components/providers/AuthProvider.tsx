"use client";

import React, { createContext, useCallback, useContext, useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import {
  ApiError,
  apiFetch,
  clearStoredTokens,
  getStoredTokens,
  setStoredTokens,
} from "@/lib/api";
import type { AuthResponse, ProfileResponse } from "@/types";

interface AuthContextValue {
  profile: ProfileResponse | null;
  loading: boolean;
  theme: "dark" | "light";
  setTheme: (t: "dark" | "light") => void;
  refreshProfile: () => Promise<ProfileResponse | null>;
  login: (email: string, password: string) => Promise<void>;
  register: (fullName: string, email: string, password: string) => Promise<void>;
  logout: () => Promise<void>;
}

const AuthContext = createContext<AuthContextValue | null>(null);

export function AuthProvider({ children }: { children: React.ReactNode }) {
  const router = useRouter();
  const [profile, setProfile] = useState<ProfileResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [theme, setThemeState] = useState<"dark" | "light">("light");

  const applyTheme = useCallback((t: "dark" | "light") => {
    setThemeState(t);
    if (typeof document !== "undefined") {
      document.documentElement.classList.remove("dark", "light");
      document.documentElement.classList.add(t);
    }
  }, []);

  const refreshProfile = useCallback(async () => {
    const { access } = getStoredTokens();
    if (!access) {
      await Promise.resolve();
      setProfile(null);
      setLoading(false);
      return null;
    }
    try {
      const data = await apiFetch<ProfileResponse>("/api/v1/users/me");
      setProfile(data);
      if (data.preferences?.theme === "light" || data.preferences?.theme === "dark") {
        applyTheme(data.preferences.theme);
      }
      return data;
    } catch (err: unknown) {
      if (err instanceof ApiError && (err.status === 401 || err.status === 403)) {
        clearStoredTokens();
        setProfile(null);
      }
      return null;
    } finally {
      setLoading(false);
    }
  }, [applyTheme]);

  useEffect(() => {
    if (typeof document !== "undefined") {
      document.documentElement.classList.remove("dark");
      document.documentElement.classList.add("light");
    }
    void Promise.resolve().then(refreshProfile);
  }, [refreshProfile]);

  const setTheme = useCallback(
    async (t: "dark" | "light") => {
      applyTheme(t);
      if (profile) {
        try {
          await apiFetch("/api/v1/users/preferences", {
            method: "PATCH",
            body: JSON.stringify({ theme: t }),
          });
        } catch {
          // ignore network error on theme preference sync
        }
      }
    },
    [applyTheme, profile]
  );

  const login = async (email: string, password: string) => {
    const res = await apiFetch<AuthResponse>(
      "/api/v1/auth/login",
      {
        method: "POST",
        body: JSON.stringify({ email, password }),
      },
      false
    );
    setStoredTokens(res.access_token, res.refresh_token);
    const prof = await refreshProfile();
    if (prof && !prof.user.onboarding_completed && prof.user.role !== "admin") {
      router.push("/onboarding");
    } else {
      router.push("/dashboard");
    }
  };

  const register = async (fullName: string, email: string, password: string) => {
    const res = await apiFetch<AuthResponse>(
      "/api/v1/auth/register",
      {
        method: "POST",
        body: JSON.stringify({ full_name: fullName, email, password }),
      },
      false
    );
    setStoredTokens(res.access_token, res.refresh_token);
    await refreshProfile();
    router.push("/onboarding");
  };

  const logout = async () => {
    const { refresh } = getStoredTokens();
    try {
      await apiFetch("/api/v1/auth/logout", {
        method: "POST",
        body: JSON.stringify({ refresh_token: refresh || "" }),
      });
    } catch {
      // ignore logout error
    }
    clearStoredTokens();
    setProfile(null);
    router.push("/login");
  };

  return (
    <AuthContext.Provider
      value={{
        profile,
        loading,
        theme,
        setTheme,
        refreshProfile,
        login,
        register,
        logout,
      }}
    >
      {children}
    </AuthContext.Provider>
  );
}

export function useAuth() {
  const ctx = useContext(AuthContext);
  if (!ctx) throw new Error("useAuth must be used inside AuthProvider");
  return ctx;
}
