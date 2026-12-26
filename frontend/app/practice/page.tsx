"use client";

import React, { useCallback, useEffect, useState } from "react";
import { Bookmark, CheckCircle2, Play, XCircle } from "lucide-react";
import { AppShell } from "@/components/layout/AppShell";
import {
  Badge,
  Button,
  Card,
  EmptyState,
  ErrorBanner,
  LoadingState,
  Select,
} from "@/components/ui/primitives";
import { apiFetch } from "@/lib/api";
import type { QuestionDTO, QuizAttempt, SubjectNode } from "@/types";

interface ActiveQuiz {
  attempt: QuizAttempt;
  questions: QuestionDTO[];
}

interface QuizResult {
  attempt: QuizAttempt;
  responses: {
    question_id: string;
    selected_option_ids_json: string;
    is_correct: boolean;
    is_attempted: boolean;
  }[];
  questions: QuestionDTO[];
  avg_time_per_question_sec: number;
  topic_breakdown: { topic_id: string; title: string; total: number; correct: number; accuracy: number }[];
}

export default function PracticePage() {
  const [subjects, setSubjects] = useState<SubjectNode[]>([]);
  const [history, setHistory] = useState<QuizAttempt[]>([]);
  const [mode, setMode] = useState("practice");
  const [subjectId, setSubjectId] = useState("");
  const [count, setCount] = useState(5);

  const [activeQuiz, setActiveQuiz] = useState<ActiveQuiz | null>(null);
  const [answers, setAnswers] = useState<Record<string, string[]>>({});
  const [bookmarks, setBookmarks] = useState<Record<string, boolean>>({});
  const [elapsedSec, setElapsedSec] = useState(0);
  const [result, setResult] = useState<QuizResult | null>(null);

  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  const loadInit = useCallback(async () => {
    try {
      const [subs, hist] = await Promise.all([
        apiFetch<SubjectNode[]>("/api/v1/syllabus/subjects"),
        apiFetch<QuizAttempt[]>("/api/v1/quizzes/history"),
      ]);
      setError("");
      setSubjects(subs || []);
      setHistory(hist || []);
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : "Failed to load practice arena");
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void Promise.resolve().then(loadInit);
  }, [loadInit]);

  useEffect(() => {
    if (!activeQuiz) return;
    const t = setInterval(() => setElapsedSec((s) => s + 1), 1000);
    return () => clearInterval(t);
  }, [activeQuiz]);

  const startQuiz = async () => {
    setError("");
    setResult(null);
    setAnswers({});
    setBookmarks({});
    setElapsedSec(0);
    try {
      const res = await apiFetch<ActiveQuiz>("/api/v1/quizzes", {
        method: "POST",
        body: JSON.stringify({
          mode,
          ...(subjectId ? { subject_id: subjectId } : {}),
          count: Number(count),
        }),
      });
      setActiveQuiz(res);
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : "Could not start quiz");
    }
  };

  const selectOption = (q: QuestionDTO, optId: string) => {
    setAnswers((prev) => {
      if (q.question_type === "multiple_choice") {
        const cur = prev[q.id] || [];
        return {
          ...prev,
          [q.id]: cur.includes(optId) ? cur.filter((x) => x !== optId) : [...cur, optId],
        };
      }
      return { ...prev, [q.id]: [optId] };
    });
  };

  const submitQuiz = async () => {
    if (!activeQuiz) return;
    const payload = {
      time_taken_seconds: elapsedSec,
      responses: activeQuiz.questions.map((q) => ({
        question_id: q.id,
        selected_option_ids: answers[q.id] || [],
        is_bookmarked: !!bookmarks[q.id],
        time_spent_seconds: Math.max(1, Math.floor(elapsedSec / activeQuiz.questions.length)),
      })),
    };
    const res = await apiFetch<QuizResult>(
      `/api/v1/quizzes/${activeQuiz.attempt.id}/submit`,
      {
        method: "POST",
        body: JSON.stringify(payload),
      }
    );
    setActiveQuiz(null);
    setResult(res);
    loadInit();
  };

  return (
    <AppShell
      title="MCQ Practice & PYQ Arena"
      breadcrumbs={[{ label: "Overview", href: "/dashboard" }, { label: "Practice Arena" }]}
    >
      {loading ? (
        <LoadingState label="Loading question bank..." />
      ) : error ? (
        <ErrorBanner message={error} onRetry={loadInit} />
      ) : activeQuiz ? (
        <div className="space-y-4">
          <Card className="flex flex-wrap items-center justify-between gap-2 sticky top-16 z-20">
            <div>
              <h2 className="text-sm font-semibold">{activeQuiz.attempt.title}</h2>
              <p className="text-xs text-[var(--muted)]">
                Answered {Object.values(answers).filter((a) => a.length > 0).length}/
                {activeQuiz.questions.length} · Elapsed: {elapsedSec}s
              </p>
            </div>
            <Button onClick={submitQuiz}>Submit Quiz</Button>
          </Card>

          {activeQuiz.questions.map((q, idx) => (
            <Card key={q.id} className="space-y-3">
              <div className="flex items-start justify-between gap-2">
                <div className="space-y-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <Badge tone="neutral">Q{idx + 1}</Badge>
                    <Badge tone="blue">{q.question_type.replace("_", " ")}</Badge>
                    {q.is_pyq && q.pyq_year && (
                      <Badge tone="amber">UPSC PYQ {q.pyq_year}</Badge>
                    )}
                  </div>
                  <p className="text-sm whitespace-pre-line pt-1">{q.prompt}</p>
                  {q.assertion_text && (
                    <div className="rounded bg-[var(--surface-2)] p-2.5 text-xs space-y-1">
                      <p><strong>Assertion (A):</strong> {q.assertion_text}</p>
                      <p><strong>Reason (R):</strong> {q.reason_text}</p>
                    </div>
                  )}
                </div>
                <button
                  type="button"
                  onClick={() =>
                    setBookmarks((p) => ({ ...p, [q.id]: !p[q.id] }))
                  }
                  className="cursor-pointer"
                  title="Bookmark question"
                >
                  <Bookmark
                    className={`h-4 w-4 ${
                      bookmarks[q.id] ? "fill-amber-400 text-amber-400" : "text-[var(--muted)]"
                    }`}
                  />
                </button>
              </div>
              <div className="space-y-2">
                {q.options.map((opt) => {
                  const chosen = (answers[q.id] || []).includes(opt.id);
                  return (
                    <button
                      key={opt.id}
                      type="button"
                      onClick={() => selectOption(q, opt.id)}
                      className={`flex w-full items-center gap-2.5 rounded-md border px-3 py-2 text-left text-xs cursor-pointer transition-colors ${
                        chosen
                          ? "border-emerald-500 bg-emerald-500/15"
                          : "bg-[var(--surface-2)] hover:border-[var(--muted)]"
                      }`}
                    >
                      <span className="font-mono font-bold">{opt.option_label}.</span>
                      <span>{opt.option_text}</span>
                    </button>
                  );
                })}
              </div>
            </Card>
          ))}
        </div>
      ) : result ? (
        <div className="space-y-5">
          <Card className="space-y-3">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div>
                <h2 className="text-base font-semibold">Quiz Scorecard: {result.attempt.title}</h2>
                <p className="text-xs text-[var(--muted)]">
                  Avg time/question: {result.avg_time_per_question_sec.toFixed(1)}s
                </p>
              </div>
              <Button onClick={() => setResult(null)}>Back to Practice Builder</Button>
            </div>
            <div className="grid gap-3 sm:grid-cols-4 text-xs">
              <div className="rounded border bg-[var(--surface-2)] p-3">
                <span className="text-[var(--muted)]">Score</span>
                <p className="text-lg font-bold">
                  {result.attempt.score.toFixed(2)} / {result.attempt.max_score}
                </p>
              </div>
              <div className="rounded border bg-[var(--surface-2)] p-3">
                <span className="text-[var(--muted)]">Accuracy</span>
                <p className="text-lg font-bold text-emerald-400">
                  {result.attempt.accuracy_percent.toFixed(1)}%
                </p>
              </div>
              <div className="rounded border bg-[var(--surface-2)] p-3">
                <span className="text-[var(--muted)]">Correct / Wrong</span>
                <p className="text-lg font-bold">
                  {result.attempt.correct_count} / {result.attempt.incorrect_count}
                </p>
              </div>
              <div className="rounded border bg-[var(--surface-2)] p-3">
                <span className="text-[var(--muted)]">Unattempted</span>
                <p className="text-lg font-bold">{result.attempt.unattempted_count}</p>
              </div>
            </div>
          </Card>

          {result.questions.map((q, idx) => {
            const resp = result.responses.find((r) => r.question_id === q.id);
            return (
              <Card key={q.id} className="space-y-2.5">
                <div className="flex items-center justify-between">
                  <span className="text-xs font-semibold">Q{idx + 1}</span>
                  {resp?.is_attempted ? (
                    resp.is_correct ? (
                      <Badge tone="green">
                        <CheckCircle2 className="h-3 w-3" /> Correct
                      </Badge>
                    ) : (
                      <Badge tone="red">
                        <XCircle className="h-3 w-3" /> Incorrect
                      </Badge>
                    )
                  ) : (
                    <Badge tone="neutral">Unattempted</Badge>
                  )}
                </div>
                <p className="text-sm whitespace-pre-line">{q.prompt}</p>
                <div className="space-y-1">
                  {q.options.map((o) => (
                    <div
                      key={o.id}
                      className={`rounded border px-3 py-1.5 text-xs ${
                        o.is_correct
                          ? "border-emerald-500/50 bg-emerald-500/15"
                          : "bg-[var(--surface-2)]"
                      }`}
                    >
                      <strong>{o.option_label}.</strong> {o.option_text}
                    </div>
                  ))}
                </div>
                <p className="rounded bg-[var(--surface-2)] p-2.5 text-xs text-[var(--muted)]">
                  <strong>Explanation:</strong> {q.explanation}{" "}
                  {q.source_reference && `(${q.source_reference})`}
                </p>
              </Card>
            );
          })}
        </div>
      ) : (
        <div className="space-y-6">
          <Card className="space-y-4">
            <h2 className="text-sm font-semibold">Configure Practice Quiz</h2>
            <div className="grid gap-3 sm:grid-cols-4">
              <Select value={mode} onChange={(e) => setMode(e.target.value)}>
                <option value="practice">Mixed Practice</option>
                <option value="pyq">Verified UPSC PYQs Only</option>
                <option value="subject">Subject-wise Quiz</option>
                <option value="timed">Timed Drill</option>
              </Select>
              <Select value={subjectId} onChange={(e) => setSubjectId(e.target.value)}>
                <option value="">All Subjects</option>
                {subjects.map((s) => (
                  <option key={s.id} value={s.id}>
                    {s.name}
                  </option>
                ))}
              </Select>
              <Select
                value={String(count)}
                onChange={(e) => setCount(Number(e.target.value))}
              >
                <option value="5">5 Questions</option>
                <option value="10">10 Questions</option>
                <option value="20">20 Questions</option>
              </Select>
              <Button onClick={startQuiz}>
                <Play className="h-3.5 w-3.5" />
                Start Quiz
              </Button>
            </div>
          </Card>

          <Card className="space-y-3">
            <h2 className="text-sm font-semibold">Quiz Attempt History</h2>
            {history.length === 0 ? (
              <EmptyState
                title="No quizzes attempted yet"
                description="Start a PYQ or subject quiz above to track accuracy and topic mastery."
              />
            ) : (
              <div className="space-y-2">
                {history.map((h) => (
                  <div
                    key={h.id}
                    className="flex flex-wrap items-center justify-between gap-2 rounded border bg-[var(--surface-2)] p-3 text-xs"
                  >
                    <div>
                      <p className="font-semibold">{h.title}</p>
                      <p className="text-[var(--muted)]">
                        {h.started_at.slice(0, 10)} · {h.correct_count}/{h.total_questions}{" "}
                        correct · Score {h.score.toFixed(2)}/{h.max_score}
                      </p>
                    </div>
                    <Badge tone={h.accuracy_percent >= 65 ? "green" : "amber"}>
                      {h.accuracy_percent.toFixed(1)}% Accuracy
                    </Badge>
                  </div>
                ))}
              </div>
            )}
          </Card>
        </div>
      )}
    </AppShell>
  );
}
