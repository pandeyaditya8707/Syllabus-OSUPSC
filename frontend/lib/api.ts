import type {
  AdminActivityResponse,
  AdminUsersResponse,
  AuthResponse,
} from "@/types";

const API_BASE =
  process.env.NEXT_PUBLIC_API_URL?.replace(/\/$/, "") || "http://localhost:8080";

const ACCESS_KEY = "syllabusos_access_token";
const REFRESH_KEY = "syllabusos_refresh_token";

export class ApiError extends Error {
  status: number;
  code: string;
  constructor(status: number, code: string, message: string) {
    super(message);
    this.status = status;
    this.code = code;
  }
}

export function getStoredTokens() {
  if (typeof window === "undefined") return { access: null, refresh: null };
  return {
    access: localStorage.getItem(ACCESS_KEY),
    refresh: localStorage.getItem(REFRESH_KEY),
  };
}

export function setStoredTokens(access: string, refresh: string) {
  if (typeof window === "undefined") return;
  localStorage.setItem(ACCESS_KEY, access);
  localStorage.setItem(REFRESH_KEY, refresh);
}

export function clearStoredTokens() {
  if (typeof window === "undefined") return;
  localStorage.removeItem(ACCESS_KEY);
  localStorage.removeItem(REFRESH_KEY);
}

let refreshPromise: Promise<string | null> | null = null;

async function refreshAccessToken(): Promise<string | null> {
  if (refreshPromise) return refreshPromise;
  refreshPromise = (async () => {
    const { refresh } = getStoredTokens();
    if (!refresh) return null;
    try {
      const res = await fetch(`${API_BASE}/api/v1/auth/refresh`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ refresh_token: refresh }),
      });
      if (!res.ok) {
        if (res.status === 401 || res.status === 403) {
          clearStoredTokens();
          return null;
        }
        const errJson = await res.json().catch(() => ({}));
        throw new ApiError(
          res.status,
          errJson?.error?.code || "refresh_unavailable",
          errJson?.error?.message || `Token refresh failed with status ${res.status}`
        );
      }
      const json = await res.json();
      const data = json.data as AuthResponse;
      setStoredTokens(data.access_token, data.refresh_token);
      return data.access_token;
    } finally {
      refreshPromise = null;
    }
  })();
  return refreshPromise;
}

export async function apiFetch<T>(
  path: string,
  options: RequestInit = {},
  retryOnAuth = true
): Promise<T> {
  const { access } = getStoredTokens();
  const headers = new Headers(options.headers || {});
  if (!(options.body instanceof FormData) && !headers.has("Content-Type")) {
    headers.set("Content-Type", "application/json");
  }
  if (access && !headers.has("Authorization")) {
    headers.set("Authorization", `Bearer ${access}`);
  }

  const res = await fetch(`${API_BASE}${path}`, {
    ...options,
    headers,
  });

  if (res.status === 401 && retryOnAuth && !path.includes("/auth/")) {
    const newAccess = await refreshAccessToken();
    if (newAccess) {
      headers.set("Authorization", `Bearer ${newAccess}`);
      const retryRes = await fetch(`${API_BASE}${path}`, {
        ...options,
        headers,
      });
      const retryJson = await retryRes.json().catch(() => ({}));
      if (!retryRes.ok) {
        if (retryRes.status === 401 || retryRes.status === 403) {
          clearStoredTokens();
        }
        throw new ApiError(
          retryRes.status,
          retryJson?.error?.code || "api_error",
          retryJson?.error?.message || "Request failed"
        );
      }
      return retryJson.data as T;
    }
  }

  const json = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new ApiError(
      res.status,
      json?.error?.code || "api_error",
      json?.error?.message || `Request failed with status ${res.status}`
    );
  }
  return json.data as T;
}

export async function fetchAdminUsers(params?: {
  search?: string;
  limit?: number;
  offset?: number;
}): Promise<AdminUsersResponse> {
  const sp = new URLSearchParams();
  if (params?.search) sp.set("search", params.search);
  if (params?.limit !== undefined) sp.set("limit", String(params.limit));
  if (params?.offset !== undefined) sp.set("offset", String(params.offset));
  const qs = sp.toString();
  return apiFetch<AdminUsersResponse>(`/api/v1/admin/users${qs ? `?${qs}` : ""}`);
}

export async function fetchAdminActivity(params?: {
  user_id?: string;
  action?: string;
  limit?: number;
  offset?: number;
}): Promise<AdminActivityResponse> {
  const sp = new URLSearchParams();
  if (params?.user_id) sp.set("user_id", params.user_id);
  if (params?.action) sp.set("action", params.action);
  if (params?.limit !== undefined) sp.set("limit", String(params.limit));
  if (params?.offset !== undefined) sp.set("offset", String(params.offset));
  const qs = sp.toString();
  return apiFetch<AdminActivityResponse>(`/api/v1/admin/activity${qs ? `?${qs}` : ""}`);
}

export function getApiBase(): string {
  return API_BASE;
}
