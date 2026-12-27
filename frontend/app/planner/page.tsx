"use client";

import React, { useCallback, useEffect, useMemo, useState } from "react";
import Link from "next/link";
import {
  AlertTriangle,
  Bot,
  CalendarClock,
  Check,
  History,
  Layers,
  Plus,
  RefreshCw,
  SkipForward,
  Sparkles,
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
  Select,
  Textarea,
} from "@/components/ui/primitives";
import { apiFetch } from "@/lib/api";
import { formatMinutes, parseJSONSafe, todayISO } from "@/lib/utils";
import type { PlanTask, PlanVersion, PlanView, SubjectNode } from "@/types";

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

interface ParsedPlanMeta {
  summary?: string;
  tradeoffs?: string[];
  suggested_strategy?: string;
  fallback_reason?: string;
  priority_subject_ids?: string[];
  all_subjects_daily?: boolean;
}

function addDaysISO(isoDate: string, days: number): string {
  const [y, m, d] = isoDate.split("-").map(Number);
  const dt = new Date(Date.UTC(y, (m || 1) - 1, d || 1));
  dt.setUTCDate(dt.getUTCDate() + days);
  return dt.toISOString().slice(0, 10);
}

function formatDateHeading(isoDate: string): string {
  if (!isoDate || isoDate.length < 10) return isoDate;
  const [y, m, d] = isoDate.slice(0, 10).split("-").map(Number);
  const dt = new Date(Date.UTC(y, (m || 1) - 1, d || 1));
  return dt.toLocaleDateString("en-IN", {
    weekday: "short",
    day: "numeric",
    month: "short",
    year: "numeric",
    timeZone: "UTC",
  });
}

function groupByDate(tasks: PlanTask[]): [string, PlanTask[]][] {
  const map = new Map<string, PlanTask[]>();
  for (const t of tasks) {
    const k = (t.scheduled_date || "").slice(0, 10);
    const list = map.get(k);
    if (list) list.push(t);
    else map.set(k, [t]);
  }
  return Array.from(map.entries()).sort(([a], [b]) => a.localeCompare(b));
}

