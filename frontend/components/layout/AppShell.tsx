"use client";

import React, { useEffect, useState } from "react";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import {
  BarChart3,
  Bell,
  BookOpen,
  Bot,
  CalendarClock,
  CheckSquare,
  ChevronRight,
  FileText,
  Flame,
  LayoutDashboard,
  LogOut,
  Menu,
  Moon,
  PenTool,
  RefreshCw,
  Settings,
  Shield,
  Sun,
  Target,
  X,
} from "lucide-react";
import { useAuth } from "@/components/providers/AuthProvider";
import { StudyTimerWidget } from "@/components/shared/StudyTimerWidget";
import { apiFetch } from "@/lib/api";
import type { NotificationItem } from "@/types";
import { LoadingState } from "@/components/ui/primitives";

const NAV_ITEMS = [
  { href: "/dashboard", label: "Overview", icon: LayoutDashboard },
  { href: "/syllabus", label: "My Syllabus", icon: BookOpen },
  { href: "/planner", label: "Today's Plan", icon: CalendarClock },
  { href: "/revisions", label: "Revision Center", icon: RefreshCw },
  { href: "/practice", label: "Practice Arena", icon: CheckSquare },
  { href: "/mock-tests", label: "Mock Tests", icon: Target },
  { href: "/answer-writing", label: "Answer Writing", icon: PenTool },
  { href: "/analytics", label: "Analytics", icon: BarChart3 },
  { href: "/assistant", label: "AI Assistant", icon: Bot },
  { href: "/notes", label: "Notes", icon: FileText },
  { href: "/settings", label: "Settings", icon: Settings },
];

