"use client";

import React, { useCallback, useEffect, useState } from "react";
import { Clock, Play, Plus } from "lucide-react";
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
} from "@/components/ui/primitives";
import { apiFetch } from "@/lib/api";
import { formatTimer } from "@/lib/utils";
import type { QuestionDTO, QuizAttempt, SubjectNode } from "@/types";

interface MockTest {
  id: string;
  title: string;
  description: string;
  exam_stage: string;
  duration_minutes: number;
  total_questions: number;
}

interface MockAttempt {
  id: string;
  mock_test_id: string;
  status: string;
  score: number;
  max_score: number;
  accuracy_percent: number;
  started_at: string;
}

export default function MockTestsPage() {
  const [mocks, setMocks] = useState<MockTest[]>([]);
  const [history, setHistory] = useState<MockAttempt[]>([]);
  const [subjects, setSubjects] = useState<SubjectNode[]>([]);

  const [newTitle, setNewTitle] = useState("");
  const [newSubj, setNewSubj] = useState("");
  const [newMins, setNewMins] = useState(20);
  const [newQCount, setNewQCount] = useState(10);

  const [running, setRunning] = useState<{
    mockAttemptId: string;
    mockTitle: string;
    questions: QuestionDTO[];
    remainingSec: number;
  } | null>(null);
  const [answers, setAnswers] = useState<Record<string, string[]>>({});
  const [scorecard, setScorecard] = useState<{
    mock_attempt: MockAttempt;
    result: { attempt: QuizAttempt };
  } | null>(null);

  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  const loadData = useCallback(async () => {
    try {
      const [m, h, s] = await Promise.all([
        apiFetch<MockTest[]>("/api/v1/mock-tests"),
        apiFetch<MockAttempt[]>("/api/v1/mock-tests/history"),
        apiFetch<SubjectNode[]>("/api/v1/syllabus/subjects"),
      ]);
      setError("");
      setMocks(m || []);
      setHistory(h || []);
      setSubjects(s || []);
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : "Failed to load mock tests");
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void Promise.resolve().then(loadData);
  }, [loadData]);

  const submitMock = useCallback(async () => {
    if (!running) return;
    const res = await apiFetch<{
      mock_attempt: MockAttempt;
      result: { attempt: QuizAttempt };
    }>(`/api/v1/mock-tests/${running.mockAttemptId}/submit`, {
      method: "POST",
      body: JSON.stringify({
        responses: running.questions.map((q) => ({
          question_id: q.id,
          selected_option_ids: answers[q.id] || [],
        })),
      }),
    });
    setRunning(null);
    setScorecard(res);
    loadData();
  }, [running, answers, loadData]);

  useEffect(() => {
    if (!running) return;
    const id = setInterval(() => {
      setRunning((prev) => {
        if (!prev) return null;
        if (prev.remainingSec <= 1) {
          submitMock();
          return null;
        }
        return { ...prev, remainingSec: prev.remainingSec - 1 };
      });
    }, 1000);
    return () => clearInterval(id);
  }, [running, submitMock]);

  const startMock = async (mockId: string) => {
    setScorecard(null);
    setAnswers({});
    const res = await apiFetch<{
      mock_attempt: MockAttempt;
      mock_test: MockTest;
      quiz: { questions: QuestionDTO[] };
    }>(`/api/v1/mock-tests/${mockId}/start`, { method: "POST" });
    setRunning({
      mockAttemptId: res.mock_attempt.id,
      mockTitle: res.mock_test.title,
      questions: res.quiz.questions,
      remainingSec: res.mock_test.duration_minutes * 60,
    });
  };

  const createMock = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!newTitle.trim()) return;
    await apiFetch("/api/v1/mock-tests", {
      method: "POST",
      body: JSON.stringify({
        title: newTitle.trim(),
        subject_id: newSubj,
        duration_minutes: Number(newMins),
        question_count: Number(newQCount),
        exam_stage: "prelims",
      }),
    });
    setNewTitle("");
    await loadData();
  };

  return (
    <AppShell
      title="Mock Test Arena"
      breadcrumbs={[{ label: "Overview", href: "/dashboard" }, { label: "Mock Tests" }]}
    >
      {loading ? (
        <LoadingState label="Loading mock tests..." />
      ) : error ? (
        <ErrorBanner message={error} onRetry={loadData} />
      ) : running ? (
        <div className="space-y-4">
          <Card className="flex items-center justify-between sticky top-16 z-20">
            <div>
              <h2 className="text-sm font-semibold">{running.mockTitle}</h2>
              <p className="text-xs text-[var(--muted)]">
                Auto-submits when timer reaches 00:00:00
              </p>
            </div>
            <div className="flex items-center gap-3">
              <Badge tone="amber">
                <Clock className="h-3.5 w-3.5" />
                {formatTimer(running.remainingSec)}
              </Badge>
              <Button onClick={submitMock}>Submit Mock</Button>
            </div>
          </Card>

          {running.questions.map((q, idx) => (
            <Card key={q.id} className="space-y-2.5">
              <p className="text-sm font-medium">
                Q{idx + 1}. {q.prompt}
              </p>
              <div className="space-y-1.5">
                {q.options.map((o) => {
                  const chosen = (answers[q.id] || []).includes(o.id);
                  return (
                    <button
                      key={o.id}
                      type="button"
                      onClick={() => setAnswers((p) => ({ ...p, [q.id]: [o.id] }))}
                      className={`flex w-full items-center gap-2 rounded border px-3 py-2 text-left text-xs cursor-pointer ${
                        chosen
                          ? "border-emerald-500 bg-emerald-500/15"
                          : "bg-[var(--surface-2)]"
                      }`}
                    >
                      <strong>{o.option_label}.</strong>
                      <span>{o.option_text}</span>
                    </button>
                  );
                })}
              </div>
            </Card>
          ))}
        </div>
      ) : (
        <div className="space-y-6">
          {scorecard && (
            <Card className="border-emerald-500/40 space-y-2">
              <h2 className="text-sm font-semibold text-emerald-400">
                Mock Test Completed
              </h2>
              <p className="text-xs text-[var(--muted)]">
                Score: <strong>{scorecard.mock_attempt.score.toFixed(2)}</strong> /{" "}
                {scorecard.mock_attempt.max_score} · Accuracy:{" "}
                <strong>{scorecard.mock_attempt.accuracy_percent.toFixed(1)}%</strong> ·
                Status: {scorecard.mock_attempt.status}
              </p>
            </Card>
          )}

          <div className="grid gap-4 md:grid-cols-2">
            {mocks.map((m) => (
              <Card key={m.id} className="flex flex-col justify-between space-y-3">
                <div className="space-y-1">
                  <div className="flex items-center justify-between">
                    <Badge tone="blue">{m.exam_stage}</Badge>
                    <span className="text-xs text-[var(--muted)]">
                      {m.total_questions} Qs · {m.duration_minutes} mins
                    </span>
                  </div>
                  <h3 className="text-sm font-semibold pt-1">{m.title}</h3>
                  <p className="text-xs text-[var(--muted)]">{m.description}</p>
                </div>
                <Button size="sm" onClick={() => startMock(m.id)}>
                  <Play className="h-3.5 w-3.5" />
                  Start Timed Mock
                </Button>
              </Card>
            ))}
          </div>

          <Card className="space-y-3">
            <h2 className="text-sm font-semibold">Create Custom Mock Test</h2>
            <form onSubmit={createMock} className="grid gap-3 sm:grid-cols-4">
              <Input
                placeholder="Custom Mock Title"
                value={newTitle}
                onChange={(e) => setNewTitle(e.target.value)}
              />
              <Select value={newSubj} onChange={(e) => setNewSubj(e.target.value)}>
                <option value="">All Subjects</option>
                {subjects.map((s) => (
                  <option key={s.id} value={s.id}>
                    {s.name}
                  </option>
                ))}
              </Select>
              <Input
                type="number"
                min={5}
                max={180}
                value={newMins}
                onChange={(e) => setNewMins(Number(e.target.value))}
                placeholder="Minutes"
              />
              <div className="flex gap-2">
                <Input
                  type="number"
                  min={5}
                  max={50}
                  value={newQCount}
                  onChange={(e) => setNewQCount(Number(e.target.value))}
                  className="w-20"
                />
                <Button type="submit" className="flex-1">
                  <Plus className="h-3.5 w-3.5" />
                  Create
                </Button>
              </div>
            </form>
          </Card>

          <Card className="space-y-3">
            <h2 className="text-sm font-semibold">Mock Attempt History</h2>
            {history.length === 0 ? (
              <EmptyState
                title="No mock attempts yet"
                description="Take any timed mock test above to track UPSC Prelims readiness."
              />
            ) : (
              history.map((h) => (
                <div
                  key={h.id}
                  className="flex items-center justify-between rounded border bg-[var(--surface-2)] p-3 text-xs"
                >
                  <div>
                    <p className="font-semibold">Attempt {h.started_at.slice(0, 10)}</p>
                    <p className="text-[var(--muted)]">
                      Score: {h.score.toFixed(2)}/{h.max_score} · Status: {h.status}
                    </p>
                  </div>
                  <Badge tone={h.accuracy_percent >= 65 ? "green" : "amber"}>
                    {h.accuracy_percent.toFixed(1)}%
                  </Badge>
                </div>
              ))
            )}
          </Card>
        </div>
      )}
    </AppShell>
  );
}
