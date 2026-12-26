"use client";

import React, { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import {
  BookOpen,
  ChevronDown,
  ChevronRight,
  Search,
  Star,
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
  ProgressBar,
  Select,
} from "@/components/ui/primitives";
import { apiFetch } from "@/lib/api";
import type { SyllabusTreeResponse, TopicNode, TopicStatus } from "@/types";

const STATUS_OPTIONS: { value: TopicStatus; label: string }[] = [
  { value: "not_started", label: "Not Started" },
  { value: "reading", label: "Reading" },
  { value: "read", label: "Read" },
  { value: "notes_ready", label: "Notes Ready" },
  { value: "practiced", label: "Practiced" },
  { value: "revision_due", label: "Revision Due" },
  { value: "mastered", label: "Mastered" },
];

export default function SyllabusPage() {
  const [tree, setTree] = useState<SyllabusTreeResponse | null>(null);
  const [search, setSearch] = useState("");
  const [stage, setStage] = useState("");
  const [paperId, setPaperId] = useState("");
  const [statusFilter, setStatusFilter] = useState("");
  const [expanded, setExpanded] = useState<Record<string, boolean>>({});
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  const fetchSyllabus = useCallback(async () => {
    const params = new URLSearchParams();
    if (search.trim()) params.set("search", search.trim());
    if (stage) params.set("stage", stage);
    if (paperId) params.set("paper_id", paperId);
    if (statusFilter) params.set("status", statusFilter);
    try {
      const res = await apiFetch<SyllabusTreeResponse>(
        `/api/v1/syllabus?${params.toString()}`
      );
      setError("");
      setTree(res);
      setExpanded((prev) =>
        Object.keys(prev).length === 0 && res.subjects.length > 0
          ? { [res.subjects[0].id]: true }
          : prev
      );
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : "Failed to load syllabus");
    } finally {
      setLoading(false);
    }
  }, [search, stage, paperId, statusFilter]);

  useEffect(() => {
    void Promise.resolve().then(fetchSyllabus);
  }, [fetchSyllabus]);

  const updateProgress = async (
    topicId: string,
    status: TopicStatus,
    confidence?: number
  ) => {
    try {
      await apiFetch("/api/v1/progress", {
        method: "POST",
        body: JSON.stringify({
          topic_id: topicId,
          status,
          ...(confidence !== undefined ? { confidence_rating: confidence } : {}),
          reason: "Updated from Syllabus Explorer",
        }),
      });
      await fetchSyllabus();
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : "Failed to update progress");
    }
  };

  const renderTopic = (node: TopicNode, depth = 0) => {
    const status = node.progress?.status || "not_started";
    const conf = node.progress?.confidence_rating || 0;
    return (
      <div
        key={node.id}
        className={`rounded-md border bg-[var(--surface-2)] p-3 ${
          depth > 0 ? "ml-5 mt-2" : ""
        }`}
      >
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div className="min-w-0 flex-1 space-y-1">
            <div className="flex flex-wrap items-center gap-2">
              {node.has_chapter ? (
                <Link
                  href={`/chapters/${node.chapter_slug || node.id}`}
                  className="text-sm font-semibold text-emerald-400 hover:underline flex items-center gap-1"
                >
                  <BookOpen className="h-3.5 w-3.5" />
                  {node.title}
                </Link>
              ) : (
                <span className="text-sm font-medium">{node.title}</span>
              )}
              <Badge tone="neutral">{node.difficulty}</Badge>
              <Badge tone="neutral">{node.estimated_hours}h</Badge>
              {node.progress?.is_weak && <Badge tone="red">Weak</Badge>}
              {node.paper_codes?.map((pc) => (
                <Badge key={pc} tone="blue">
                  {pc}
                </Badge>
              ))}
            </div>
            <p className="text-xs text-[var(--muted)]">{node.description}</p>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <div className="flex items-center gap-0.5" title="Confidence Rating">
              {[1, 2, 3, 4, 5].map((star) => (
                <button
                  key={star}
                  type="button"
                  onClick={() => updateProgress(node.id, status as TopicStatus, star)}
                  className="p-0.5 cursor-pointer"
                >
                  <Star
                    className={`h-3.5 w-3.5 ${
                      star <= conf
                        ? "fill-amber-400 text-amber-400"
                        : "text-[var(--muted)]"
                    }`}
                  />
                </button>
              ))}
            </div>
            <Select
              value={status}
              onChange={(e) =>
                updateProgress(node.id, e.target.value as TopicStatus)
              }
              className="h-8 w-36 py-1 text-xs"
            >
              {STATUS_OPTIONS.map((opt) => (
                <option key={opt.value} value={opt.value}>
                  {opt.label}
                </option>
              ))}
            </Select>
          </div>
        </div>
        {node.children && node.children.length > 0 && (
          <div className="mt-2 space-y-2">
            {node.children.map((child) => renderTopic(child, depth + 1))}
          </div>
        )}
      </div>
    );
  };

  const allPapers = tree?.stages.flatMap((st) => st.papers) || [];

  return (
    <AppShell
      title="UPSC Syllabus Explorer"
      breadcrumbs={[{ label: "Overview", href: "/dashboard" }, { label: "My Syllabus" }]}
    >
      <div className="space-y-5">
        {/* Paper aggregation cards */}
        {tree && (
          <div className="grid gap-2.5 sm:grid-cols-2 lg:grid-cols-4">
            {allPapers.slice(0, 8).map((p) => (
              <Card
                key={p.id}
                className={`space-y-1.5 cursor-pointer transition-colors ${
                  paperId === p.id ? "border-emerald-500" : ""
                }`}
              >
                <button
                  type="button"
                  onClick={() => setPaperId(paperId === p.id ? "" : p.id)}
                  className="w-full text-left cursor-pointer"
                >
                  <div className="flex items-center justify-between text-xs">
                    <span className="font-semibold truncate">{p.name}</span>
                    {p.is_qualifying && <Badge tone="amber">Qualifying</Badge>}
                  </div>
                  <div className="mt-1.5 flex items-center justify-between text-[11px] text-[var(--muted)]">
                    <span>
                      {p.completed_topics}/{p.total_topics} topics
                    </span>
                    <span>{p.progress_percent.toFixed(0)}%</span>
                  </div>
                  <ProgressBar value={p.progress_percent} className="mt-1" />
                </button>
              </Card>
            ))}
          </div>
        )}

        {/* Filters */}
        <Card className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
          <div className="relative">
            <Search className="absolute left-2.5 top-2.5 h-4 w-4 text-[var(--muted)]" />
            <Input
              placeholder="Search subjects or topics..."
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              className="pl-8"
            />
          </div>
          <Select value={stage} onChange={(e) => setStage(e.target.value)}>
            <option value="">All Examination Stages</option>
            <option value="prelims">Prelims</option>
            <option value="mains">Mains</option>
            <option value="interview">Interview</option>
          </Select>
          <Select value={paperId} onChange={(e) => setPaperId(e.target.value)}>
            <option value="">All Papers</option>
            {allPapers.map((p) => (
              <option key={p.id} value={p.id}>
                {p.name}
              </option>
            ))}
          </Select>
          <Select
            value={statusFilter}
            onChange={(e) => setStatusFilter(e.target.value)}
          >
            <option value="">All Statuses</option>
            <option value="weak">Weak Topics</option>
            {STATUS_OPTIONS.map((opt) => (
              <option key={opt.value} value={opt.value}>
                {opt.label}
              </option>
            ))}
          </Select>
        </Card>

        {loading ? (
          <LoadingState label="Loading UPSC syllabus hierarchy..." />
        ) : error ? (
          <ErrorBanner message={error} onRetry={fetchSyllabus} />
        ) : !tree || tree.subjects.length === 0 ? (
          <EmptyState
            title="No syllabus topics matched"
            description="Try clearing your search or stage/paper filters."
            action={
              <Button
                size="sm"
                onClick={() => {
                  setSearch("");
                  setStage("");
                  setPaperId("");
                  setStatusFilter("");
                }}
              >
                Reset Filters
              </Button>
            }
          />
        ) : (
          <div className="space-y-3">
            {tree.subjects.map((sub) => {
              const isOpen = !!expanded[sub.id];
              return (
                <Card key={sub.id} className="space-y-3">
                  <button
                    type="button"
                    onClick={() =>
                      setExpanded((prev) => ({ ...prev, [sub.id]: !isOpen }))
                    }
                    className="flex w-full items-center justify-between gap-3 text-left cursor-pointer"
                  >
                    <div className="flex items-center gap-2 min-w-0">
                      {isOpen ? (
                        <ChevronDown className="h-4 w-4 shrink-0 text-[var(--muted)]" />
                      ) : (
                        <ChevronRight className="h-4 w-4 shrink-0 text-[var(--muted)]" />
                      )}
                      <div className="min-w-0">
                        <h2 className="text-sm font-semibold truncate">{sub.name}</h2>
                        <p className="text-xs text-[var(--muted)] truncate">
                          {sub.description}
                        </p>
                      </div>
                    </div>
                    <div className="flex items-center gap-3 shrink-0">
                      <span className="text-xs font-mono text-[var(--muted)]">
                        {sub.completed_topics}/{sub.total_topics}
                      </span>
                      <div className="w-24 hidden sm:block">
                        <ProgressBar value={sub.progress_percent} />
                      </div>
                    </div>
                  </button>

                  {isOpen && (
                    <div className="space-y-2 pt-2 border-t">
                      {sub.topics.map((t) => renderTopic(t))}
                    </div>
                  )}
                </Card>
              );
            })}
          </div>
        )}
      </div>
    </AppShell>
  );
}