export function AppShell({
  title,
  breadcrumbs,
  children,
  onTimerStop,
}: {
  title: string;
  breadcrumbs?: { label: string; href?: string }[];
  children: React.ReactNode;
  onTimerStop?: () => void;
}) {
  const { profile, loading, theme, setTheme, logout } = useAuth();
  const pathname = usePathname();
  const router = useRouter();
  const [mobileOpen, setMobileOpen] = useState(false);
  const [notifOpen, setNotifOpen] = useState(false);
  const [notifications, setNotifications] = useState<NotificationItem[]>([]);

  useEffect(() => {
    if (!loading && !profile) {
      router.replace("/login");
    }
  }, [loading, profile, router]);

  useEffect(() => {
    if (!profile) return;
    apiFetch<NotificationItem[]>("/api/v1/notifications")
      .then((res) => setNotifications(res || []))
      .catch(() => {});
  }, [profile, pathname]);

  const unreadCount = notifications.filter((n) => !n.is_read).length;

  const markRead = async (id: string) => {
    try {
      await apiFetch(`/api/v1/notifications/${id}/read`, { method: "PATCH" });
      setNotifications((prev) =>
        prev.map((n) => (n.id === id ? { ...n, is_read: true } : n))
      );
    } catch {
      // ignore
    }
  };

  if (loading || !profile) {
    return (
      <div className="min-h-screen flex items-center justify-center bg-[var(--background)]">
        <LoadingState label="Loading SyllabusOS workspace..." />
      </div>
    );
  }

  const sidebarContent = (
    <div className="flex h-full flex-col justify-between">
      <div>
        <div className="flex items-center justify-between border-b px-4 py-3.5">
          <Link href="/dashboard" className="flex items-center gap-2">
            <div className="flex h-7 w-7 items-center justify-center rounded-md bg-emerald-600 text-xs font-bold text-white">
              S
            </div>
            <div>
              <span className="text-sm font-bold tracking-tight">SyllabusOS</span>
              <span className="ml-1.5 rounded bg-emerald-500/15 px-1.5 py-0.5 text-[10px] font-medium text-emerald-400">
                UPSC
              </span>
            </div>
          </Link>
          <button
            className="lg:hidden rounded p-1 text-[var(--muted)]"
            onClick={() => setMobileOpen(false)}
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        <nav className="space-y-0.5 p-2.5">
          {NAV_ITEMS.map((item) => {
            const Icon = item.icon;
            const active =
              pathname === item.href ||
              (item.href !== "/dashboard" && pathname.startsWith(item.href));
            return (
              <Link
                key={item.href}
                href={item.href}
                onClick={() => setMobileOpen(false)}
                className={`flex items-center gap-2.5 rounded-md px-3 py-2 text-sm transition-colors ${
                  active
                    ? "bg-emerald-500/15 text-emerald-400 font-medium"
                    : "text-[var(--muted)] hover:bg-[var(--surface-2)] hover:text-[var(--foreground)]"
                }`}
              >
                <Icon className="h-4 w-4 shrink-0" />
                <span>{item.label}</span>
              </Link>
            );
          })}
          {profile.user.role === "admin" && (
            <Link
              href="/admin"
              onClick={() => setMobileOpen(false)}
              className={`flex items-center gap-2.5 rounded-md px-3 py-2 text-sm transition-colors ${
                pathname.startsWith("/admin")
                  ? "bg-emerald-500/15 text-emerald-400 font-medium"
                  : "text-[var(--muted)] hover:bg-[var(--surface-2)] hover:text-[var(--foreground)]"
              }`}
            >
              <Shield className="h-4 w-4 shrink-0" />
              <span>Admin Studio</span>
            </Link>
          )}
        </nav>
      </div>

      <div className="border-t p-3 space-y-2">
        <div className="flex items-center justify-between rounded-md bg-[var(--surface-2)] px-3 py-2">
          <div className="min-w-0">
            <p className="truncate text-xs font-medium">{profile.user.full_name}</p>
            <p className="truncate text-[11px] text-[var(--muted)]">
              {profile.current_goal?.target_attempt || "Configure Goal"}
            </p>
          </div>
          <div className="flex items-center gap-1 text-xs font-semibold text-amber-400">
            <Flame className="h-3.5 w-3.5" />
            <span>{profile.streak?.current_streak ?? 0}</span>
          </div>
        </div>
        <button
          onClick={logout}
          className="flex w-full items-center gap-2 rounded-md px-3 py-1.5 text-xs text-[var(--muted)] hover:bg-[var(--surface-2)] hover:text-red-400 cursor-pointer"
        >
          <LogOut className="h-3.5 w-3.5" />
          <span>Sign Out</span>
        </button>
      </div>
    </div>
  );

  return (
    <div className="flex min-h-screen bg-[var(--background)] text-[var(--foreground)]">
      {/* Desktop Sidebar */}
      <aside className="hidden lg:block w-60 shrink-0 border-r bg-[var(--surface)] sticky top-0 h-screen">
        {sidebarContent}
      </aside>

      {/* Mobile Drawer */}
      {mobileOpen && (
        <div className="fixed inset-0 z-50 flex lg:hidden">
          <div
            className="fixed inset-0 bg-black/60"
            onClick={() => setMobileOpen(false)}
          />
          <aside className="relative z-10 w-64 border-r bg-[var(--surface)] h-full">
            {sidebarContent}
          </aside>
        </div>
      )}

      {/* Main Content */}
      <div className="flex min-w-0 flex-1 flex-col">
        <header className="sticky top-0 z-30 flex flex-wrap items-center justify-between gap-3 border-b bg-[var(--surface)]/95 px-4 py-2.5 backdrop-blur">
          <div className="flex items-center gap-3 min-w-0">
            <button
              className="lg:hidden rounded-md border p-1.5 text-[var(--muted)]"
              onClick={() => setMobileOpen(true)}
              aria-label="Open navigation"
            >
              <Menu className="h-4 w-4" />
            </button>
            <div className="min-w-0">
              {breadcrumbs && breadcrumbs.length > 0 && (
                <div className="flex items-center gap-1 text-[11px] text-[var(--muted)]">
                  {breadcrumbs.map((b, i) => (
                    <React.Fragment key={i}>
                      {i > 0 && <ChevronRight className="h-3 w-3" />}
                      {b.href ? (
                        <Link href={b.href} className="hover:text-[var(--foreground)]">
                          {b.label}
                        </Link>
                      ) : (
                        <span>{b.label}</span>
                      )}
                    </React.Fragment>
                  ))}
                </div>
              )}
              <h1 className="truncate text-base font-semibold">{title}</h1>
            </div>
          </div>

          <div className="flex items-center gap-2.5">
            <StudyTimerWidget onSessionStopped={onTimerStop} />

            <button
              type="button"
              onClick={() => setTheme(theme === "dark" ? "light" : "dark")}
              className="rounded-md border bg-[var(--surface-2)] p-1.5 text-[var(--muted)] hover:text-[var(--foreground)] cursor-pointer"
              title="Toggle light/dark theme"
            >
              {theme === "dark" ? (
                <Sun className="h-4 w-4" />
              ) : (
                <Moon className="h-4 w-4" />
              )}
            </button>

            <div className="relative">
              <button
                type="button"
                onClick={() => setNotifOpen((o) => !o)}
                className="relative rounded-md border bg-[var(--surface-2)] p-1.5 text-[var(--muted)] hover:text-[var(--foreground)] cursor-pointer"
                title="Notifications"
              >
                <Bell className="h-4 w-4" />
                {unreadCount > 0 && (
                  <span className="absolute -right-1 -top-1 flex h-4 w-4 items-center justify-center rounded-full bg-red-500 text-[10px] font-bold text-white">
                    {unreadCount}
                  </span>
                )}
              </button>

              {notifOpen && (
                <div className="absolute right-0 mt-2 w-80 rounded-lg border bg-[var(--surface)] p-3 shadow-xl z-50">
                  <div className="mb-2 flex items-center justify-between">
                    <span className="text-xs font-semibold">Notifications</span>
                    <button
                      onClick={async () => {
                        await apiFetch("/api/v1/notifications/read-all", {
                          method: "POST",
                        });
                        setNotifications((p) =>
                          p.map((n) => ({ ...n, is_read: true }))
                        );
                      }}
                      className="text-[11px] text-emerald-400 hover:underline cursor-pointer"
                    >
                      Mark all read
                    </button>
                  </div>
                  <div className="max-h-72 space-y-2 overflow-y-auto">
                    {notifications.length === 0 ? (
                      <p className="py-4 text-center text-xs text-[var(--muted)]">
                        No notifications yet.
                      </p>
                    ) : (
                      notifications.map((n) => (
                        <div
                          key={n.id}
                          onClick={() => {
                            markRead(n.id);
                            setNotifOpen(false);
                            if (n.link_url) router.push(n.link_url);
                          }}
                          className={`rounded-md border p-2 text-xs cursor-pointer transition-colors ${
                            n.is_read
                              ? "bg-[var(--surface)] opacity-70"
                              : "bg-[var(--surface-2)] border-emerald-500/30"
                          }`}
                        >
                          <p className="font-medium">{n.title}</p>
                          <p className="mt-0.5 text-[11px] text-[var(--muted)]">
                            {n.message}
                          </p>
                        </div>
                      ))
                    )}
                  </div>
                </div>
              )}
            </div>
          </div>
        </header>

        <main className="mx-auto w-full max-w-7xl flex-1 p-4 md:p-6">
          {children}
        </main>
      </div>
    </div>
  );
}
