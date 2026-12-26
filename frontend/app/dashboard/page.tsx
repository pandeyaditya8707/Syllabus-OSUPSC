"use client";

import React, { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import {
  AlertTriangle,
  ArrowRight,
  Bot,
  Calendar,
  Check,
  Clock,
  Flame,
  Plus,
  RefreshCw,
  SkipForward,
  Sparkles,
} from "lucide-react";
import { AppShell } from "@/components/layout/AppShell";
import { ActivityHeatmap } from "@/components/shared/ActivityHeatmap";
import {
  Badge,
  Button,
  Card,
  EmptyState,
  ErrorBanner,
  Input,
  LoadingState,
  ProgressBar,
} from "@/components/ui/primitives";
import { apiFetch } from "@/lib/api";
import { formatMinutes, todayISO } from "@/lib/utils";
import type {
  AIProfileEvalResponse,
  AnalyticsOverview,
  DailyActivity,
  PlanTask,
  PlanView,
  RevisionItem,
  SubjectAnalytics,
} from "@/types";

export default function DashboardPage() {
  const [overview, setOverview] = useState<AnalyticsOverview | null>(null);
  const [heatmap, setHeatmap] = useState<DailyActivity[]>([]);
  const [subjects, setSubjects] = useState<SubjectAnalytics[]>([]);
  const [plan, setPlan] = useState<PlanView | null>(null);
  const [dueRevisions, setDueRevisions] = useState<RevisionItem[]>([]);
  const [aiEval, setAiEval] = useState<AIProfileEvalResponse | null>(null);
  const [evaluatingAI, setEvaluatingAI] = useState(false);
  const [aiError, setAiError] = useState("");
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  const [newTaskTitle, setNewTaskTitle] = useState("");
  const [newTaskMins, setNewTaskMins] = useState(45);
  const [addingTask, setAddingTask] = useState(false);
  const [today, setToday] = useState("");

  const loadAll = useCallback(async () => {
    try {
      const [ov, act, subs, revs, evalRes] = await Promise.all([
        apiFetch<AnalyticsOverview>("/api/v1/analytics/overview"),
        apiFetch<DailyActivity[]>("/api/v1/analytics/activity?days=168"),
        apiFetch<SubjectAnalytics[]>("/api/v1/analytics/subjects"),
        apiFetch<RevisionItem[]>("/api/v1/revisions/due"),
        apiFetch<AIProfileEvalResponse>("/api/v1/ai/profile-evaluation").catch(() => null),
      ]);
      setError("");
      setToday(todayISO());
      setOverview(ov);
      setHeatmap(act || []);
      setSubjects(subs || []);
      setDueRevisions(revs || []);
      setAiEval(evalRes);

      try {
        const pl = await apiFetch<PlanView>("/api/v1/plans/current");
        setPlan(pl);
      } catch {
        setPlan(null);
      }
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : "Failed to load dashboard");
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void Promise.resolve().then(loadAll);
  }, [loadAll]);

  const runLiveAIEvaluation = async () => {
    setEvaluatingAI(true);
    setAiError("");
    try {
      await apiFetch("/api/v1/ai/evaluate-profile", {
        method: "POST",
        body: JSON.stringify({ trigger: "dashboard_manual" }),
      });
      await loadAll();
    } catch (err: unknown) {
      setAiError(err instanceof Error ? err.message : "AI evaluation failed");
    } finally {
      setEvaluatingAI(false);
    }
  };

  const updateTaskStatus = async (
    task: PlanTask,
    status: PlanTask["status"],
    rescheduleDate?: string
  ) => {
    try {
      await apiFetch(`/api/v1/plan-tasks/${task.id}`, {
        method: "PATCH",
        body: JSON.stringify({
          status,
          ...(rescheduleDate ? { scheduled_date: rescheduleDate } : {}),
        }),
      });
      await loadAll();
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : "Failed to update task");
    }
  };

  const addPersonalTask = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!newTaskTitle.trim()) return;
    setAddingTask(true);
    try {
      await apiFetch("/api/v1/plan-tasks", {
        method: "POST",
        body: JSON.stringify({
          title: newTaskTitle.trim(),
          scheduled_date: todayISO(),
          estimated_minutes: Number(newTaskMins) || 45,
          activity_type: "personal",
          priority: 3,
        }),
      });
      setNewTaskTitle("");
      await loadAll();
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : "Could not add personal task");
    } finally {
      setAddingTask(false);
    }
  };

  const todaysTasks =
    plan?.tasks.filter(
      (t) => (today && t.scheduled_date === today) || t.status === "overdue"
    ) || [];

  return (
    <AppShell
      title="Preparation Overview"
      breadcrumbs={[{ label: "SyllabusOS" }, { label: "Overview" }]}
      onTimerStop={loadAll}
    >
      {loading ? (
        <LoadingState label="Computing live preparation metrics..." />
      ) : error ? (
        <ErrorBanner message={error} onRetry={loadAll} />
      ) : overview ? (
        <div className="space-y-6">
          {/* Summary KPI Cards */}
          <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
            <Card className="space-y-2">
              <div className="flex items-center justify-between text-xs text-[var(--muted)]">
                <span>Overall Syllabus</span>
                <span className="font-mono font-semibold text-emerald-400">
                  {overview.overall_coverage_percent.toFixed(1)}%
                </span>
              </div>
              <ProgressBar value={overview.overall_coverage_percent} />
              <p className="text-[11px] text-[var(--muted)]">
                {overview.completed_topics} of {overview.total_topics} topics completed
              </p>
            </Card>

            <Card className="space-y-2">
              <div className="flex items-center justify-between text-xs text-[var(--muted)]">
                <span>Prelims / Mains Coverage</span>
                <Badge tone="blue">CSAT {overview.csat_coverage_percent.toFixed(0)}%</Badge>
              </div>
              <div className="flex items-baseline gap-4">
                <div>
                  <span className="text-lg font-bold">
                    {overview.prelims_coverage_percent.toFixed(1)}%
                  </span>
                  <span className="ml-1 text-[11px] text-[var(--muted)]">Prelims</span>
                </div>
                <div>
                  <span className="text-lg font-bold">
                    {overview.mains_coverage_percent.toFixed(1)}%
                  </span>
                  <span className="ml-1 text-[11px] text-[var(--muted)]">Mains</span>
                </div>
              </div>
              <p className="text-[11px] text-[var(--muted)]">
                Mastered: {overview.mastered_topics} topics
              </p>
            </Card>

            <Card className="space-y-2">
              <div className="flex items-center justify-between text-xs text-[var(--muted)]">
                <span>Study Hours & Streak</span>
                <Flame className="h-4 w-4 text-amber-400" />
              </div>
              <div className="flex items-baseline gap-4">
                <div>
                  <span className="text-lg font-bold">{overview.total_study_hours}h</span>
                  <span className="ml-1 text-[11px] text-[var(--muted)]">Total</span>
                </div>
                <div>
                  <span className="text-lg font-bold text-amber-400">
                    {overview.current_streak}d
                  </span>
                  <span className="ml-1 text-[11px] text-[var(--muted)]">Streak</span>
                </div>
              </div>
              <p className="text-[11px] text-[var(--muted)]">
                Weekly: {overview.weekly_study_hours}h · Longest: {overview.longest_streak}d
              </p>
            </Card>

            <Card className="space-y-2">
              <div className="flex items-center justify-between text-xs text-[var(--muted)]">
                <span>Revisions, Weak & Target</span>
                <Calendar className="h-4 w-4 text-emerald-400" />
              </div>
              <div className="flex items-center gap-2">
                <Badge tone={overview.revisions_due_count + overview.revisions_overdue_count > 0 ? "amber" : "green"}>
                  {overview.revisions_due_count + overview.revisions_overdue_count} Rev Due
                </Badge>
                <Badge tone={overview.weak_topics_count > 0 ? "red" : "neutral"}>
                  {overview.weak_topics_count} Weak
                </Badge>
              </div>
              <p className="truncate text-[11px] text-[var(--muted)]">
                {overview.days_to_exam > 0
                  ? `${overview.days_to_exam}d left · ${overview.upcoming_milestone}`
                  : overview.upcoming_milestone}
              </p>
            </Card>
          </div>

          {/* GitHub-style Contribution Heatmap */}
          <ActivityHeatmap data={heatmap} />

          {/* Main 2-column grid */}
          <div className="grid gap-6 lg:grid-cols-3">
            {/* Today's Tasks (2 cols) */}
            <div className="space-y-4 lg:col-span-2">
              <Card className="space-y-4">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div>
                    <h2 className="text-sm font-semibold">Today&apos;s Tasks & Overdue Queue</h2>
                    <p className="text-xs text-[var(--muted)]">
                      Execute planned blocks or add a personal study task
                    </p>
                  </div>
                  <Link href="/planner">
                    <Button size="sm" variant="secondary">
                      Open Planner
                      <ArrowRight className="h-3.5 w-3.5" />
                    </Button>
                  </Link>
                </div>

                {!plan ? (
                  <EmptyState
                    title="No active study plan yet"
                    description="Generate an adaptive UPSC study plan tailored to your target exam date and daily available hours."
                    action={
                      <Link href="/planner">
                        <Button size="sm">Generate Initial Study Plan</Button>
                      </Link>
                    }
                  />
                ) : todaysTasks.length === 0 ? (
                  <EmptyState
                    title="All tasks for today are cleared"
                    description="Add a personal study task below or check Tomorrow in Today's Plan."
                  />
                ) : (
                  <div className="space-y-2">
                    {todaysTasks.map((t) => (
                      <div
                        key={t.id}
                        className="flex flex-wrap items-center justify-between gap-3 rounded-md border bg-[var(--surface-2)] p-3"
                      >
                        <div className="min-w-0 flex-1 space-y-1">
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
                          <p className="text-xs text-[var(--muted)]">
                            {t.subject_name || "General"} · {t.estimated_minutes}m · P
                            {t.priority} · {t.scheduled_date}
                          </p>
                        </div>
                        <div className="flex items-center gap-1.5">
                          {t.chapter_slug && (
                            <Link href={`/chapters/${t.chapter_slug}`}>
                              <Button size="sm" variant="ghost">
                                Study
                              </Button>
                            </Link>
                          )}
                          {t.status !== "completed" && (
                            <>
                              <Button
                                size="sm"
                                variant="primary"
                                onClick={() => updateTaskStatus(t, "completed")}
                              >
                                <Check className="h-3.5 w-3.5" />
                                Done
                              </Button>
                              <Button
                                size="sm"
                                variant="secondary"
                                title="Reschedule to tomorrow"
                                onClick={() => {
                                  const d = new Date();
                                  d.setDate(d.getDate() + 1);
                                  updateTaskStatus(
                                    t,
                                    "pending",
                                    d.toISOString().slice(0, 10)
                                  );
                                }}
                              >
                                +1d
                              </Button>
                              <Button
                                size="sm"
                                variant="ghost"
                                title="Skip task"
                                onClick={() => updateTaskStatus(t, "skipped")}
                              >
                                <SkipForward className="h-3.5 w-3.5" />
                              </Button>
                            </>
                          )}
                        </div>
                      </div>
                    ))}
                  </div>
                )}

                {plan && (
                  <form
                    onSubmit={addPersonalTask}
                    className="flex flex-wrap items-center gap-2 border-t pt-3"
                  >
                    <Input
                      placeholder="Add personal task (e.g., Read The Hindu Editorial Notes)"
                      value={newTaskTitle}
                      onChange={(e) => setNewTaskTitle(e.target.value)}
                      className="flex-1 min-w-[200px]"
                    />
                    <Input
                      type="number"
                      min={15}
                      max={300}
                      value={newTaskMins}
                      onChange={(e) => setNewTaskMins(Number(e.target.value))}
                      className="w-24"
                      aria-label="Estimated minutes"
                    />
                    <Button type="submit" size="sm" disabled={addingTask}>
                      <Plus className="h-3.5 w-3.5" />
                      Add Task
                    </Button>
                  </form>
                )}
              </Card>

              {/* Subject-wise coverage */}
              <Card className="space-y-3">
                <div className="flex items-center justify-between">
                  <h2 className="text-sm font-semibold">Subject-wise Coverage</h2>
                  <Link
                    href="/syllabus"
                    className="text-xs text-emerald-400 hover:underline"
                  >
                    Explore Syllabus →
                  </Link>
                </div>
                <div className="grid gap-3 sm:grid-cols-2">
                  {subjects.slice(0, 8).map((sub) => (
                    <div
                      key={sub.subject_id}
                      className="space-y-1.5 rounded-md border bg-[var(--surface-2)] p-2.5"
                    >
                      <div className="flex items-center justify-between text-xs">
                        <span className="truncate font-medium">{sub.subject_name}</span>
                        <span className="font-mono text-[11px] text-[var(--muted)]">
                          {sub.completed_topics}/{sub.total_topics} ({sub.coverage_percent}%)
                        </span>
                      </div>
                      <ProgressBar
                        value={sub.coverage_percent}
                        tone={sub.weak_topics > 0 ? "amber" : "green"}
                      />
                    </div>
                  ))}
                </div>
              </Card>
            </div>

            {/* Right Rail: Plan Health, Debt, Revisions, AI Advice */}
            <div className="space-y-4">
              <Card className="space-y-3">
                <div className="flex items-center justify-between">
                  <h2 className="text-sm font-semibold">Study Plan Health & Debt</h2>
                  <Badge
                    tone={
                      overview.plan_health_score >= 75
                        ? "green"
                        : overview.plan_health_score >= 45
                        ? "amber"
                        : "red"
                    }
                  >
                    {overview.plan_health_score}/100
                  </Badge>
                </div>
                <div className="space-y-1 text-xs text-[var(--muted)]">
                  <div className="flex justify-between">
                    <span>Preparation Debt</span>
                    <strong className="text-[var(--foreground)]">
                      {formatMinutes(overview.preparation_debt_minutes)}
                    </strong>
                  </div>
                  <div className="flex justify-between">
                    <span>Missed Tasks</span>
                    <strong className="text-red-400">
                      {overview.missed_tasks_count}
                    </strong>
                  </div>
                  <div className="flex justify-between">
                    <span>Overdue Revisions</span>
                    <strong className="text-amber-400">
                      {overview.revisions_overdue_count}
                    </strong>
                  </div>
                </div>
                {overview.missed_tasks_count > 0 && (
                  <Link href="/planner" className="block">
                    <Button size="sm" variant="amber" className="w-full">
                      <AlertTriangle className="h-3.5 w-3.5" />
                      Recover Missed Days
                    </Button>
                  </Link>
                )}
              </Card>

              <Card className="space-y-3">
                <div className="flex items-center justify-between">
                  <h2 className="text-sm font-semibold">Upcoming Revisions</h2>
                  <Link
                    href="/revisions"
                    className="text-xs text-emerald-400 hover:underline"
                  >
                    Revision Center
                  </Link>
                </div>
                {dueRevisions.length === 0 ? (
                  <p className="text-xs text-[var(--muted)]">
                    No revisions due today. Complete chapters to trigger 1/7/21/45/90-day
                    revision cycles.
                  </p>
                ) : (
                  <div className="space-y-2">
                    {dueRevisions.slice(0, 4).map((rev) => (
                      <div
                        key={rev.id}
                        className="flex items-center justify-between rounded border bg-[var(--surface-2)] px-2.5 py-2 text-xs"
                      >
                        <div className="min-w-0">
                          <p className="truncate font-medium">{rev.topic_title}</p>
                          <p className="text-[11px] text-[var(--muted)]">
                            Rev #{rev.revision_number} · {rev.scheduled_date}
                          </p>
                        </div>
                        <Badge tone={rev.status === "overdue" ? "red" : "amber"}>
                          {rev.status}
                        </Badge>
                      </div>
                    ))}
                  </div>
                )}
              </Card>

              <Card className="space-y-3">
                <div className="flex items-center justify-between gap-2">
                  <div className="flex items-center gap-1.5">
                    <Bot className="h-4 w-4 text-emerald-400" />
                    <h2 className="text-sm font-semibold">Live AI Profile Engine</h2>
                  </div>
                  <Button
                    size="sm"
                    variant="ghost"
                    disabled={evaluatingAI}
                    onClick={runLiveAIEvaluation}
                  >
                    <Sparkles className="h-3.5 w-3.5" />
                    {evaluatingAI ? "Evaluating..." : "Evaluate"}
                  </Button>
                </div>
                {aiError && <p className="text-[11px] text-red-400">{aiError}</p>}
                {aiEval?.profile?.ai_last_evaluated_at ? (
                  <div className="space-y-2 text-xs">
                    <div className="flex items-center justify-between gap-2">
                      <Badge tone="green">
                        Readiness: {aiEval.profile.ai_readiness_score}/100
                      </Badge>
                      <Badge tone="blue" className="capitalize">
                        {aiEval.profile.preparation_stage}
                      </Badge>
                    </div>
                    <p className="text-[var(--muted)] leading-relaxed">
                      {aiEval.profile.ai_profile_summary}
                    </p>
                    {aiEval.profile.recommended_focus.length > 0 && (
                      <div className="space-y-0.5 text-[11px] text-emerald-400">
                        {aiEval.profile.recommended_focus.slice(0, 3).map((f, i) => (
                          <p key={i}>• {f}</p>
                        ))}
                      </div>
                    )}
                    <p className="text-[10px] text-[var(--muted)]">
                      Model: {aiEval.profile.ai_evaluation_model} · Updated:{" "}
                      {aiEval.profile.ai_last_evaluated_at.slice(0, 19).replace("T", " ")} UTC
                    </p>
                  </div>
                ) : (
                  <p className="text-xs text-[var(--muted)]">
                    No live AI profile evaluation recorded yet. Click Evaluate or wait for
                    the background AI engine cycle.
                  </p>
                )}
                <Link href="/assistant" className="block">
                  <Button size="sm" variant="secondary" className="w-full">
                    Open AI Engine & Run Log
                  </Button>
                </Link>
              </Card>

              <Card className="space-y-2">
                <div className="flex items-center gap-2 text-xs font-semibold">
                  <Clock className="h-4 w-4 text-blue-400" />
                  <span>Assessment Snapshot</span>
                </div>
                <div className="flex justify-between text-xs text-[var(--muted)]">
                  <span>MCQ Accuracy</span>
                  <strong className="text-[var(--foreground)]">
                    {overview.mcq_accuracy_percent}%
                  </strong>
                </div>
                <div className="flex justify-between text-xs text-[var(--muted)]">
                  <span>Quizzes Completed</span>
                  <strong className="text-[var(--foreground)]">
                    {overview.quizzes_completed}
                  </strong>
                </div>
                <Button
                  size="sm"
                  variant="ghost"
                  className="w-full"
                  onClick={loadAll}
                >
                  <RefreshCw className="h-3.5 w-3.5" />
                  Refresh Metrics
                </Button>
              </Card>
            </div>
          </div>
        </div>
      ) : null}
    </AppShell>
  );
}
