"use client";

import React, { useCallback, useEffect, useState } from "react";
import { Activity, Bot, RefreshCw, Send, Sparkles } from "lucide-react";
import { AppShell } from "@/components/layout/AppShell";
import {
  Badge,
  Button,
  Card,
  ErrorBanner,
  Input,
  Select,
} from "@/components/ui/primitives";
import { apiFetch } from "@/lib/api";
import type { AIProfileEvalResponse, AIRun, TopicNode } from "@/types";

interface Message {
  role: "user" | "assistant";
  content: string;
  model?: string;
}

function formatProviderName(provider?: string): string {
  const p = (provider || "").trim().toLowerCase();
  if (!p) return "AI";
  if (p === "openai" || p === "openai_compat") return "OpenAI";
  if (p === "gemini") return "Gemini";
  if (p === "ollama") return "Ollama";
  return p.charAt(0).toUpperCase() + p.slice(1);
}

export default function AssistantPage() {
  const [status, setStatus] = useState<{
    ai_enabled: boolean;
    healthy: boolean;
    provider: string;
    model: string;
  } | null>(null);
  const [topics, setTopics] = useState<TopicNode[]>([]);
  const [selectedTopicId, setSelectedTopicId] = useState("");
  const [query, setQuery] = useState("");
  const [messages, setMessages] = useState<Message[]>([]);
  const [evalData, setEvalData] = useState<AIProfileEvalResponse | null>(null);
  const [runs, setRuns] = useState<AIRun[]>([]);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [evaluating, setEvaluating] = useState(false);

  const [genQuestions, setGenQuestions] = useState<
    {
      prompt: string;
      options: string[];
      correct_index: number;
      explanation: string;
      note: string;
    }[]
  >([]);
  const [genError, setGenError] = useState("");

  const loadTelemetry = useCallback(async () => {
    try {
      const [st, ev, rn] = await Promise.all([
        apiFetch<{ ai_enabled: boolean; healthy: boolean; provider: string; model: string }>(
          "/api/v1/ai/status"
        ),
        apiFetch<AIProfileEvalResponse>("/api/v1/ai/profile-evaluation").catch(() => null),
        apiFetch<AIRun[]>("/api/v1/ai/runs?limit=15").catch(() => []),
      ]);
      setStatus(st);
      setEvalData(ev);
      setRuns(rn || []);
    } catch {
      // handled per control
    }
  }, []);

  useEffect(() => {
    void Promise.resolve().then(loadTelemetry);
    apiFetch<TopicNode[]>("/api/v1/topics")
      .then((t) => setTopics(t || []))
      .catch(() => {});
  }, [loadTelemetry]);

  const runProfileEvaluation = async () => {
    setEvaluating(true);
    setError("");
    try {
      await apiFetch("/api/v1/ai/evaluate-profile", {
        method: "POST",
        body: JSON.stringify({ trigger: "assistant_manual" }),
      });
      await loadTelemetry();
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : "AI profile evaluation failed");
    } finally {
      setEvaluating(false);
    }
  };

  const sendQuery = async (text: string) => {
    if (!text.trim()) return;
    setError("");
    setMessages((prev) => [...prev, { role: "user", content: text }]);
    setQuery("");
    setBusy(true);
    try {
      const res = await apiFetch<{
        answer: string;
        used_ai: boolean;
        model: string;
      }>("/api/v1/ai/chat", {
        method: "POST",
        body: JSON.stringify({
          query: text,
          ...(selectedTopicId ? { topic_id: selectedTopicId } : {}),
        }),
      });
      setMessages((prev) => [
        ...prev,
        {
          role: "assistant",
          content: res.answer,
          model: res.model,
        },
      ]);
      await loadTelemetry();
    } catch (err: unknown) {
      const msg = err instanceof Error ? err.message : "AI request failed";
      setError(msg);
      await loadTelemetry();
    } finally {
      setBusy(false);
    }
  };

  const generateTopicMCQs = async () => {
    if (!selectedTopicId) return;
    setBusy(true);
    setGenError("");
    try {
      const res = await apiFetch<{
        topic_title: string;
        questions: {
          prompt: string;
          options: string[];
          correct_index: number;
          explanation: string;
          note: string;
        }[];
      }>("/api/v1/ai/generate-questions", {
        method: "POST",
        body: JSON.stringify({ topic_id: selectedTopicId, count: 5 }),
      });
      setGenQuestions(res.questions || []);
      await loadTelemetry();
    } catch (err: unknown) {
      setGenError(err instanceof Error ? err.message : "MCQ generation failed");
    } finally {
      setBusy(false);
    }
  };

  const providerLabel = formatProviderName(status?.provider);

  return (
    <AppShell
      title="Live AI Engine & Mentor"
      breadcrumbs={[{ label: "Overview", href: "/dashboard" }, { label: "AI Engine" }]}
    >
      <div className="grid gap-6 lg:grid-cols-3">
        <div className="space-y-4 lg:col-span-2">
          <Card className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-2">
              <Bot className="h-4 w-4 text-emerald-400" />
              <span className="text-sm font-semibold">
                {providerLabel} Live AI Engine (Zero Static Fallback)
              </span>
            </div>
            <div className="flex items-center gap-2">
              {status && (
                <Badge tone={status.healthy ? "green" : "red"}>
                  {status.healthy
                    ? `Live · ${providerLabel}: ${status.model}`
                    : `Offline · ${providerLabel}: ${status.model || "disabled"}`}
                </Badge>
              )}
              <Button
                size="sm"
                onClick={runProfileEvaluation}
                disabled={evaluating}
              >
                <RefreshCw className={`h-3.5 w-3.5 ${evaluating ? "animate-spin" : ""}`} />
                {evaluating ? "Evaluating Profile..." : "Run Profile Evaluation"}
              </Button>
            </div>
          </Card>

          {error && <ErrorBanner message={error} />}

          {/* Live AI Profile Evaluation Snapshot */}
          <Card className="space-y-3">
            <div className="flex items-center justify-between">
              <h2 className="text-sm font-semibold">Latest AI Profile Evaluation</h2>
              {evalData?.profile?.ai_last_evaluated_at && (
                <span className="text-[11px] text-[var(--muted)]">
                  {evalData.profile.ai_last_evaluated_at.slice(0, 19).replace("T", " ")} UTC
                </span>
              )}
            </div>
            {evalData?.profile?.ai_last_evaluated_at ? (
              <div className="space-y-3 text-xs">
                <div className="flex flex-wrap items-center gap-2">
                  <Badge tone="green">
                    Readiness Score: {evalData.profile.ai_readiness_score}/100
                  </Badge>
                  <Badge tone="blue" className="capitalize">
                    Evaluated Stage: {evalData.profile.preparation_stage}
                  </Badge>
                  <Badge tone="neutral">
                    Revision Intervals: [{evalData.profile.revision_intervals.join(", ")}]d
                  </Badge>
                  <Badge tone="neutral">{evalData.profile.ai_evaluation_model}</Badge>
                </div>
                <p className="text-[var(--foreground)] leading-relaxed">
                  {evalData.profile.ai_profile_summary}
                </p>
                <div className="grid gap-3 sm:grid-cols-3">
                  <div className="rounded border bg-[var(--surface-2)] p-2.5 space-y-1">
                    <p className="font-semibold text-emerald-400">Strengths</p>
                    {evalData.profile.strengths.map((s, i) => (
                      <p key={i} className="text-[var(--muted)]">• {s}</p>
                    ))}
                  </div>
                  <div className="rounded border bg-[var(--surface-2)] p-2.5 space-y-1">
                    <p className="font-semibold text-red-400">Weaknesses</p>
                    {evalData.profile.weaknesses.map((w, i) => (
                      <p key={i} className="text-[var(--muted)]">• {w}</p>
                    ))}
                  </div>
                  <div className="rounded border bg-[var(--surface-2)] p-2.5 space-y-1">
                    <p className="font-semibold text-amber-400">Recommended Focus</p>
                    {evalData.profile.recommended_focus.map((f, i) => (
                      <p key={i} className="text-[var(--muted)]">• {f}</p>
                    ))}
                  </div>
                </div>
              </div>
            ) : (
              <p className="text-xs text-[var(--muted)]">
                Click &ldquo;Run Profile Evaluation&rdquo; to have the AI engine analyze your live
                progress, sessions, quizzes, and revisions and dynamically update your profile.
              </p>
            )}
          </Card>

          {/* Live AI Chat */}
          <Card className="space-y-4">
            <div className="min-h-[240px] max-h-[380px] space-y-3 overflow-y-auto rounded-md border bg-[var(--surface-2)] p-3">
              {messages.length === 0 ? (
                <p className="py-10 text-center text-xs text-[var(--muted)]">
                  Ask a question grounded in your live database telemetry and syllabus.
                </p>
              ) : (
                messages.map((m, i) => (
                  <div
                    key={i}
                    className={`rounded-md p-3 text-xs whitespace-pre-line ${
                      m.role === "user"
                        ? "ml-8 bg-emerald-600/20 border border-emerald-500/30"
                        : "mr-8 bg-[var(--surface)] border"
                    }`}
                  >
                    <div className="mb-1 flex items-center justify-between">
                      <span className="font-semibold">
                        {m.role === "user" ? "You" : `${providerLabel} AI Engine`}
                      </span>
                      {m.model && <Badge tone="green">{m.model}</Badge>}
                    </div>
                    <p className="leading-relaxed">{m.content}</p>
                  </div>
                ))
              )}
            </div>

            <form
              onSubmit={(e) => {
                e.preventDefault();
                sendQuery(query);
              }}
              className="flex flex-wrap gap-2"
            >
              <Select
                value={selectedTopicId}
                onChange={(e) => setSelectedTopicId(e.target.value)}
                className="sm:w-56"
              >
                <option value="">Optional Topic Context</option>
                {topics.map((t) => (
                  <option key={t.id} value={t.id}>
                    {t.title}
                  </option>
                ))}
              </Select>
              <Input
                placeholder="Ask the AI mentor about your live preparation..."
                value={query}
                onChange={(e) => setQuery(e.target.value)}
                className="flex-1 min-w-[200px]"
              />
              <Button type="submit" disabled={busy}>
                <Send className="h-3.5 w-3.5" />
                {busy ? "Running..." : "Send"}
              </Button>
            </form>
          </Card>
        </div>

        {/* Right Rail: Dynamic MCQ Generator + Real AI Engine Run Log */}
        <div className="space-y-4">
          <Card className="space-y-3">
            <h2 className="text-sm font-semibold">Live MCQ Generator</h2>
            <Select
              value={selectedTopicId}
              onChange={(e) => setSelectedTopicId(e.target.value)}
            >
              <option value="">Select a Topic...</option>
              {topics.map((t) => (
                <option key={t.id} value={t.id}>
                  {t.title}
                </option>
              ))}
            </Select>
            <Button
              className="w-full"
              disabled={!selectedTopicId || busy}
              onClick={generateTopicMCQs}
            >
              <Sparkles className="h-3.5 w-3.5" />
              Generate 5 Live MCQs
            </Button>
            {genError && <p className="text-[11px] text-red-400">{genError}</p>}
            <div className="space-y-2.5 max-h-[300px] overflow-y-auto">
              {genQuestions.map((q, i) => (
                <div
                  key={i}
                  className="rounded border bg-[var(--surface-2)] p-2.5 text-xs space-y-1.5"
                >
                  <Badge tone="green">{q.note}</Badge>
                  <p className="font-medium">{q.prompt}</p>
                  <ul className="space-y-0.5 text-[var(--muted)]">
                    {q.options.map((o, idx) => (
                      <li
                        key={idx}
                        className={
                          idx === q.correct_index ? "text-emerald-400 font-medium" : ""
                        }
                      >
                        {String.fromCharCode(65 + idx)}. {o}
                      </li>
                    ))}
                  </ul>
                  <p className="text-[11px] text-[var(--muted)]">{q.explanation}</p>
                </div>
              ))}
            </div>
          </Card>

          <Card className="space-y-2.5">
            <div className="flex items-center justify-between">
              <div className="flex items-center gap-1.5 text-sm font-semibold">
                <Activity className="h-4 w-4 text-emerald-400" />
                <span>AI Engine Run Log</span>
              </div>
              <Button size="sm" variant="ghost" onClick={loadTelemetry}>
                Refresh
              </Button>
            </div>
            <div className="space-y-2 max-h-[340px] overflow-y-auto text-xs">
              {runs.length === 0 ? (
                <p className="text-[var(--muted)]">No AI runs recorded yet.</p>
              ) : (
                runs.map((r) => (
                  <div
                    key={r.id}
                    className="rounded border bg-[var(--surface-2)] p-2 space-y-1"
                  >
                    <div className="flex items-center justify-between gap-2">
                      <span className="font-mono font-semibold">{r.run_type}</span>
                      <Badge tone={r.status === "success" ? "green" : "red"}>
                        {r.status}
                      </Badge>
                    </div>
                    <p className="text-[11px] text-[var(--muted)] truncate">
                      {r.model_name} · {r.latency_ms}ms ·{" "}
                      {r.created_at.slice(11, 19)} UTC
                    </p>
                    {r.error_message && (
                      <p className="text-[11px] text-red-400 break-words">
                        {r.error_message}
                      </p>
                    )}
                  </div>
                ))
              )}
            </div>
          </Card>
        </div>
      </div>
    </AppShell>
  );
}
