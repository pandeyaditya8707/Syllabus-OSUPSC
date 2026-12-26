"use client";

import React, { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { CheckCircle2, RefreshCw } from "lucide-react";
import { AppShell } from "@/components/layout/AppShell";
import {
  Badge,
  Button,
  Card,
  EmptyState,
  ErrorBanner,
  Input,
  LoadingState,
  Textarea,
} from "@/components/ui/primitives";
import { apiFetch } from "@/lib/api";
import type { RevisionCenterResponse, RevisionItem } from "@/types";

export default function RevisionsPage() {
  const [data, setData] = useState<RevisionCenterResponse | null>(null);
  const [tab, setTab] = useState<"due" | "overdue" | "upcoming" | "weak" | "history">("due");
  const [activeRev, setActiveRev] = useState<RevisionItem | null>(null);
  const [confidence, setConfidence] = useState(4);
  const [accuracy, setAccuracy] = useState("80");
  const [timeSpent, setTimeSpent] = useState(30);
  const [needsAnother, setNeedsAnother] = useState(false);
  const [notes, setNotes] = useState("");
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  const loadCenter = useCallback(async () => {
    try {
      const res = await apiFetch<RevisionCenterResponse>("/api/v1/revisions/center");
      setError("");
      setData(res);
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : "Failed to load revisions");
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void Promise.resolve().then(loadCenter);
  }, [loadCenter]);

  const submitRevision = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!activeRev) return;
    const accVal = accuracy.trim() === "" ? null : Number(accuracy);
    await apiFetch(`/api/v1/revisions/${activeRev.id}/complete`, {
      method: "POST",
      body: JSON.stringify({
        confidence_level: Number(confidence),
        quiz_accuracy: accVal,
        time_spent_minutes: Number(timeSpent) || 20,
        needs_another_revision: needsAnother,
        notes,
      }),
    });
    setActiveRev(null);
    setNotes("");
    await loadCenter();
  };

  const renderList = (items: RevisionItem[]) => {
    if (items.length === 0) {
      return (
        <EmptyState
          title="Nothing in this revision queue"
          description="Complete chapters in My Syllabus to automatically schedule 1, 7, 21, 45, and 90-day spaced revisions."
        />
      );
    }
    return (
      <div className="space-y-2.5">
        {items.map((item) => (
          <Card key={item.id} className="flex flex-wrap items-center justify-between gap-3">
            <div className="space-y-1">
              <div className="flex flex-wrap items-center gap-2">
                <span className="text-sm font-semibold">{item.topic_title}</span>
                <Badge
                  tone={
                    item.status === "overdue"
                      ? "red"
                      : item.status === "due"
                      ? "amber"
                      : "blue"
                  }
                >
                  Rev #{item.revision_number} ({item.interval_days}d)
                </Badge>
                {item.is_weak && <Badge tone="red">Weak</Badge>}
              </div>
              <p className="text-xs text-[var(--muted)]">
                {item.subject_name} · Scheduled: {item.scheduled_date} · First studied:{" "}
                {item.original_study_date}
              </p>
            </div>
            <div className="flex items-center gap-2">
              {item.chapter_slug && (
                <Link href={`/chapters/${item.chapter_slug}`}>
                  <Button size="sm" variant="secondary">
                    Review Notes
                  </Button>
                </Link>
              )}
              <Button size="sm" onClick={() => setActiveRev(item)}>
                <CheckCircle2 className="h-3.5 w-3.5" />
                Complete Revision
              </Button>
            </div>
          </Card>
        ))}
      </div>
    );
  };

  return (
    <AppShell
      title="Revision Intelligence Center"
      breadcrumbs={[{ label: "Overview", href: "/dashboard" }, { label: "Revision Center" }]}
    >
      {loading ? (
        <LoadingState label="Loading spaced-repetition queue..." />
      ) : error ? (
        <ErrorBanner message={error} onRetry={loadCenter} />
      ) : data ? (
        <div className="space-y-5">
          <div className="grid gap-3 sm:grid-cols-4">
            <Card className="space-y-1">
              <span className="text-xs text-[var(--muted)]">Due Today</span>
              <p className="text-2xl font-bold text-amber-400">{data.due_today.length}</p>
            </Card>
            <Card className="space-y-1">
              <span className="text-xs text-[var(--muted)]">Overdue</span>
              <p className="text-2xl font-bold text-red-400">{data.overdue.length}</p>
            </Card>
            <Card className="space-y-1">
              <span className="text-xs text-[var(--muted)]">Upcoming</span>
              <p className="text-2xl font-bold text-blue-400">{data.upcoming.length}</p>
            </Card>
            <Card className="space-y-1">
              <span className="text-xs text-[var(--muted)]">Weak Topics</span>
              <p className="text-2xl font-bold">{data.weak_topics.length}</p>
            </Card>
          </div>

          {activeRev && (
            <Card className="border-emerald-500/40 space-y-4">
              <div className="flex items-center justify-between">
                <h2 className="text-sm font-semibold">
                  Log Revision: {activeRev.topic_title} (Rev #{activeRev.revision_number})
                </h2>
                <Button size="sm" variant="ghost" onClick={() => setActiveRev(null)}>
                  Cancel
                </Button>
              </div>
              <form onSubmit={submitRevision} className="grid gap-3 sm:grid-cols-3">
                <div className="space-y-1">
                  <label className="text-xs font-medium">Confidence Level (1–5)</label>
                  <Input
                    type="number"
                    min={1}
                    max={5}
                    value={confidence}
                    onChange={(e) => setConfidence(Number(e.target.value))}
                  />
                </div>
                <div className="space-y-1">
                  <label className="text-xs font-medium">Quiz Accuracy (%)</label>
                  <Input
                    type="number"
                    min={0}
                    max={100}
                    value={accuracy}
                    onChange={(e) => setAccuracy(e.target.value)}
                  />
                </div>
                <div className="space-y-1">
                  <label className="text-xs font-medium">Time Spent (minutes)</label>
                  <Input
                    type="number"
                    min={5}
                    max={300}
                    value={timeSpent}
                    onChange={(e) => setTimeSpent(Number(e.target.value))}
                  />
                </div>
                <div className="sm:col-span-3 space-y-2">
                  <Textarea
                    rows={2}
                    placeholder="Recall gaps or key formulas/articles to revisit..."
                    value={notes}
                    onChange={(e) => setNotes(e.target.value)}
                  />
                  <label className="flex items-center gap-2 text-xs text-[var(--muted)] cursor-pointer">
                    <input
                      type="checkbox"
                      checked={needsAnother}
                      onChange={(e) => setNeedsAnother(e.target.checked)}
                      className="accent-emerald-500"
                    />
                    Needs rapid follow-up revision (shortens next interval)
                  </label>
                </div>
                <div className="sm:col-span-3 flex justify-end">
                  <Button type="submit">
                    <RefreshCw className="h-3.5 w-3.5" />
                    Save & Schedule Next Revision
                  </Button>
                </div>
              </form>
            </Card>
          )}

          <div className="flex flex-wrap gap-1.5 rounded-md border bg-[var(--surface)] p-1 w-fit">
            {[
              { id: "due", label: `Due Today (${data.due_today.length})` },
              { id: "overdue", label: `Overdue (${data.overdue.length})` },
              { id: "upcoming", label: `Upcoming (${data.upcoming.length})` },
              { id: "weak", label: `Weak (${data.weak_topics.length})` },
              { id: "history", label: `Completed (${data.recently_completed.length})` },
            ].map((t) => (
              <button
                key={t.id}
                type="button"
                onClick={() => setTab(t.id as typeof tab)}
                className={`rounded px-3 py-1 text-xs font-medium cursor-pointer ${
                  tab === t.id
                    ? "bg-emerald-600 text-white"
                    : "text-[var(--muted)] hover:text-[var(--foreground)]"
                }`}
              >
                {t.label}
              </button>
            ))}
          </div>

          {tab === "due" && renderList(data.due_today)}
          {tab === "overdue" && renderList(data.overdue)}
          {tab === "upcoming" && renderList(data.upcoming)}
          {tab === "weak" && renderList(data.weak_topics)}
          {tab === "history" && (
            <div className="space-y-2">
              {data.recently_completed.length === 0 ? (
                <EmptyState
                  title="No completed revisions yet"
                  description="Completed revision logs and dynamically adjusted intervals appear here."
                />
              ) : (
                data.recently_completed.map((rh) => (
                  <Card key={rh.id} className="flex items-center justify-between text-xs">
                    <div>
                      <p className="font-semibold">Revision #{rh.revision_number}</p>
                      <p className="text-[var(--muted)]">
                        Completed {rh.completed_at.slice(0, 10)} · {rh.time_spent_minutes}m ·{" "}
                        {rh.notes || "No notes"}
                      </p>
                    </div>
                    <div className="flex items-center gap-2">
                      <Badge tone="green">Conf {rh.confidence_level}/5</Badge>
                      <Badge tone="blue">Next: +{rh.next_interval_days}d</Badge>
                    </div>
                  </Card>
                ))
              )}
            </div>
          )}
        </div>
      ) : null}
    </AppShell>
  );
}
