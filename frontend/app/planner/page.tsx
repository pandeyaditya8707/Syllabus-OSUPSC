"use client";

import React, { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import {
  AlertTriangle,
  Bot,
  CalendarClock,
  Check,
  History,
  Plus,
  RefreshCw,
  SkipForward,
  X,
} from "lucide-react";
import { AppShell } from "@/components/layout/AppShell";
import {
  Badge,
  Button,
  Card,
  EmptyState,
  ErrorBanner,
  Input,
  LoadingState,
} from "@/components/ui/primitives";
import { apiFetch } from "@/lib/api";
import { parseJSONSafe, todayISO } from "@/lib/utils";
import type { PlanTask, PlanVersion, PlanView } from "@/types";

interface PlanHistoryRes {
  plans: { id: string; title: string; current_version: number; status: string }[];
  versions: PlanVersion[];
  changes: {
    id: string;
    from_version: number;
    to_version: number;
    change_type: string;
    old_date: string;
    new_date: string;
    explanation: string;
  }[];
}

export default function PlannerPage() {
  const [plan, setPlan] = useState<PlanView | null>(null);
  const [history, setHistory] = useState<PlanHistoryRes | null>(null);
  const [viewMode, setViewMode] = useState<"daily" | "weekly" | "monthly" | "history">("weekly");
  const [selectedDate, setSelectedDate] = useState("");
  const [useAI, setUseAI] = useState(true);
  const [replanReason, setReplanReason] = useState("");
  const [newTaskTitle, setNewTaskTitle] = useState("");
  const [newTaskDate, setNewTaskDate] = useState("");
  const [newTaskMins, setNewTaskMins] = useState(60);

  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  const loadPlan = useCallback(async () => {
    try {
      const [pl, hist] = await Promise.all([
        apiFetch<PlanView>("/api/v1/plans/current").catch(() => null),
        apiFetch<PlanHistoryRes>("/api/v1/plans/history").catch(() => null),
      ]);
      setError("");
      const t = todayISO();
      setSelectedDate((prev) => prev || t);
      setNewTaskDate((prev) => prev || t);
      setPlan(pl);
      setHistory(hist);
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : "Failed to load study plan");
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void Promise.resolve().then(loadPlan);
  }, [loadPlan]);

  const generateInitial = async () => {
    setBusy(true);
    setError("");
    try {
      const res = await apiFetch<PlanView>("/api/v1/plans/generate", {
        method: "POST",
        body: JSON.stringify({ horizon_days: 30, auto_approve: true }),
      });
      setPlan(res);
      await loadPlan();
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : "Failed to generate plan");
    } finally {
      setBusy(false);
    }
  };

  const triggerReplan = async () => {
    setBusy(true);
    setError("");
    try {
      const res = await apiFetch<PlanView>("/api/v1/plans/replan", {
        method: "POST",
        body: JSON.stringify({
          reason: replanReason || "Missed-day & priority rebalancing",
          use_ai: useAI,
          auto_approve: false,
          horizon_days: 30,
        }),
      });
      setPlan(res);
      setReplanReason("");
      await loadPlan();
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : "Replan failed");
    } finally {
      setBusy(false);
    }
  };

  const reviewProposed = async (approve: boolean) => {
    if (!plan || !plan.proposed_version) return;
    setBusy(true);
    try {
      await apiFetch(`/api/v1/plans/${plan.plan.id}/approve`, {
        method: "POST",
        body: JSON.stringify({
          approve,
          version_number: plan.proposed_version.version_number,
        }),
      });
      await loadPlan();
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : "Failed to update version");
    } finally {
      setBusy(false);
    }
  };

  const updateTask = async (taskId: string, body: Record<string, unknown>) => {
    try {
      await apiFetch(`/api/v1/plan-tasks/${taskId}`, {
        method: "PATCH",
        body: JSON.stringify(body),
      });
      await loadPlan();
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : "Failed to update task");
    }
  };

  const addPersonalTask = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!newTaskTitle.trim()) return;
    await apiFetch("/api/v1/plan-tasks", {
      method: "POST",
      body: JSON.stringify({
        title: newTaskTitle.trim(),
        scheduled_date: newTaskDate,
        estimated_minutes: Number(newTaskMins) || 60,
        activity_type: "personal",
        priority: 3,
      }),
    });
    setNewTaskTitle("");
    await loadPlan();
  };

  const filteredTasks = (): PlanTask[] => {
    if (!plan) return [];
    if (!selectedDate) return plan.tasks;
    const base = new Date(selectedDate);
    if (viewMode === "daily") {
      return plan.tasks.filter(
        (t) => t.scheduled_date === selectedDate || t.status === "overdue"
      );
    }
    if (viewMode === "weekly") {
      const end = new Date(base);
      end.setDate(end.getDate() + 6);
      const endStr = end.toISOString().slice(0, 10);
      return plan.tasks.filter(
        (t) =>
          (t.scheduled_date >= selectedDate && t.scheduled_date <= endStr) ||
          t.status === "overdue"
      );
    }
    return plan.tasks;
  };

  const proposedTasks = plan?.proposed_version
    ? parseJSONSafe<PlanTask[]>(plan.proposed_version.snapshot_json, [])
    : [];
  const proposedAI = plan?.proposed_version
    ? parseJSONSafe<{ summary?: string; tradeoffs?: string[] }>(
        plan.proposed_version.ai_recommendation_json,
        {}
      )
    : {};

  return (
    <AppShell
      title="Adaptive Study Planner"
      breadcrumbs={[{ label: "Overview", href: "/dashboard" }, { label: "Today's Plan" }]}
    >
      {loading ? (
        <LoadingState label="Loading adaptive study plan..." />
      ) : error ? (
        <ErrorBanner message={error} onRetry={loadPlan} />
      ) : !plan ? (
        <EmptyState
          title="No active study plan"
          description="Generate an adaptive UPSC study plan from your exam goal and daily available hours."
          action={
            <Button onClick={generateInitial} disabled={busy}>
              <CalendarClock className="h-4 w-4" />
              {busy ? "Generating..." : "Generate Initial Plan"}
            </Button>
          }
        />
      ) : (
        <div className="space-y-6">
          {/* Header & Replan Bar */}
          <Card className="space-y-4">
            <div className="flex flex-wrap items-center justify-between gap-3">
              <div>
                <div className="flex items-center gap-2">
                  <h2 className="text-base font-semibold">{plan.plan.title}</h2>
                  <Badge tone="green">v{plan.plan.current_version}</Badge>
                  <Badge tone={plan.missed_tasks_count > 0 ? "amber" : "green"}>
                    Health {plan.health_score}/100
                  </Badge>
                </div>
                <p className="mt-0.5 text-xs text-[var(--muted)]">
                  {plan.feasibility_note}
                </p>
              </div>
              <div className="flex flex-wrap items-center gap-2">
                <Button size="sm" variant="secondary" onClick={generateInitial} disabled={busy}>
                  Regenerate Fresh
                </Button>
              </div>
            </div>

            <div className="flex flex-wrap items-center gap-2 border-t pt-3">
              <Input
                placeholder="Reason for replan (e.g., Missed 3 days due to illness)"
                value={replanReason}
                onChange={(e) => setReplanReason(e.target.value)}
                className="flex-1 min-w-[220px]"
              />
              <label className="flex items-center gap-1.5 text-xs text-[var(--muted)] cursor-pointer">
                <input
                  type="checkbox"
                  checked={useAI}
                  onChange={(e) => setUseAI(e.target.checked)}
                  className="accent-emerald-500"
                />
                <Bot className="h-3.5 w-3.5 text-emerald-400" />
                Use Ollama Advice
              </label>
              <Button size="sm" variant="amber" onClick={triggerReplan} disabled={busy}>
                <RefreshCw className="h-3.5 w-3.5" />
                {busy ? "Replanning..." : "Adaptive Replan"}
              </Button>
            </div>
          </Card>

          {/* Proposed Plan Version Review */}
          {plan.proposed_version && (
            <Card className="border-amber-500/40 bg-amber-500/5 space-y-3">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="flex items-center gap-2">
                  <AlertTriangle className="h-4 w-4 text-amber-400" />
                  <h3 className="text-sm font-semibold">
                    Proposed Revised Plan v{plan.proposed_version.version_number}
                  </h3>
                  {plan.proposed_version.ai_used && (
                    <Badge tone="blue">Ollama Assisted</Badge>
                  )}
                </div>
                <div className="flex items-center gap-2">
                  <Button size="sm" onClick={() => reviewProposed(true)} disabled={busy}>
                    <Check className="h-3.5 w-3.5" />
                    Approve Revised Plan
                  </Button>
                  <Button
                    size="sm"
                    variant="danger"
                    onClick={() => reviewProposed(false)}
                    disabled={busy}
                  >
                    <X className="h-3.5 w-3.5" />
                    Reject
                  </Button>
                </div>
              </div>
              <p className="text-xs text-[var(--muted)]">
                Reason: {plan.proposed_version.reason}
              </p>
              {proposedAI.summary && (
                <div className="rounded border bg-[var(--surface)] p-2.5 text-xs space-y-1">
                  <p className="font-medium text-emerald-400">Scheduling Explanation</p>
                  <p className="text-[var(--muted)]">{proposedAI.summary}</p>
                </div>
              )}
              <div className="max-h-52 overflow-y-auto space-y-1.5">
                {proposedTasks.slice(0, 12).map((pt) => (
                  <div
                    key={pt.id}
                    className="flex items-center justify-between rounded border bg-[var(--surface)] px-2.5 py-1.5 text-xs"
                  >
                    <span>{pt.title}</span>
                    <span className="font-mono text-[11px] text-[var(--muted)]">
                      {pt.scheduled_date} · {pt.estimated_minutes}m
                    </span>
                  </div>
                ))}
              </div>
            </Card>
          )}

          {/* View Tabs + Date Picker */}
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="flex items-center gap-1.5 rounded-md border bg-[var(--surface)] p-1">
              {(["daily", "weekly", "monthly", "history"] as const).map((m) => (
                <button
                  key={m}
                  type="button"
                  onClick={() => setViewMode(m)}
                  className={`rounded px-3 py-1 text-xs font-medium capitalize cursor-pointer ${
                    viewMode === m
                      ? "bg-emerald-600 text-white"
                      : "text-[var(--muted)] hover:text-[var(--foreground)]"
                  }`}
                >
                  {m === "history" ? "Version History" : `${m} View`}
                </button>
              ))}
            </div>
            {viewMode !== "history" && (
              <Input
                type="date"
                value={selectedDate}
                onChange={(e) => setSelectedDate(e.target.value)}
                className="w-44"
              />
            )}
          </div>

          {viewMode === "history" ? (
            <div className="space-y-4">
              <Card className="space-y-3">
                <div className="flex items-center gap-2">
                  <History className="h-4 w-4 text-emerald-400" />
                  <h3 className="text-sm font-semibold">Plan Versions</h3>
                </div>
                {history?.versions.map((v) => (
                  <div
                    key={v.id}
                    className="flex flex-wrap items-center justify-between gap-2 rounded border bg-[var(--surface-2)] p-3 text-xs"
                  >
                    <div>
                      <p className="font-semibold">
                        Version {v.version_number} — {v.reason}
                      </p>
                      <p className="text-[11px] text-[var(--muted)]">
                        Created: {v.created_at.slice(0, 19).replace("T", " ")}
                      </p>
                    </div>
                    <Badge
                      tone={
                        v.status === "approved"
                          ? "green"
                          : v.status === "rejected"
                          ? "red"
                          : "amber"
                      }
                    >
                      {v.status}
                    </Badge>
                  </div>
                ))}
              </Card>
              <Card className="space-y-2">
                <h3 className="text-sm font-semibold">Change Audit Trail</h3>
                {history?.changes.length === 0 ? (
                  <p className="text-xs text-[var(--muted)]">No replan diffs recorded yet.</p>
                ) : (
                  history?.changes.map((c) => (
                    <div
                      key={c.id}
                      className="rounded border bg-[var(--surface-2)] p-2.5 text-xs"
                    >
                      <Badge tone="blue">
                        v{c.from_version} → v{c.to_version} ({c.change_type})
                      </Badge>
                      <p className="mt-1 text-[var(--muted)]">{c.explanation}</p>
                    </div>
                  ))
                )}
              </Card>
            </div>
          ) : (
            <div className="space-y-4">
              <Card className="space-y-2">
                {filteredTasks().length === 0 ? (
                  <EmptyState
                    title="No tasks in this date range"
                    description="Switch to Monthly View or add a personal study task below."
                  />
                ) : (
                  filteredTasks().map((t) => (
                    <div
                      key={t.id}
                      className="flex flex-wrap items-center justify-between gap-3 rounded-md border bg-[var(--surface-2)] p-3"
                    >
                      <div className="min-w-0 flex-1">
                        <div className="flex flex-wrap items-center gap-2">
                          <span
                            className={`text-sm font-medium ${
                              t.status === "completed"
                                ? "line-through text-[var(--muted)]"
                                : ""
                            }`}
                          >
                            {t.title}
                          </span>
                          <Badge
                            tone={
                              t.status === "completed"
                                ? "green"
                                : t.status === "overdue"
                                ? "red"
                                : "amber"
                            }
                          >
                            {t.status}
                          </Badge>
                          <Badge tone="neutral">{t.activity_type}</Badge>
                        </div>
                        <p className="mt-0.5 text-xs text-[var(--muted)]">
                          {t.scheduled_date} · {t.estimated_minutes} mins · Priority P
                          {t.priority}
                          {t.subject_name ? ` · ${t.subject_name}` : ""}
                        </p>
                      </div>
                      <div className="flex items-center gap-1.5">
                        {t.chapter_slug && (
                          <Link href={`/chapters/${t.chapter_slug}`}>
                            <Button size="sm" variant="ghost">
                              Open Chapter
                            </Button>
                          </Link>
                        )}
                        {t.status !== "completed" && (
                          <>
                            <Button
                              size="sm"
                              onClick={() => updateTask(t.id, { status: "completed" })}
                            >
                              <Check className="h-3.5 w-3.5" />
                              Complete
                            </Button>
                            <Button
                              size="sm"
                              variant="secondary"
                              onClick={() => updateTask(t.id, { status: "skipped" })}
                            >
                              <SkipForward className="h-3.5 w-3.5" />
                            </Button>
                          </>
                        )}
                      </div>
                    </div>
                  ))
                )}
              </Card>

              <Card>
                <form
                  onSubmit={addPersonalTask}
                  className="flex flex-wrap items-center gap-2"
                >
                  <Input
                    placeholder="Add custom task to plan..."
                    value={newTaskTitle}
                    onChange={(e) => setNewTaskTitle(e.target.value)}
                    className="flex-1 min-w-[200px]"
                  />
                  <Input
                    type="date"
                    value={newTaskDate}
                    onChange={(e) => setNewTaskDate(e.target.value)}
                    className="w-40"
                  />
                  <Input
                    type="number"
                    min={15}
                    max={300}
                    value={newTaskMins}
                    onChange={(e) => setNewTaskMins(Number(e.target.value))}
                    className="w-24"
                  />
                  <Button type="submit" size="sm">
                    <Plus className="h-3.5 w-3.5" />
                    Add Task
                  </Button>
                </form>
              </Card>
            </div>
          )}
        </div>
      )}
    </AppShell>
  );
}
