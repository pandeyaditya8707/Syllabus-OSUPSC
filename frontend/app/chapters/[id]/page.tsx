"use client";

import React, { Suspense, useCallback, useEffect, useState } from "react";
import { useParams } from "next/navigation";
import Link from "next/link";
import {
  Bookmark,
  CheckCircle2,
  ExternalLink,
  Highlighter,
  Plus,
  Star,
} from "lucide-react";
import { AppShell } from "@/components/layout/AppShell";
import {
  Badge,
  Button,
  Card,
  ErrorBanner,
  Input,
  LoadingState,
  ProgressBar,
  Textarea,
} from "@/components/ui/primitives";
import { apiFetch } from "@/lib/api";
import { parseJSONSafe } from "@/lib/utils";
import type { ChapterDetailResponse } from "@/types";

function ChapterDetailContent() {
  const params = useParams();
  const chapterKey = String(params?.id || "");
  const [data, setData] = useState<ChapterDetailResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  const [highlightInput, setHighlightInput] = useState("");
  const [noteTitle, setNoteTitle] = useState("");
  const [noteBody, setNoteBody] = useState("");
  const [resTitle, setResTitle] = useState("");
  const [resURL, setResURL] = useState("");
  const [saving, setSaving] = useState(false);

  const loadChapter = useCallback(async () => {
    if (!chapterKey) return;
    try {
      const res = await apiFetch<ChapterDetailResponse>(
        `/api/v1/chapters/${chapterKey}`
      );
      setError("");
      setData(res);
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : "Failed to load chapter");
    } finally {
      setLoading(false);
    }
  }, [chapterKey]);

  useEffect(() => {
    void Promise.resolve().then(loadChapter);
  }, [loadChapter]);

  const toggleSection = async (sectionId: string, done: boolean) => {
    if (!data) return;
    await apiFetch(`/api/v1/chapters/${data.topic.id}/sections`, {
      method: "POST",
      body: JSON.stringify({ section_id: sectionId, completed: done }),
    });
    await loadChapter();
  };

  const addHighlight = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!data || !highlightInput.trim()) return;
    await apiFetch(`/api/v1/chapters/${data.topic.id}/sections`, {
      method: "POST",
      body: JSON.stringify({ highlight: highlightInput.trim() }),
    });
    setHighlightInput("");
    await loadChapter();
  };

  const toggleBookmark = async (entityType: string, entityId: string, label: string) => {
    await apiFetch("/api/v1/bookmarks/toggle", {
      method: "POST",
      body: JSON.stringify({ entity_type: entityType, entity_id: entityId, label }),
    });
    await loadChapter();
  };

  const markChapterCompleted = async (confidence: number) => {
    if (!data) return;
    setSaving(true);
    try {
      await apiFetch("/api/v1/progress", {
        method: "POST",
        body: JSON.stringify({
          topic_id: data.topic.id,
          status: "read",
          completion_percent: 100,
          confidence_rating: confidence,
          reason: "Completed chapter workspace",
        }),
      });
      await loadChapter();
    } finally {
      setSaving(false);
    }
  };

  const saveNote = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!data || !noteTitle.trim()) return;
    await apiFetch("/api/v1/notes", {
      method: "POST",
      body: JSON.stringify({
        topic_id: data.topic.id,
        chapter_id: data.chapter.id,
        title: noteTitle.trim(),
        content_markdown: noteBody,
        category: "personal_notes",
      }),
    });
    setNoteTitle("");
    setNoteBody("");
    await loadChapter();
  };

  const attachResource = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!data || !resTitle.trim()) return;
    await apiFetch(`/api/v1/chapters/${data.topic.id}/resources`, {
      method: "POST",
      body: JSON.stringify({
        title: resTitle.trim(),
        url: resURL.trim(),
        resource_type: "external_link",
      }),
    });
    setResTitle("");
    setResURL("");
    await loadChapter();
  };

  if (loading) {
    return (
      <AppShell title="Chapter Learning Workspace">
        <LoadingState label="Loading chapter module..." />
      </AppShell>
    );
  }

  if (error || !data) {
    return (
      <AppShell title="Chapter Learning Workspace">
        <ErrorBanner message={error || "Chapter not found"} onRetry={loadChapter} />
      </AppShell>
    );
  }

  const ch = data.chapter;
  const objectives = parseJSONSafe<string[]>(ch.learning_objectives_json, []);
  const definitions = parseJSONSafe<{ term: string; meaning: string }[]>(ch.definitions_json, []);
  const constProv = parseJSONSafe<string[]>(ch.constitutional_provisions_json, []);
  const articles = parseJSONSafe<{ article: string; summary: string }[]>(ch.important_articles_json, []);
  const judgments = parseJSONSafe<{ case: string; principle: string }[]>(ch.landmark_judgments_json, []);
  const committees = parseJSONSafe<string[]>(ch.important_committees_json, []);
  const personalities = parseJSONSafe<string[]>(ch.important_personalities_json, []);
  const related = parseJSONSafe<string[]>(ch.related_topics_json, []);
  const pyqs = parseJSONSafe<{ year: string; stage: string; question: string }[]>(ch.relevant_pyqs_json, []);
  const books = parseJSONSafe<{ title: string; type: string }[]>(ch.suggested_books_json, []);

  const completedSections = parseJSONSafe<string[]>(data.progress?.completed_sections_json, []);
  const highlights = parseJSONSafe<string[]>(data.progress?.highlights_json, []);
  const bookmarkedIds = data.bookmarked_ids || [];
  const papers = data.papers || [];
  const sections = data.sections || [];
  const resources = data.resources || [];
  const personalNotes = data.personal_notes || [];
  const practiceQuestions = data.practice_questions || [];
  const revisionHistory = data.revision_history || [];
  const isChapterBookmarked = bookmarkedIds.includes(ch.id);

  return (
    <AppShell
      title={ch.title}
      breadcrumbs={[
        { label: "My Syllabus", href: "/syllabus" },
        { label: data.subject.name },
        { label: ch.title },
      ]}
    >
      <div className="space-y-6">
        {/* Header Summary */}
        <Card className="space-y-4">
          <div className="flex flex-wrap items-start justify-between gap-3">
            <div className="space-y-1.5">
              <div className="flex flex-wrap items-center gap-2">
                <Badge tone="green">{data.subject.name}</Badge>
                <Badge tone="neutral">{ch.difficulty}</Badge>
                <Badge tone="neutral">{ch.estimated_minutes} mins</Badge>
                {papers.map((p) => (
                  <Badge key={p.id} tone="blue">
                    {p.name}
                  </Badge>
                ))}
              </div>
              <p className="text-sm text-[var(--muted)]">{ch.short_intro}</p>
            </div>
            <div className="flex flex-wrap items-center gap-2">
              <Button
                size="sm"
                variant="secondary"
                onClick={() => toggleBookmark("chapter", ch.id, ch.title)}
              >
                <Bookmark
                  className={`h-3.5 w-3.5 ${
                    isChapterBookmarked ? "fill-amber-400 text-amber-400" : ""
                  }`}
                />
                {isChapterBookmarked ? "Bookmarked" : "Bookmark"}
              </Button>
              <Button
                size="sm"
                disabled={saving}
                onClick={() => markChapterCompleted(data.progress?.confidence_rating || 4)}
              >
                <CheckCircle2 className="h-3.5 w-3.5" />
                Mark Chapter Completed
              </Button>
            </div>
          </div>

          <div className="flex flex-wrap items-center justify-between gap-4 border-t pt-3">
            <div className="flex items-center gap-3 flex-1 min-w-[200px]">
              <span className="text-xs text-[var(--muted)]">Reading Progress:</span>
              <div className="w-40">
                <ProgressBar value={data.progress?.completion_percent || 0} />
              </div>
              <span className="text-xs font-mono">
                {data.progress?.completion_percent || 0}% ({data.progress?.status || "not_started"})
              </span>
            </div>
            <div className="flex items-center gap-1.5 text-xs">
              <span className="text-[var(--muted)]">Confidence:</span>
              {[1, 2, 3, 4, 5].map((star) => (
                <button
                  key={star}
                  type="button"
                  onClick={() => markChapterCompleted(star)}
                  className="cursor-pointer"
                >
                  <Star
                    className={`h-4 w-4 ${
                      star <= (data.progress?.confidence_rating || 0)
                        ? "fill-amber-400 text-amber-400"
                        : "text-[var(--muted)]"
                    }`}
                  />
                </button>
              ))}
            </div>
          </div>
        </Card>

        <div className="grid gap-6 lg:grid-cols-3">
          {/* Main learning material */}
          <div className="space-y-4 lg:col-span-2">
            {ch.historical_background && (
              <Card className="space-y-2">
                <h2 className="text-sm font-semibold">Historical Background</h2>
                <p className="text-sm leading-relaxed text-[var(--muted)]">
                  {ch.historical_background}
                </p>
              </Card>
            )}

            <Card className="space-y-2">
              <h2 className="text-sm font-semibold">Detailed Conceptual Explanation</h2>
              <p className="text-sm leading-relaxed text-[var(--muted)]">
                {ch.conceptual_explanation}
              </p>
            </Card>

            {/* Sections */}
            <Card className="space-y-3">
              <h2 className="text-sm font-semibold">Chapter Sections</h2>
              {sections.map((sec) => {
                const isDone = completedSections.includes(sec.id);
                const isBm = bookmarkedIds.includes(sec.id);
                return (
                  <div
                    key={sec.id}
                    className="rounded-md border bg-[var(--surface-2)] p-3.5 space-y-2"
                  >
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <div className="flex items-center gap-2">
                        <input
                          type="checkbox"
                          checked={isDone}
                          onChange={(e) => toggleSection(sec.id, e.target.checked)}
                          className="h-4 w-4 accent-emerald-500 cursor-pointer"
                        />
                        <span className="text-sm font-semibold">{sec.title}</span>
                        <Badge tone="neutral">{sec.section_type}</Badge>
                        <span className="text-[11px] text-[var(--muted)]">
                          {sec.estimated_minutes}m
                        </span>
                      </div>
                      <button
                        type="button"
                        onClick={() => toggleBookmark("section", sec.id, sec.title)}
                        className="text-xs text-[var(--muted)] hover:text-amber-400 cursor-pointer"
                      >
                        <Bookmark
                          className={`h-3.5 w-3.5 ${
                            isBm ? "fill-amber-400 text-amber-400" : ""
                          }`}
                        />
                      </button>
                    </div>
                    <p className="text-xs leading-relaxed text-[var(--muted)] whitespace-pre-line">
                      {sec.content_markdown}
                    </p>
                  </div>
                );
              })}
            </Card>

            {/* Provisions, Articles, Judgments */}
            {(constProv.length > 0 || articles.length > 0 || judgments.length > 0) && (
              <Card className="space-y-4">
                {constProv.length > 0 && (
                  <div className="space-y-1.5">
                    <h3 className="text-sm font-semibold">Constitutional Provisions</h3>
                    <ul className="list-disc pl-5 text-xs text-[var(--muted)] space-y-1">
                      {constProv.map((p, i) => (
                        <li key={i}>{p}</li>
                      ))}
                    </ul>
                  </div>
                )}
                {articles.length > 0 && (
                  <div className="space-y-1.5">
                    <h3 className="text-sm font-semibold">Important Articles</h3>
                    <div className="grid gap-2 sm:grid-cols-2">
                      {articles.map((a, i) => (
                        <div key={i} className="rounded border bg-[var(--surface-2)] p-2.5 text-xs">
                          <p className="font-semibold text-emerald-400">{a.article}</p>
                          <p className="mt-0.5 text-[var(--muted)]">{a.summary}</p>
                        </div>
                      ))}
                    </div>
                  </div>
                )}
                {judgments.length > 0 && (
                  <div className="space-y-1.5">
                    <h3 className="text-sm font-semibold">Landmark Judgments</h3>
                    <div className="space-y-2">
                      {judgments.map((j, i) => (
                        <div key={i} className="rounded border bg-[var(--surface-2)] p-2.5 text-xs">
                          <p className="font-semibold">{j.case}</p>
                          <p className="mt-0.5 text-[var(--muted)]">{j.principle}</p>
                        </div>
                      ))}
                    </div>
                  </div>
                )}
              </Card>
            )}

            {/* Prelims, Mains & PYQs */}
            <Card className="space-y-3">
              <h2 className="text-sm font-semibold">Prelims & Mains Exam Focus</h2>
              <div className="rounded border bg-[var(--surface-2)] p-3 text-xs space-y-1">
                <p className="font-semibold text-blue-400">Prelims-Specific Information</p>
                <p className="text-[var(--muted)]">{ch.prelims_notes}</p>
              </div>
              <div className="rounded border bg-[var(--surface-2)] p-3 text-xs space-y-1">
                <p className="font-semibold text-amber-400">Mains Analytical Dimensions</p>
                <p className="text-[var(--muted)]">{ch.mains_dimensions}</p>
              </div>
              {pyqs.length > 0 && (
                <div className="space-y-1.5">
                  <p className="text-xs font-semibold">Relevant PYQs</p>
                  {pyqs.map((q, i) => (
                    <div key={i} className="rounded border bg-[var(--surface-2)] p-2.5 text-xs">
                      <Badge tone="amber">{q.year} · {q.stage}</Badge>
                      <p className="mt-1 text-[var(--muted)]">{q.question}</p>
                    </div>
                  ))}
                </div>
              )}
              {practiceQuestions.length > 0 && (
                <div className="pt-2">
                  <Link href={`/practice?topic_id=${data.topic.id}`}>
                    <Button size="sm">
                      Practice {practiceQuestions.length} Chapter MCQs
                    </Button>
                  </Link>
                </div>
              )}
            </Card>
          </div>

          {/* Right Rail: Objectives, Definitions, Committees, Highlights, Notes, Resources, Revision History */}
          <div className="space-y-4">
            {objectives.length > 0 && (
              <Card className="space-y-2">
                <h3 className="text-sm font-semibold">Learning Objectives</h3>
                <ul className="list-disc pl-4 text-xs text-[var(--muted)] space-y-1">
                  {objectives.map((o, i) => (
                    <li key={i}>{o}</li>
                  ))}
                </ul>
              </Card>
            )}

            {definitions.length > 0 && (
              <Card className="space-y-2">
                <h3 className="text-sm font-semibold">Important Definitions</h3>
                {definitions.map((d, i) => (
                  <div key={i} className="text-xs border-b pb-2 last:border-b-0">
                    <p className="font-semibold">{d.term}</p>
                    <p className="text-[var(--muted)]">{d.meaning}</p>
                  </div>
                ))}
              </Card>
            )}

            {(committees.length > 0 || personalities.length > 0 || related.length > 0) && (
              <Card className="space-y-3 text-xs">
                {committees.length > 0 && (
                  <div>
                    <p className="font-semibold mb-1">Important Committees</p>
                    <ul className="list-disc pl-4 text-[var(--muted)]">
                      {committees.map((c, i) => (
                        <li key={i}>{c}</li>
                      ))}
                    </ul>
                  </div>
                )}
                {personalities.length > 0 && (
                  <div>
                    <p className="font-semibold mb-1">Key Personalities</p>
                    <p className="text-[var(--muted)]">{personalities.join(", ")}</p>
                  </div>
                )}
                {related.length > 0 && (
                  <div>
                    <p className="font-semibold mb-1">Related Topics</p>
                    <div className="flex flex-wrap gap-1">
                      {related.map((r, i) => (
                        <Badge key={i} tone="neutral">{r}</Badge>
                      ))}
                    </div>
                  </div>
                )}
              </Card>
            )}

            {/* Highlights */}
            <Card className="space-y-2">
              <div className="flex items-center gap-1.5 text-sm font-semibold">
                <Highlighter className="h-4 w-4 text-amber-400" />
                <span>Saved Highlights</span>
              </div>
              {highlights.map((hl, i) => (
                <p key={i} className="rounded bg-amber-500/10 border border-amber-500/20 p-2 text-xs">
                  {hl}
                </p>
              ))}
              <form onSubmit={addHighlight} className="flex gap-1.5">
                <Input
                  placeholder="Highlight a key point..."
                  value={highlightInput}
                  onChange={(e) => setHighlightInput(e.target.value)}
                />
                <Button type="submit" size="sm">Save</Button>
              </form>
            </Card>

            {/* Personal Notes */}
            <Card className="space-y-3">
              <h3 className="text-sm font-semibold">Personal Chapter Notes</h3>
              {personalNotes.map((n) => (
                <div key={n.id} className="rounded border bg-[var(--surface-2)] p-2 text-xs">
                  <p className="font-semibold">{n.title}</p>
                  <p className="mt-0.5 text-[var(--muted)] whitespace-pre-line">
                    {n.content_markdown}
                  </p>
                </div>
              ))}
              <form onSubmit={saveNote} className="space-y-2">
                <Input
                  placeholder="Note title..."
                  value={noteTitle}
                  onChange={(e) => setNoteTitle(e.target.value)}
                />
                <Textarea
                  rows={3}
                  placeholder="Write concise revision points..."
                  value={noteBody}
                  onChange={(e) => setNoteBody(e.target.value)}
                />
                <Button type="submit" size="sm" className="w-full">
                  <Plus className="h-3.5 w-3.5" />
                  Add Chapter Note
                </Button>
              </form>
            </Card>

            {/* Books & Resources */}
            <Card className="space-y-2">
              <h3 className="text-sm font-semibold">Suggested Books & Resources</h3>
              <ul className="space-y-1 text-xs text-[var(--muted)]">
                {books.map((b, i) => (
                  <li key={i}>• {b.title} ({b.type})</li>
                ))}
                {resources.map((r) => (
                  <li key={r.id} className="flex items-center justify-between">
                    <span>• {r.title}</span>
                    {r.url && (
                      <a
                        href={r.url}
                        target="_blank"
                        rel="noreferrer"
                        className="text-emerald-400"
                      >
                        <ExternalLink className="h-3 w-3" />
                      </a>
                    )}
                  </li>
                ))}
              </ul>
              <form onSubmit={attachResource} className="space-y-2 border-t pt-2">
                <Input
                  placeholder="Attach resource title..."
                  value={resTitle}
                  onChange={(e) => setResTitle(e.target.value)}
                />
                <Input
                  placeholder="Optional URL (https://...)"
                  value={resURL}
                  onChange={(e) => setResURL(e.target.value)}
                />
                <Button type="submit" size="sm" variant="secondary" className="w-full">
                  Attach Personal Resource
                </Button>
              </form>
            </Card>

            {/* Revision History */}
            <Card className="space-y-2">
              <h3 className="text-sm font-semibold">Revision History</h3>
              {revisionHistory.length === 0 ? (
                <p className="text-xs text-[var(--muted)]">No completed revisions yet.</p>
              ) : (
                revisionHistory.map((rh) => (
                  <div key={rh.id} className="rounded border bg-[var(--surface-2)] p-2 text-xs">
                    <div className="flex justify-between">
                      <span className="font-semibold">Rev #{rh.revision_number}</span>
                      <span>Confidence {rh.confidence_level}/5</span>
                    </div>
                    <p className="text-[11px] text-[var(--muted)]">
                      Next interval: {rh.next_interval_days}d · {rh.completed_at.slice(0, 10)}
                    </p>
                  </div>
                ))
              )}
            </Card>
          </div>
        </div>
      </div>
    </AppShell>
  );
}

export default function ChapterDetailPage() {
  return (
    <Suspense fallback={<LoadingState label="Loading chapter..." />}>
      <ChapterDetailContent />
    </Suspense>
  );
}
