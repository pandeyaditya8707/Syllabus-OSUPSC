"use client";

import React, { useCallback, useEffect, useState } from "react";
import { Check, Save, Sparkles } from "lucide-react";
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
import { parseJSONSafe } from "@/lib/utils";
import type { PaperNode, TopicNode } from "@/types";

interface SubmissionItem {
  submission: {
    id: string;
    paper_id?: string;
    topic_id?: string;
    question_text: string;
    answer_text: string;
    word_count: number;
    time_spent_seconds: number;
    status: string;
    submitted_at?: string;
    updated_at: string;
  };
  evaluation?: {
    evaluator_type: string;
    overall_score: number;
    max_score: number;
    relevance_score: number;
    structure_score: number;
    content_depth_score: number;
    feedback_json: string;
    disclaimer: string;
  };
  evaluation_error?: string;
}

export default function AnswerWritingPage() {
  const [papers, setPapers] = useState<PaperNode[]>([]);
  const [topics, setTopics] = useState<TopicNode[]>([]);
  const [submissions, setSubmissions] = useState<SubmissionItem[]>([]);

  const [paperId, setPaperId] = useState("");
  const [topicId, setTopicId] = useState("");
  const [questionText, setQuestionText] = useState("");
  const [answerText, setAnswerText] = useState("");
  const [draftId, setDraftId] = useState("");
  const [elapsedSec, setElapsedSec] = useState(0);
  const [timerActive, setTimerActive] = useState(false);

  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [generatingPrompt, setGeneratingPrompt] = useState(false);
  const [error, setError] = useState("");

  const loadData = useCallback(async () => {
    try {
      const [p, t, s] = await Promise.all([
        apiFetch<PaperNode[]>("/api/v1/syllabus/papers"),
        apiFetch<TopicNode[]>("/api/v1/topics"),
        apiFetch<SubmissionItem[]>("/api/v1/answers"),
      ]);
      setError("");
      setPapers((p || []).filter((x) => x.stage_code === "mains"));
      setTopics(t || []);
      setSubmissions(s || []);
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : "Failed to load answer workspace");
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void Promise.resolve().then(loadData);
  }, [loadData]);

  useEffect(() => {
    if (!timerActive) return;
    const id = setInterval(() => setElapsedSec((s) => s + 1), 1000);
    return () => clearInterval(id);
  }, [timerActive]);

  const wordCount = answerText.trim()
    ? answerText.trim().split(/\s+/).length
    : 0;

  const generateDynamicPrompt = async (words: 150 | 250) => {
    setGeneratingPrompt(true);
    setError("");
    try {
      const res = await apiFetch<{ question: string }>("/api/v1/ai/answer-prompt", {
        method: "POST",
        body: JSON.stringify({
          paper_id: paperId || undefined,
          topic_id: topicId || undefined,
          words,
        }),
      });
      setQuestionText(res.question);
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : "Could not generate Mains prompt");
    } finally {
      setGeneratingPrompt(false);
    }
  };

  const saveOrSubmit = async (submit: boolean, evaluate: boolean) => {
    setError("");
    setBusy(true);
    try {
      const res = await apiFetch<SubmissionItem>("/api/v1/answers", {
        method: "POST",
        body: JSON.stringify({
          id: draftId || undefined,
          paper_id: paperId || null,
          topic_id: topicId || null,
          question_text: questionText,
          answer_text: answerText,
          time_spent_seconds: elapsedSec,
          submit,
          evaluate,
        }),
      });
      if (res.evaluation_error) {
        setError(res.evaluation_error);
      }
      setDraftId(submit ? "" : res.submission.id);
      if (submit) {
        setAnswerText("");
        setTimerActive(false);
        setElapsedSec(0);
      }
      await loadData();
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : "Failed to save answer");
    } finally {
      setBusy(false);
    }
  };

  return (
    <AppShell
      title="Mains Answer-Writing Workspace"
      breadcrumbs={[{ label: "Overview", href: "/dashboard" }, { label: "Answer Writing" }]}
    >
      {loading ? (
        <LoadingState label="Loading Mains answer workspace..." />
      ) : (
        <div className="space-y-6">
          {error && <ErrorBanner message={error} />}

          <Card className="space-y-4">
            <div className="grid gap-3 sm:grid-cols-3">
              <Select value={paperId} onChange={(e) => setPaperId(e.target.value)}>
                <option value="">Select Mains Paper</option>
                {papers.map((p) => (
                  <option key={p.id} value={p.id}>
                    {p.name}
                  </option>
                ))}
              </Select>
              <Select value={topicId} onChange={(e) => setTopicId(e.target.value)}>
                <option value="">Select Topic (Optional)</option>
                {topics.map((t) => (
                  <option key={t.id} value={t.id}>
                    {t.title}
                  </option>
                ))}
              </Select>
              <div className="flex gap-2">
                <Button
                  type="button"
                  size="sm"
                  variant="secondary"
                  className="flex-1"
                  disabled={generatingPrompt}
                  onClick={() => generateDynamicPrompt(150)}
                >
                  <Sparkles className="h-3.5 w-3.5" />
                  AI 150w Prompt
                </Button>
                <Button
                  type="button"
                  size="sm"
                  variant="secondary"
                  className="flex-1"
                  disabled={generatingPrompt}
                  onClick={() => generateDynamicPrompt(250)}
                >
                  <Sparkles className="h-3.5 w-3.5" />
                  AI 250w Prompt
                </Button>
              </div>
            </div>

            <div className="space-y-1">
              <label className="text-xs font-medium">Mains Question</label>
              <Input
                placeholder="Enter a UPSC Mains question or generate one live with AI above..."
                value={questionText}
                onChange={(e) => setQuestionText(e.target.value)}
              />
            </div>

            <div className="space-y-1.5">
              <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
                <span className="font-medium">Your Answer</span>
                <div className="flex items-center gap-3 text-[var(--muted)]">
                  <span>Words: <strong>{wordCount}</strong></span>
                  <span>Time: <strong>{Math.floor(elapsedSec / 60)}m {elapsedSec % 60}s</strong></span>
                  <Button
                    size="sm"
                    variant="secondary"
                    onClick={() => setTimerActive((t) => !t)}
                  >
                    {timerActive ? "Pause Timer" : "Start Timer"}
                  </Button>
                </div>
              </div>
              <Textarea
                rows={10}
                placeholder="Structure: Introduction -> Body (subheadings, articles, data, examples) -> Conclusion..."
                value={answerText}
                onChange={(e) => {
                  if (!timerActive && e.target.value.length > 0) setTimerActive(true);
                  setAnswerText(e.target.value);
                }}
              />
            </div>

            <div className="flex flex-wrap justify-end gap-2">
              <Button
                variant="secondary"
                disabled={busy}
                onClick={() => saveOrSubmit(false, false)}
              >
                <Save className="h-3.5 w-3.5" />
                Save Draft
              </Button>
              <Button
                variant="secondary"
                disabled={busy}
                onClick={() => saveOrSubmit(true, false)}
              >
                <Check className="h-3.5 w-3.5" />
                Submit Answer
              </Button>
              <Button disabled={busy} onClick={() => saveOrSubmit(true, true)}>
                <Sparkles className="h-3.5 w-3.5" />
                Submit & Live AI Evaluation
              </Button>
            </div>
          </Card>

          <Card className="space-y-3">
            <h2 className="text-sm font-semibold">Previous Answers & Live Evaluations</h2>
            {submissions.length === 0 ? (
              <EmptyState
                title="No Mains answers saved yet"
                description="Generate a live question with AI or type any UPSC Mains question above."
              />
            ) : (
              <div className="space-y-3">
                {submissions.map((item) => {
                  const fb = parseJSONSafe<{
                    introduction?: string;
                    body?: string;
                    conclusion?: string;
                    missing_arguments?: string[];
                    suggestions?: string[];
                  }>(item.evaluation?.feedback_json, {});
                  return (
                    <div
                      key={item.submission.id}
                      className="rounded-md border bg-[var(--surface-2)] p-3.5 space-y-2 text-xs"
                    >
                      <div className="flex flex-wrap items-center justify-between gap-2">
                        <span className="font-semibold">
                          {item.submission.question_text}
                        </span>
                        <div className="flex items-center gap-2">
                          <Badge tone="neutral">{item.submission.word_count} words</Badge>
                          <Badge
                            tone={
                              item.submission.status === "evaluated"
                                ? "green"
                                : item.submission.status === "submitted"
                                ? "blue"
                                : "amber"
                            }
                          >
                            {item.submission.status}
                          </Badge>
                          {item.submission.status === "draft" && (
                            <Button
                              size="sm"
                              variant="ghost"
                              onClick={() => {
                                setDraftId(item.submission.id);
                                setQuestionText(item.submission.question_text);
                                setAnswerText(item.submission.answer_text);
                              }}
                            >
                              Resume Draft
                            </Button>
                          )}
                        </div>
                      </div>
                      <p className="text-[var(--muted)] whitespace-pre-line">
                        {item.submission.answer_text}
                      </p>
                      {item.evaluation && (
                        <div className="rounded border bg-[var(--surface)] p-3 space-y-1.5">
                          <div className="flex flex-wrap items-center justify-between gap-2">
                            <span className="font-semibold text-emerald-400">
                              Live Ollama Rubric ({item.evaluation.evaluator_type})
                            </span>
                            <Badge tone="green">
                              Score: {item.evaluation.overall_score.toFixed(1)} /{" "}
                              {item.evaluation.max_score}
                            </Badge>
                          </div>
                          {fb.introduction && (
                            <p className="text-[var(--muted)]">
                              <strong>Intro:</strong> {fb.introduction}
                            </p>
                          )}
                          {fb.body && (
                            <p className="text-[var(--muted)]">
                              <strong>Body:</strong> {fb.body}
                            </p>
                          )}
                          {fb.conclusion && (
                            <p className="text-[var(--muted)]">
                              <strong>Conclusion:</strong> {fb.conclusion}
                            </p>
                          )}
                          {fb.missing_arguments && fb.missing_arguments.length > 0 && (
                            <p className="text-amber-400">
                              <strong>Missing Arguments:</strong>{" "}
                              {fb.missing_arguments.join("; ")}
                            </p>
                          )}
                          <p className="text-[11px] italic text-[var(--muted)]">
                            {item.evaluation.disclaimer}
                          </p>
                        </div>
                      )}
                    </div>
                  );
                })}
              </div>
            )}
          </Card>
        </div>
      )}
    </AppShell>
  );
}
