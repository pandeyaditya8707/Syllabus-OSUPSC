"use client";

import React, { useCallback, useEffect, useState } from "react";
import {
  Activity,
  Loader2,
  RefreshCw,
  Search,
  Upload,
  Users,
} from "lucide-react";
import { AppShell } from "@/components/layout/AppShell";
import { useAuth } from "@/components/providers/AuthProvider";
import {
  Badge,
  Button,
  Card,
  ErrorBanner,
  Input,
  LoadingState,
  Select,
  Textarea,
} from "@/components/ui/primitives";
import { apiFetch, fetchAdminActivity, fetchAdminUsers } from "@/lib/api";
import type { AdminAuditLogEntry, AdminUserSummary } from "@/types";

const SAMPLE_JSON = `[
  {
    "topic_code": "POL_FR",
    "question_type": "single_choice",
    "prompt": "Which Constitutional Amendment Act inserted Article 21A (Right to Education)?",
    "options": ["42nd Amendment", "44th Amendment", "86th Amendment", "97th Amendment"],
    "correct_indices": [2],
    "explanation": "The 86th Constitutional Amendment Act, 2002 inserted Article 21A.",
    "difficulty": "easy",
    "exam_stage": "prelims",
    "is_pyq": false,
    "source_reference": "Admin Import"
  }
]`;

function formatTimestamp(iso?: string): string {
  if (!iso) return "—";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toISOString().slice(0, 19).replace("T", " ") + " UTC";
}

function actionBadgeTone(
  action: string
): "green" | "blue" | "amber" | "red" | "neutral" {
  if (action === "user_registered") return "blue";
  if (action === "user_login") return "green";
  if (action === "user_logout") return "amber";
  return "neutral";
}

