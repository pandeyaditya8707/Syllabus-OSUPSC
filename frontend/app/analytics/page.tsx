"use client";

import React, { useCallback, useEffect, useState } from "react";
import {
  Bar,
  BarChart,
  CartesianGrid,
  Line,
  LineChart,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import { AppShell } from "@/components/layout/AppShell";
import {
  Badge,
  Card,
  EmptyState,
  ErrorBanner,
  LoadingState,
} from "@/components/ui/primitives";
import { apiFetch } from "@/lib/api";
import { formatMinutes } from "@/lib/utils";
import type { AnalyticsOverview, SubjectAnalytics } from "@/types";

interface PerfPoint {
  date: string;
  title: string;
  accuracy: number;
  score: number;
  max_score: number;
}

export default function AnalyticsPage() {
  const [overview, setOverview] = useState<AnalyticsOverview | null>(null);
  const [subjects, setSubjects] = useState<SubjectAnalytics[]>([]);
  const [perf, setPerf] = useState<PerfPoint[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  const loadAnalytics = useCallback(async () => {
    try {
      const [ov, subs, p] = await Promise.all([
        apiFetch<AnalyticsOverview>("/api/v1/analytics/overview"),
        apiFetch<SubjectAnalytics[]>("/api/v1/analytics/subjects"),
        apiFetch<PerfPoint[]>("/api/v1/analytics/performance"),
      ]);
      setError("");
      setOverview(ov);
      setSubjects(subs || []);
      setPerf(p || []);
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : "Failed to load analytics");
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void Promise.resolve().then(loadAnalytics);
  }, [loadAnalytics]);

  return (
    <AppShell
      title="Preparation & Mastery Analytics"
      breadcrumbs={[{ label: "Overview", href: "/dashboard" }, { label: "Analytics" }]}
    >
      {loading ? (
        <LoadingState label="Aggregating preparation, assessment & retention analytics..." />
      ) : error ? (
        <ErrorBanner message={error} onRetry={loadAnalytics} />
      ) : overview ? (
        <div className="space-y-6">
          {/* Separated Coverage, Learning, Assessment, Retention Cards */}
          <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
            <Card className="space-y-1">
              <span className="text-xs text-[var(--muted)]">Coverage vs Mastery</span>
              <p className="text-xl font-bold">
                {overview.overall_coverage_percent.toFixed(1)}%{" "}
                <span className="text-xs font-normal text-[var(--muted)]">read</span>
              </p>
              <p className="text-xs text-emerald-400">
                {overview.mastered_topics} mastered topics
              </p>
            </Card>
            <Card className="space-y-1">
              <span className="text-xs text-[var(--muted)]">Learning Consistency</span>
              <p className="text-xl font-bold">{overview.total_study_hours}h total</p>
              <p className="text-xs text-[var(--muted)]">
                Avg {overview.avg_daily_study_minutes}m/active day · Longest streak{" "}
                {overview.longest_streak}d
              </p>
            </Card>
            <Card className="space-y-1">
              <span className="text-xs text-[var(--muted)]">Assessment Performance</span>
              <p className="text-xl font-bold text-blue-400">
                {overview.mcq_accuracy_percent}%
              </p>
              <p className="text-xs text-[var(--muted)]">
                Across {overview.quizzes_completed} completed quizzes
              </p>
            </Card>
            <Card className="space-y-1">
              <span className="text-xs text-[var(--muted)]">Retention & Revisions</span>
              <p className="text-xl font-bold text-amber-400">
                {overview.revision_completion_rate}%
              </p>
              <p className="text-xs text-[var(--muted)]">
                {overview.revisions_completed} completed · {overview.revisions_overdue_count}{" "}
                overdue
              </p>
            </Card>
          </div>

          {/* Charts */}
          <div className="grid gap-6 lg:grid-cols-2">
            <Card className="space-y-3">
              <h2 className="text-sm font-semibold">
                Subject-wise Syllabus Coverage (%)
              </h2>
              <div className="h-72 w-full">
                <ResponsiveContainer width="100%" height="100%">
                  <BarChart
                    data={subjects.map((s) => ({
                      name: s.subject_name.slice(0, 14),
                      coverage: s.coverage_percent,
                      accuracy: s.mcq_accuracy,
                    }))}
                  >
                    <CartesianGrid strokeDasharray="3 3" stroke="#252b3b" />
                    <XAxis dataKey="name" tick={{ fill: "#8b95ad", fontSize: 10 }} />
                    <YAxis domain={[0, 100]} tick={{ fill: "#8b95ad", fontSize: 11 }} />
                    <Tooltip
                      contentStyle={{
                        backgroundColor: "#12151e",
                        borderColor: "#252b3b",
                        fontSize: 12,
                      }}
                    />
                    <Bar dataKey="coverage" name="Coverage %" fill="#22c55e" radius={[4, 4, 0, 0]} />
                    <Bar dataKey="accuracy" name="MCQ Accuracy %" fill="#3b82f6" radius={[4, 4, 0, 0]} />
                  </BarChart>
                </ResponsiveContainer>
              </div>
            </Card>

            <Card className="space-y-3">
              <h2 className="text-sm font-semibold">Quiz Accuracy Trend (%)</h2>
              {perf.length === 0 ? (
                <EmptyState
                  title="No quiz trend data yet"
                  description="Complete quizzes in Practice Arena to visualize accuracy over time."
                />
              ) : (
                <div className="h-72 w-full">
                  <ResponsiveContainer width="100%" height="100%">
                    <LineChart data={perf}>
                      <CartesianGrid strokeDasharray="3 3" stroke="#252b3b" />
                      <XAxis dataKey="date" tick={{ fill: "#8b95ad", fontSize: 10 }} />
                      <YAxis domain={[0, 100]} tick={{ fill: "#8b95ad", fontSize: 11 }} />
                      <Tooltip
                        contentStyle={{
                          backgroundColor: "#12151e",
                          borderColor: "#252b3b",
                          fontSize: 12,
                        }}
                      />
                      <Line
                        type="monotone"
                        dataKey="accuracy"
                        name="Accuracy %"
                        stroke="#22c55e"
                        strokeWidth={2}
                      />
                    </LineChart>
                  </ResponsiveContainer>
                </div>
              )}
            </Card>
          </div>

          {/* Preparation Debt Breakdown */}
          <Card className="space-y-3">
            <div className="flex items-center justify-between">
              <h2 className="text-sm font-semibold">Preparation Debt Breakdown</h2>
              <Badge tone={overview.preparation_debt_minutes > 180 ? "red" : "green"}>
                {formatMinutes(overview.preparation_debt_minutes)} backlog
              </Badge>
            </div>
            <div className="grid gap-3 sm:grid-cols-4 text-xs">
              <div className="rounded border bg-[var(--surface-2)] p-3">
                <span className="text-[var(--muted)]">Missed Plan Tasks</span>
                <p className="text-lg font-bold">{overview.debt_breakdown.missed_tasks}</p>
              </div>
              <div className="rounded border bg-[var(--surface-2)] p-3">
                <span className="text-[var(--muted)]">Overdue Revisions</span>
                <p className="text-lg font-bold">
                  {overview.debt_breakdown.overdue_revisions}
                </p>
              </div>
              <div className="rounded border bg-[var(--surface-2)] p-3">
                <span className="text-[var(--muted)]">Weak Topics</span>
                <p className="text-lg font-bold">{overview.debt_breakdown.weak_topics}</p>
              </div>
              <div className="rounded border bg-[var(--surface-2)] p-3">
                <span className="text-[var(--muted)]">Unpracticed Read Topics</span>
                <p className="text-lg font-bold">
                  {overview.debt_breakdown.unpracticed_topics}
                </p>
              </div>
            </div>
            <div className="space-y-1 text-xs text-[var(--muted)]">
              <p className="font-semibold text-[var(--foreground)]">
                Actionable Debt-Reduction Steps:
              </p>
              {overview.debt_breakdown.suggestions.map((s, i) => (
                <p key={i}>• {s}</p>
              ))}
            </div>
          </Card>
        </div>
      ) : null}
    </AppShell>
  );
}