export default function PlannerPage() {
  const [plan, setPlan] = useState<PlanView | null>(null);
  const [history, setHistory] = useState<PlanHistoryRes | null>(null);
  const [subjects, setSubjects] = useState<SubjectNode[]>([]);

  const [viewMode, setViewMode] = useState<"daily" | "weekly" | "monthly" | "history">("weekly");
  const [selectedDate, setSelectedDate] = useState("");

  // Prompt-driven planner controls
  const [planPrompt, setPlanPrompt] = useState("");
  const [prioritySubjectIDs, setPrioritySubjectIDs] = useState<string[]>([]);
  const [allSubjectsDaily, setAllSubjectsDaily] = useState(false);
  const [dailyHoursInput, setDailyHoursInput] = useState("");
  const [horizonDays, setHorizonDays] = useState(30);
  const [useAI, setUseAI] = useState(true);

  const [newTaskTitle, setNewTaskTitle] = useState("");
  const [newTaskDate, setNewTaskDate] = useState("");
  const [newTaskMins, setNewTaskMins] = useState(60);

  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [loadError, setLoadError] = useState("");
  const [actionError, setActionError] = useState("");
  const [actionNotice, setActionNotice] = useState("");

  const loadPlan = useCallback(async () => {
    try {
      const [pl, hist, subs] = await Promise.all([
        apiFetch<PlanView>("/api/v1/plans/current").catch(() => null),
        apiFetch<PlanHistoryRes>("/api/v1/plans/history").catch(() => null),
        apiFetch<SubjectNode[]>("/api/v1/syllabus/subjects").catch(() => []),
      ]);
      setLoadError("");
      const t = todayISO();
      setSelectedDate((prev) => prev || t);
      setNewTaskDate((prev) => prev || t);
      setPlan(pl);
      setHistory(hist);
      setSubjects(subs || []);
    } catch (err: unknown) {
      setLoadError(err instanceof Error ? err.message : "Failed to load study plan");
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void Promise.resolve().then(loadPlan);
  }, [loadPlan]);

  const togglePrioritySubject = (subjectId: string) => {
    setPrioritySubjectIDs((prev) =>
      prev.includes(subjectId) ? prev.filter((id) => id !== subjectId) : [...prev, subjectId]
    );
  };

  const parsedHours = () => {
    const n = Number(dailyHoursInput);
    return Number.isFinite(n) && n >= 1 && n <= 16 ? n : undefined;
  };

  const generateWithPrompt = async () => {
    setBusy(true);
    setActionError("");
    setActionNotice("");
    try {
      const body: Record<string, unknown> = {
        horizon_days: horizonDays,
        auto_approve: true,
        prompt: planPrompt.trim(),
        priority_subject_ids: prioritySubjectIDs,
        use_ai: useAI,
      };
      if (allSubjectsDaily) {
        body.all_subjects_daily = true;
      }
      const hrs = parsedHours();
      if (hrs !== undefined) {
        body.daily_hours = hrs;
      }
      const res = await apiFetch<PlanView>("/api/v1/plans/generate", {
        method: "POST",
        body: JSON.stringify(body),
      });
      setPlan(res);
      setActionNotice(
        res.feasibility_note || "New study plan generated successfully."
      );
      await loadPlan();
    } catch (err: unknown) {
      setActionError(err instanceof Error ? err.message : "Failed to generate plan");
    } finally {
      setBusy(false);
    }
  };

  const triggerReplan = async () => {
    setBusy(true);
    setActionError("");
    setActionNotice("");
    try {
      const body: Record<string, unknown> = {
        reason: planPrompt.trim() || "Missed-day & priority rebalancing",
        prompt: planPrompt.trim(),
        use_ai: useAI,
        auto_approve: false,
        horizon_days: horizonDays,
        priority_subject_ids: prioritySubjectIDs,
      };
      if (allSubjectsDaily) {
        body.all_subjects_daily = true;
      }
      const hrs = parsedHours();
      if (hrs !== undefined) {
        body.daily_hours = hrs;
      }
      const res = await apiFetch<PlanView>("/api/v1/plans/replan", {
        method: "POST",
        body: JSON.stringify(body),
      });
      setPlan(res);
      setActionNotice(
        "Revised plan proposal created below. Review the schedule and click Approve Revised Plan to activate it."
      );
      await loadPlan();
    } catch (err: unknown) {
      setActionError(err instanceof Error ? err.message : "Replan failed");
    } finally {
      setBusy(false);
    }
  };

  const reviewProposed = async (approve: boolean) => {
    if (!plan || !plan.proposed_version) return;
    setBusy(true);
    setActionError("");
    setActionNotice("");
    try {
      await apiFetch(`/api/v1/plans/${plan.plan.id}/approve`, {
        method: "POST",
        body: JSON.stringify({
          approve,
          version_number: plan.proposed_version.version_number,
        }),
      });
      setActionNotice(
        approve
          ? `Plan v${plan.proposed_version.version_number} approved and activated.`
          : `Proposed plan v${plan.proposed_version.version_number} rejected.`
      );
      await loadPlan();
    } catch (err: unknown) {
      setActionError(err instanceof Error ? err.message : "Failed to update version");
    } finally {
      setBusy(false);
    }
  };

  const updateTask = async (taskId: string, body: Record<string, unknown>) => {
    setActionError("");
    try {
      await apiFetch(`/api/v1/plan-tasks/${taskId}`, {
        method: "PATCH",
        body: JSON.stringify(body),
      });
      await loadPlan();
    } catch (err: unknown) {
      setActionError(err instanceof Error ? err.message : "Failed to update task");
    }
  };

  const addPersonalTask = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!newTaskTitle.trim()) return;
    setActionError("");
    try {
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
    } catch (err: unknown) {
      setActionError(err instanceof Error ? err.message : "Failed to add task");
    }
  };

  const { overdueTasks, groupedSchedule } = useMemo(() => {
    if (!plan) return { overdueTasks: [] as PlanTask[], groupedSchedule: [] as [string, PlanTask[]][] };
    const overdue = plan.tasks.filter((t) => t.status === "overdue");
    const nonOverdue = plan.tasks.filter((t) => t.status !== "overdue");

    let filtered = nonOverdue;
    if (selectedDate) {
      if (viewMode === "daily") {
        filtered = nonOverdue.filter((t) => (t.scheduled_date || "").slice(0, 10) === selectedDate);
      } else if (viewMode === "weekly") {
        const endStr = addDaysISO(selectedDate, 6);
        filtered = nonOverdue.filter((t) => {
          const d = (t.scheduled_date || "").slice(0, 10);
          return d >= selectedDate && d <= endStr;
        });
      }
    }
    return { overdueTasks: overdue, groupedSchedule: groupByDate(filtered) };
  }, [plan, selectedDate, viewMode]);

  const proposedTasks = plan?.proposed_version
    ? parseJSONSafe<PlanTask[]>(plan.proposed_version.snapshot_json, [])
    : [];
  const proposedMeta = plan?.proposed_version
    ? parseJSONSafe<ParsedPlanMeta>(plan.proposed_version.ai_recommendation_json, {})
    : {};
  const latestMeta = plan?.latest_version
    ? parseJSONSafe<ParsedPlanMeta>(plan.latest_version.ai_recommendation_json, {})
    : {};

  const subjectByID = useMemo(() => {
    const m = new Map<string, SubjectNode>();
    for (const s of subjects) m.set(s.id, s);
    return m;
  }, [subjects]);

  const renderPromptBuilder = (compact: boolean) => (
    <Card className="space-y-4">
      {!compact && plan && (
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <div className="flex flex-wrap items-center gap-2">
              <h2 className="text-base font-semibold">{plan.plan.title}</h2>
              <Badge tone="green">v{plan.plan.current_version}</Badge>
              <Badge tone={plan.missed_tasks_count > 0 ? "amber" : "green"}>
                Health {plan.health_score}/100
              </Badge>
            </div>
            <p className="mt-0.5 text-xs text-[var(--muted)]">{plan.feasibility_note}</p>
            {latestMeta.summary && (
              <p className="mt-1 text-xs text-emerald-400">{latestMeta.summary}</p>
            )}
          </div>
        </div>
      )}

      <div className={!compact && plan ? "space-y-3 border-t pt-3" : "space-y-3"}>
        <div className="flex items-center gap-2 text-xs font-semibold">
          <Sparkles className="h-3.5 w-3.5 text-emerald-400" />
          <span>Plan by Prompt & Subject Priority</span>
        </div>

        <Textarea
          rows={2}
          placeholder='e.g. "I want to start with Geography and complete all subjects daily (6 hrs/day)" or "Missed 3 days — prioritize Polity & Economy first"'
          value={planPrompt}
          onChange={(e) => setPlanPrompt(e.target.value)}
        />

        {/* Quick-pick starting subject order chips */}
        {subjects.length > 0 && (
          <div className="space-y-1.5">
            <p className="text-[11px] text-[var(--muted)]">
              Starting subject order (optional — click subjects in order; Geography first puts Geography on Day 1):
            </p>
            <div className="flex flex-wrap gap-1.5">
              {subjects.slice(0, 12).map((s) => {
                const idx = prioritySubjectIDs.indexOf(s.id);
                const selected = idx >= 0;
                return (
                  <button
                    key={s.id}
                    type="button"
                    onClick={() => togglePrioritySubject(s.id)}
                    className={`rounded-full border px-2.5 py-1 text-[11px] font-medium transition cursor-pointer ${
                      selected
                        ? "border-emerald-500 bg-emerald-500/15 text-emerald-400"
                        : "border-[var(--border)] bg-[var(--surface-2)] text-[var(--muted)] hover:text-[var(--foreground)]"
                    }`}
                  >
                    {selected ? `#${idx + 1} ` : ""}
                    {s.name}
                  </button>
                );
              })}
              {prioritySubjectIDs.length > 0 && (
                <button
                  type="button"
                  onClick={() => setPrioritySubjectIDs([])}
                  className="rounded-full px-2 py-1 text-[11px] text-[var(--muted)] underline cursor-pointer"
                >
                  Clear order
                </button>
              )}
            </div>
          </div>
        )}

        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex flex-wrap items-center gap-4">
            <label className="flex items-center gap-1.5 text-xs text-[var(--foreground)] cursor-pointer">
              <input
                type="checkbox"
                checked={allSubjectsDaily}
                onChange={(e) => setAllSubjectsDaily(e.target.checked)}
                className="accent-emerald-500"
              />
              <Layers className="h-3.5 w-3.5 text-emerald-400" />
              Rotate all subjects daily
            </label>

            <label className="flex items-center gap-1.5 text-xs text-[var(--muted)] cursor-pointer">
              <input
                type="checkbox"
                checked={useAI}
                onChange={(e) => setUseAI(e.target.checked)}
                className="accent-emerald-500"
              />
              <Bot className="h-3.5 w-3.5 text-emerald-400" />
              Use AI Planning Advice
            </label>

            <div className="flex items-center gap-1.5">
              <span className="text-[11px] text-[var(--muted)]">Hrs/day</span>
              <Input
                type="number"
                min={1}
                max={16}
                step={0.5}
                placeholder="Goal"
                value={dailyHoursInput}
                onChange={(e) => setDailyHoursInput(e.target.value)}
                className="w-20"
              />
            </div>

            <div className="flex items-center gap-1.5">
              <span className="text-[11px] text-[var(--muted)]">Horizon</span>
              <Select
                value={String(horizonDays)}
                onChange={(e) => setHorizonDays(Number(e.target.value))}
                className="w-24"
              >
                <option value="14">14 days</option>
                <option value="30">30 days</option>
                <option value="60">60 days</option>
              </Select>
            </div>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <Button size="sm" onClick={generateWithPrompt} disabled={busy}>
              <CalendarClock className="h-3.5 w-3.5" />
              {busy ? "Building..." : plan ? "Generate New Plan" : "Generate Initial Plan"}
            </Button>
            {plan && (
              <Button size="sm" variant="amber" onClick={triggerReplan} disabled={busy}>
                <RefreshCw className="h-3.5 w-3.5" />
                {busy ? "Replanning..." : "Adaptive Replan"}
              </Button>
            )}
          </div>
        </div>
      </div>
    </Card>
  );

  const renderTaskRow = (t: PlanTask) => (
    <div
      key={t.id}
      className="flex flex-wrap items-center justify-between gap-3 rounded-md border bg-[var(--surface-2)] p-3"
    >
      <div className="min-w-0 flex-1">
        <div className="flex flex-wrap items-center gap-2">
          <span
            className={`text-sm font-medium ${
              t.status === "completed" ? "line-through text-[var(--muted)]" : ""
            }`}
          >
            {t.title}
          </span>
          {t.subject_name && <Badge tone="blue">{t.subject_name}</Badge>}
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
          {(t.scheduled_date || "").slice(0, 10)} · {t.estimated_minutes} mins · Priority P{t.priority}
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
            <Button size="sm" onClick={() => updateTask(t.id, { status: "completed" })}>
              <Check className="h-3.5 w-3.5" />
              Complete
            </Button>
            <Button
              size="sm"
              variant="secondary"
              onClick={() => updateTask(t.id, { status: "skipped" })}
              title="Skip task"
            >
              <SkipForward className="h-3.5 w-3.5" />
            </Button>
          </>
        )}
      </div>
    </div>
  );

  return (
    <AppShell
      title="Adaptive Study Planner"
      breadcrumbs={[{ label: "Overview", href: "/dashboard" }, { label: "Today's Plan" }]}
    >
      {loading ? (
        <LoadingState label="Loading adaptive study plan..." />
      ) : loadError ? (
        <ErrorBanner message={loadError} onRetry={loadPlan} />
      ) : (
        <div className="space-y-6">
          {actionError && <ErrorBanner message={actionError} onRetry={() => setActionError("")} />}
          {actionNotice && (
            <div className="rounded-md border border-emerald-500/35 bg-emerald-500/10 px-3.5 py-2.5 text-xs text-emerald-400 flex items-start justify-between gap-2">
              <span>{actionNotice}</span>
              <button
                type="button"
                onClick={() => setActionNotice("")}
                className="shrink-0 opacity-70 hover:opacity-100 cursor-pointer"
                aria-label="Dismiss notice"
              >
                <X className="h-3.5 w-3.5" />
              </button>
            </div>
          )}

          {!plan ? (
            <div className="space-y-4">
              {renderPromptBuilder(true)}
              <EmptyState
                title="No active study plan yet"
                description='Type your preparation preference above (e.g. "Start with Geography and complete all subjects daily") and click Generate Initial Plan.'
              />
            </div>
          ) : (
            <>
              {renderPromptBuilder(false)}

              {/* Proposed Plan Version Review */}
              {plan.proposed_version && (
                <Card className="border-amber-500/40 bg-amber-500/5 space-y-3">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <div className="flex flex-wrap items-center gap-2">
                      <AlertTriangle className="h-4 w-4 text-amber-400" />
                      <h3 className="text-sm font-semibold">
                        Proposed Revised Plan v{plan.proposed_version.version_number}
                      </h3>
                      {plan.proposed_version.ai_used ? (
                        <Badge tone="blue">AI Assisted</Badge>
                      ) : (
                        <Badge tone="neutral">Deterministic Plan</Badge>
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
                    Request: {plan.proposed_version.reason}
                  </p>
                  {proposedMeta.fallback_reason && !plan.proposed_version.ai_used && (
                    <p className="rounded border border-amber-500/30 bg-[var(--surface)] px-2.5 py-1.5 text-[11px] text-amber-400">
                      AI note: {proposedMeta.fallback_reason} Applied deterministic prompt & subject-rotation rules.
                    </p>
                  )}
                  {proposedMeta.summary && (
                    <div className="rounded border bg-[var(--surface)] p-2.5 text-xs space-y-1">
                      <p className="font-medium text-emerald-400">Scheduling Explanation</p>
                      <p className="text-[var(--muted)]">{proposedMeta.summary}</p>
                      {proposedMeta.suggested_strategy && (
                        <p className="text-[var(--muted)]">{proposedMeta.suggested_strategy}</p>
                      )}
                      {Array.isArray(proposedMeta.tradeoffs) && proposedMeta.tradeoffs.length > 0 && (
                        <ul className="list-disc pl-4 text-[var(--muted)]">
                          {proposedMeta.tradeoffs.map((tr, i) => (
                            <li key={i}>{tr}</li>
                          ))}
                        </ul>
                      )}
                    </div>
                  )}
                  <div className="max-h-64 overflow-y-auto space-y-1.5">
                    {proposedTasks.slice(0, 30).map((pt) => (
                      <div
                        key={pt.id}
                        className="flex items-center justify-between gap-2 rounded border bg-[var(--surface)] px-2.5 py-1.5 text-xs"
                      >
                        <span className="truncate">{pt.title}</span>
                        <span className="font-mono text-[11px] text-[var(--muted)] shrink-0">
                          {(pt.scheduled_date || "").slice(0, 10)} · {pt.estimated_minutes}m
                        </span>
                      </div>
                    ))}
                    {proposedTasks.length > 30 && (
                      <p className="text-[11px] text-[var(--muted)] text-center pt-1">
                        Showing first 30 of {proposedTasks.length} tasks in this proposal.
                      </p>
                    )}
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
                    {history?.versions.map((v) => {
                      const vm = parseJSONSafe<ParsedPlanMeta>(v.ai_recommendation_json, {});
                      return (
                        <div
                          key={v.id}
                          className="flex flex-wrap items-center justify-between gap-2 rounded border bg-[var(--surface-2)] p-3 text-xs"
                        >
                          <div className="space-y-0.5">
                            <p className="font-semibold">
                              Version {v.version_number} — {v.reason}
                            </p>
                            {vm.priority_subject_ids && vm.priority_subject_ids.length > 0 && (
                              <p className="text-[11px] text-emerald-400">
                                Priority:{" "}
                                {vm.priority_subject_ids
                                  .map((id) => subjectByID.get(id)?.name || id)
                                  .join(" → ")}
                                {vm.all_subjects_daily ? " · All subjects daily" : ""}
                              </p>
                            )}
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
                      );
                    })}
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
                  {/* Separated Overdue Backlog */}
                  {overdueTasks.length > 0 && (
                    <Card className="border-amber-500/40 bg-amber-500/5 space-y-2">
                      <div className="flex flex-wrap items-center justify-between gap-2">
                        <div className="flex items-center gap-2">
                          <AlertTriangle className="h-4 w-4 text-amber-400" />
                          <h3 className="text-sm font-semibold">
                            Overdue Backlog ({overdueTasks.length})
                          </h3>
                        </div>
                        <span className="text-[11px] text-[var(--muted)]">
                          Click Adaptive Replan above to redistribute safely
                        </span>
                      </div>
                      <div className="space-y-2">{overdueTasks.map(renderTaskRow)}</div>
                    </Card>
                  )}

                  {/* Grouped-by-date schedule */}
                  {groupedSchedule.length === 0 ? (
                    <Card>
                      <EmptyState
                        title="No tasks in this date range"
                        description="Switch to Monthly View, generate a plan with a prompt above, or add a custom task below."
                      />
                    </Card>
                  ) : (
                    groupedSchedule.map(([dateStr, dayTasks]) => {
                      const totalMins = dayTasks.reduce(
                        (sum, t) => sum + (t.estimated_minutes || 0),
                        0
                      );
                      const distinctSubjects = new Set(
                        dayTasks.map((t) => t.subject_name).filter(Boolean)
                      ).size;
                      return (
                        <Card key={dateStr} className="space-y-2.5">
                          <div className="flex flex-wrap items-center justify-between gap-2 border-b pb-2">
                            <h3 className="text-sm font-semibold">
                              {formatDateHeading(dateStr)}
                            </h3>
                            <div className="flex items-center gap-2 text-xs text-[var(--muted)]">
                              <span>{dayTasks.length} tasks</span>
                              {distinctSubjects > 0 && (
                                <Badge tone="green">{distinctSubjects} subjects</Badge>
                              )}
                              <span className="font-mono">{formatMinutes(totalMins)}</span>
                            </div>
                          </div>
                          <div className="space-y-2">{dayTasks.map(renderTaskRow)}</div>
                        </Card>
                      );
                    })
                  )}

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
            </>
          )}
        </div>
      )}
    </AppShell>
  );
}