export default function AdminPage() {
  const { profile } = useAuth();
  const isAdmin = profile?.user.role === "admin";

  const [jsonInput, setJsonInput] = useState(SAMPLE_JSON);
  const [status, setStatus] = useState("");
  const [error, setError] = useState("");
  const [importing, setImporting] = useState(false);

  const [users, setUsers] = useState<AdminUserSummary[]>([]);
  const [usersTotal, setUsersTotal] = useState(0);
  const [userSearch, setUserSearch] = useState("");
  const [usersLoading, setUsersLoading] = useState(false);
  const [usersError, setUsersError] = useState("");

  const [logs, setLogs] = useState<AdminAuditLogEntry[]>([]);
  const [logsTotal, setLogsTotal] = useState(0);
  const [actionFilter, setActionFilter] = useState("");
  const [selectedUserId, setSelectedUserId] = useState("");
  const [logsLoading, setLogsLoading] = useState(false);
  const [logsError, setLogsError] = useState("");

  const loadUsers = useCallback(
    async (searchTerm: string) => {
      if (!isAdmin) return;
      setUsersLoading(true);
      setUsersError("");
      try {
        const res = await fetchAdminUsers({
          search: searchTerm.trim() || undefined,
          limit: 50,
          offset: 0,
        });
        setUsers(res.users || []);
        setUsersTotal(res.total ?? 0);
      } catch (err: unknown) {
        setUsersError(
          err instanceof Error ? err.message : "Failed to load admin user list"
        );
      } finally {
        setUsersLoading(false);
      }
    },
    [isAdmin]
  );

  const loadActivity = useCallback(
    async (userId: string, action: string) => {
      if (!isAdmin) return;
      setLogsLoading(true);
      setLogsError("");
      try {
        const res = await fetchAdminActivity({
          user_id: userId || undefined,
          action: action || undefined,
          limit: 50,
          offset: 0,
        });
        setLogs(res.logs || []);
        setLogsTotal(res.total ?? 0);
      } catch (err: unknown) {
        setLogsError(
          err instanceof Error ? err.message : "Failed to load activity audit logs"
        );
      } finally {
        setLogsLoading(false);
      }
    },
    [isAdmin]
  );

  useEffect(() => {
    if (!isAdmin) return;
    void Promise.resolve().then(() => loadUsers(""));
  }, [isAdmin, loadUsers]);

  useEffect(() => {
    if (!isAdmin) return;
    void Promise.resolve().then(() => loadActivity(selectedUserId, actionFilter));
  }, [isAdmin, selectedUserId, actionFilter, loadActivity]);

  if (!isAdmin) {
    return (
      <AppShell title="Admin Content Studio">
        <ErrorBanner message="Administrator role is required to access content management tools." />
      </AppShell>
    );
  }

  const importQuestions = async () => {
    if (importing) return;
    setError("");
    setStatus("");
    setImporting(true);
    try {
      const parsed = JSON.parse(jsonInput);
      const res = await apiFetch<{ imported: number }>(
        "/api/v1/admin/import/questions/json",
        {
          method: "POST",
          body: JSON.stringify(parsed),
        }
      );
      setStatus(`Successfully imported ${res.imported} question(s).`);
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : "Failed to import questions");
    } finally {
      setImporting(false);
    }
  };

  return (
    <AppShell
      title="Admin Content Studio"
      breadcrumbs={[{ label: "Overview", href: "/dashboard" }, { label: "Admin Studio" }]}
    >
      <div className="space-y-6">
        <div className="space-y-4 max-w-3xl">
          {error && <ErrorBanner message={error} />}
          {status && (
            <div className="rounded border border-emerald-500/30 bg-emerald-500/10 p-3 text-xs text-emerald-400">
              {status}
            </div>
          )}
          <Card className="space-y-3">
            <h2 className="text-sm font-semibold">Bulk Import Questions (JSON)</h2>
            <Textarea
              rows={12}
              className="font-mono text-xs"
              value={jsonInput}
              onChange={(e) => setJsonInput(e.target.value)}
            />
            <Button onClick={importQuestions} disabled={importing}>
              {importing ? (
                <Loader2 className="h-3.5 w-3.5 animate-spin" />
              ) : (
                <Upload className="h-3.5 w-3.5" />
              )}
              {importing ? "Importing..." : "Import Questions"}
            </Button>
          </Card>
        </div>

        {/* User Login & Activity Audit */}
        <section className="space-y-4">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div>
              <h2 className="text-base font-semibold">User Login &amp; Activity Audit</h2>
              <p className="text-xs text-[var(--muted)]">
                Track registered users, login/logout timestamps, login counts, and recent
                authentication audit events.
              </p>
            </div>
            <Button
              size="sm"
              variant="secondary"
              onClick={() => {
                void loadUsers(userSearch);
                void loadActivity(selectedUserId, actionFilter);
              }}
              disabled={usersLoading || logsLoading}
            >
              <RefreshCw
                className={`h-3.5 w-3.5 ${
                  usersLoading || logsLoading ? "animate-spin" : ""
                }`}
              />
              Refresh Audit
            </Button>
          </div>

          <div className="grid gap-6 xl:grid-cols-2">
            {/* Users Table */}
            <Card className="space-y-3">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="flex items-center gap-2">
                  <Users className="h-4 w-4 text-emerald-400" />
                  <h3 className="text-sm font-semibold">User Sessions &amp; Logins</h3>
                  <Badge tone="neutral">{usersTotal} total</Badge>
                </div>
                <form
                  onSubmit={(e) => {
                    e.preventDefault();
                    void loadUsers(userSearch);
                  }}
                  className="flex items-center gap-1.5"
                >
                  <Input
                    value={userSearch}
                    onChange={(e) => setUserSearch(e.target.value)}
                    placeholder="Search email or name..."
                    className="w-48 py-1 text-xs"
                  />
                  <Button type="submit" size="sm" variant="secondary" disabled={usersLoading}>
                    <Search className="h-3.5 w-3.5" />
                  </Button>
                </form>
              </div>

              {usersError && (
                <ErrorBanner
                  message={usersError}
                  onRetry={() => void loadUsers(userSearch)}
                />
              )}

              {usersLoading ? (
                <LoadingState label="Loading users..." />
              ) : users.length === 0 ? (
                <p className="py-6 text-center text-xs text-[var(--muted)]">
                  No matching users found.
                </p>
              ) : (
                <div className="overflow-x-auto">
                  <table className="w-full text-left text-xs">
                    <thead>
                      <tr className="border-b text-[11px] text-[var(--muted)]">
                        <th className="py-2 pr-3 font-medium">User</th>
                        <th className="py-2 pr-3 font-medium">Role</th>
                        <th className="py-2 pr-3 font-medium text-right">Logins</th>
                        <th className="py-2 pr-3 font-medium">Last Login</th>
                        <th className="py-2 pr-3 font-medium">Last Logout</th>
                        <th className="py-2 font-medium text-right">Logs</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y">
                      {users.map((u) => {
                        const isSelected = selectedUserId === u.id;
                        return (
                          <tr
                            key={u.id}
                            className={
                              isSelected ? "bg-emerald-500/10" : "hover:bg-[var(--surface-2)]"
                            }
                          >
                            <td className="py-2 pr-3">
                              <div className="font-medium">{u.full_name}</div>
                              <div className="text-[11px] text-[var(--muted)]">{u.email}</div>
                            </td>
                            <td className="py-2 pr-3">
                              <div className="flex flex-wrap gap-1">
                                <Badge tone={u.role === "admin" ? "blue" : "neutral"}>
                                  {u.role}
                                </Badge>
                                {!u.is_active && <Badge tone="red">inactive</Badge>}
                              </div>
                            </td>
                            <td className="py-2 pr-3 text-right font-mono">
                              {u.login_count}
                            </td>
                            <td className="py-2 pr-3 whitespace-nowrap text-[11px] text-[var(--muted)]">
                              {formatTimestamp(u.last_login_at)}
                            </td>
                            <td className="py-2 pr-3 whitespace-nowrap text-[11px] text-[var(--muted)]">
                              {formatTimestamp(u.last_logout_at)}
                            </td>
                            <td className="py-2 text-right">
                              <Button
                                size="sm"
                                variant={isSelected ? "primary" : "ghost"}
                                onClick={() =>
                                  setSelectedUserId((prev) => (prev === u.id ? "" : u.id))
                                }
                              >
                                {isSelected ? "Filtered" : "Filter"}
                              </Button>
                            </td>
                          </tr>
                        );
                      })}
                    </tbody>
                  </table>
                </div>
              )}
            </Card>

            {/* Activity Feed */}
            <Card className="space-y-3">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="flex items-center gap-2">
                  <Activity className="h-4 w-4 text-emerald-400" />
                  <h3 className="text-sm font-semibold">Activity Audit Stream</h3>
                  <Badge tone="neutral">{logsTotal} events</Badge>
                </div>
                <div className="flex flex-wrap items-center gap-2">
                  {selectedUserId && (
                    <Button
                      size="sm"
                      variant="secondary"
                      onClick={() => setSelectedUserId("")}
                    >
                      Clear User Filter
                    </Button>
                  )}
                  <Select
                    value={actionFilter}
                    onChange={(e) => setActionFilter(e.target.value)}
                    className="w-40 py-1 text-xs"
                  >
                    <option value="">All Actions</option>
                    <option value="user_registered">user_registered</option>
                    <option value="user_login">user_login</option>
                    <option value="user_logout">user_logout</option>
                  </Select>
                </div>
              </div>

              {logsError && (
                <ErrorBanner
                  message={logsError}
                  onRetry={() => void loadActivity(selectedUserId, actionFilter)}
                />
              )}

              {logsLoading ? (
                <LoadingState label="Loading activity logs..." />
              ) : logs.length === 0 ? (
                <p className="py-6 text-center text-xs text-[var(--muted)]">
                  No activity events match the current filter.
                </p>
              ) : (
                <div className="space-y-2 max-h-[460px] overflow-y-auto pr-1">
                  {logs.map((entry) => (
                    <div
                      key={entry.id}
                      className="rounded-md border bg-[var(--surface-2)] p-2.5 text-xs space-y-1"
                    >
                      <div className="flex flex-wrap items-center justify-between gap-2">
                        <div className="flex items-center gap-2">
                          <Badge tone={actionBadgeTone(entry.action)}>
                            {entry.action}
                          </Badge>
                          <span className="font-medium">
                            {entry.user_name || entry.user_email || entry.user_id || "System"}
                          </span>
                        </div>
                        <span className="text-[11px] text-[var(--muted)]">
                          {formatTimestamp(entry.created_at)}
                        </span>
                      </div>
                      <div className="flex flex-wrap items-center justify-between gap-2 text-[11px] text-[var(--muted)]">
                        <span>
                          {entry.user_email ? `${entry.user_email} · ` : ""}
                          {entry.entity_type}
                          {entry.entity_id ? ` (${entry.entity_id.slice(0, 8)}…)` : ""}
                        </span>
                        <span className="font-mono">
                          {entry.ip_address ? `IP: ${entry.ip_address}` : ""}
                        </span>
                      </div>
                      {entry.metadata_json && entry.metadata_json !== "{}" && (
                        <p className="font-mono text-[11px] text-[var(--muted)] break-all">
                          {entry.metadata_json}
                        </p>
                      )}
                    </div>
                  ))}
                </div>
              )}
            </Card>
          </div>
        </section>
      </div>
    </AppShell>
  );
}
