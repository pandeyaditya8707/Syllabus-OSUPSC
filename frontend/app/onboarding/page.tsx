"use client";

import React, { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { Check, ChevronRight } from "lucide-react";
import { useAuth } from "@/components/providers/AuthProvider";
import { apiFetch } from "@/lib/api";
import type { PlanView, SyllabusTreeResponse, TopicNode } from "@/types";
import {
  Badge,
  Button,
  Card,
  ErrorBanner,
  Input,
  LoadingState,
  Select,
} from "@/components/ui/primitives";

export default function OnboardingPage() {
  const { profile, loading, refreshProfile } = useAuth();
  const router = useRouter();

  const [step, setStep] = useState(1);
  const [fullName, setFullName] = useState("");
  const [targetAttempt, setTargetAttempt] = useState("UPSC CSE 2027");
  const [targetDate, setTargetDate] = useState("2027-05-23");
  const [prepStage, setPrepStage] = useState<"beginner" | "intermediate" | "advanced">("beginner");
  const [optionalSubject, setOptionalSubject] = useState("PSIR");
  const [dailyHours, setDailyHours] = useState(6);
  const [preferredSchedule, setPreferredSchedule] = useState("morning");
  const [resourcesText, setResourcesText] = useState("NCERTs, M. Laxmikanth, Spectrum Modern India");
  const [completedTopicIDs, setCompletedTopicIDs] = useState<string[]>([]);

  const [syllabus, setSyllabus] = useState<SyllabusTreeResponse | null>(null);
  const [proposedPlan, setProposedPlan] = useState<PlanView | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    if (!loading && !profile) {
      router.replace("/login");
      return;
    }
    if (profile) {
      apiFetch<SyllabusTreeResponse>("/api/v1/syllabus")
        .then((res) => {
          setSyllabus(res);
          setFullName((prev) => prev || profile.user.full_name || "");
        })
        .catch(() => {});
    }
  }, [loading, profile, router]);

  const toggleTopic = (id: string) => {
    setCompletedTopicIDs((prev) =>
      prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]
    );
  };

  const handleSaveAndGenerate = async () => {
    setError("");
    setBusy(true);
    try {
      await apiFetch("/api/v1/users/onboarding", {
        method: "POST",
        body: JSON.stringify({
          full_name: fullName,
          target_attempt: targetAttempt,
          target_exam_date: targetDate,
          preparation_stage: prepStage,
          optional_subject: optionalSubject,
          daily_study_hours: Number(dailyHours),
          preferred_schedule: preferredSchedule,
          preferred_resources: resourcesText
            .split(",")
            .map((s) => s.trim())
            .filter(Boolean),
          completed_topic_ids: completedTopicIDs,
        }),
      });
      const plan = await apiFetch<PlanView>("/api/v1/plans/generate", {
        method: "POST",
        body: JSON.stringify({
          title: `${targetAttempt} Initial Plan`,
          daily_hours: Number(dailyHours),
          horizon_days: 21,
          auto_approve: false,
        }),
      });
      setProposedPlan(plan);
      setStep(3);
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : "Failed to save onboarding");
    } finally {
      setBusy(false);
    }
  };

  const confirmPlan = async () => {
    if (!proposedPlan) return;
    setBusy(true);
    try {
      await apiFetch(`/api/v1/plans/${proposedPlan.plan.id}/approve`, {
        method: "POST",
        body: JSON.stringify({ approve: true, version_number: 1 }),
      });
      await refreshProfile();
      router.push("/dashboard");
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : "Failed to confirm plan");
    } finally {
      setBusy(false);
    }
  };

  if (loading) return <LoadingState label="Preparing onboarding..." />;

  const flatChapters: TopicNode[] = [];
  syllabus?.subjects.forEach((sub) => {
    sub.topics.forEach((t) => flatChapters.push(t));
  });

  return (
    <div className="min-h-screen bg-[var(--background)] px-4 py-8 text-[var(--foreground)]">
      <div className="mx-auto max-w-3xl space-y-6">
        <div className="flex items-center justify-between">
          <div>
            <h1 className="text-xl font-bold">Welcome to SyllabusOS</h1>
            <p className="text-xs text-[var(--muted)]">
              Step {step} of 3 — Configure your UPSC target, prior coverage & initial plan
            </p>
          </div>
          <Badge tone="green">Step {step}/3</Badge>
        </div>

        {error && <ErrorBanner message={error} />}

        {step === 1 && (
          <Card className="space-y-4 p-6">
            <h2 className="text-sm font-semibold">1. Examination Goal & Availability</h2>
            <div className="grid gap-4 sm:grid-cols-2">
              <div className="space-y-1">
                <label className="text-xs font-medium">Your Name</label>
                <Input value={fullName} onChange={(e) => setFullName(e.target.value)} />
              </div>
              <div className="space-y-1">
                <label className="text-xs font-medium">Target Attempt</label>
                <Select
                  value={targetAttempt}
                  onChange={(e) => setTargetAttempt(e.target.value)}
                >
                  <option value="UPSC CSE 2026">UPSC CSE 2026</option>
                  <option value="UPSC CSE 2027">UPSC CSE 2027</option>
                  <option value="UPSC CSE 2028">UPSC CSE 2028</option>
                </Select>
              </div>
              <div className="space-y-1">
                <label className="text-xs font-medium">Target Prelims/Exam Date</label>
                <Input
                  type="date"
                  value={targetDate}
                  onChange={(e) => setTargetDate(e.target.value)}
                />
              </div>
              <div className="space-y-1">
                <label className="text-xs font-medium">Preparation Stage</label>
                <Select
                  value={prepStage}
                  onChange={(e) =>
                    setPrepStage(
                      e.target.value as "beginner" | "intermediate" | "advanced"
                    )
                  }
                >
                  <option value="beginner">Beginner</option>
                  <option value="intermediate">Intermediate</option>
                  <option value="advanced">Advanced</option>
                </Select>
              </div>
              <div className="space-y-1">
                <label className="text-xs font-medium">Optional Subject (Optional)</label>
                <Input
                  placeholder="e.g., PSIR, Sociology, Geography"
                  value={optionalSubject}
                  onChange={(e) => setOptionalSubject(e.target.value)}
                />
              </div>
              <div className="space-y-1">
                <label className="text-xs font-medium">Daily Study Hours</label>
                <Input
                  type="number"
                  min={1}
                  max={14}
                  step={0.5}
                  value={dailyHours}
                  onChange={(e) => setDailyHours(Number(e.target.value))}
                />
              </div>
              <div className="space-y-1">
                <label className="text-xs font-medium">Preferred Schedule</label>
                <Select
                  value={preferredSchedule}
                  onChange={(e) => setPreferredSchedule(e.target.value)}
                >
                  <option value="morning">Morning Deep Work</option>
                  <option value="afternoon">Balanced Day</option>
                  <option value="night">Night Owl</option>
                  <option value="working_professional">Working Professional</option>
                </Select>
              </div>
              <div className="space-y-1">
                <label className="text-xs font-medium">Preferred Books (comma-separated)</label>
                <Input
                  value={resourcesText}
                  onChange={(e) => setResourcesText(e.target.value)}
                />
              </div>
            </div>
            <div className="flex justify-end gap-2 pt-2">
              <Button onClick={() => setStep(2)}>
                Next: Mark Completed Topics
                <ChevronRight className="h-4 w-4" />
              </Button>
            </div>
          </Card>
        )}

        {step === 2 && (
          <Card className="space-y-4 p-6">
            <div className="flex items-center justify-between">
              <div>
                <h2 className="text-sm font-semibold">
                  2. Mark Previously Completed Topics (Optional)
                </h2>
                <p className="text-xs text-[var(--muted)]">
                  Selected topics ({completedTopicIDs.length}) are marked Read and excluded
                  from initial reading tasks.
                </p>
              </div>
              <Button variant="ghost" size="sm" onClick={handleSaveAndGenerate}>
                Skip & Generate Plan
              </Button>
            </div>

            <div className="max-h-96 overflow-y-auto space-y-2 pr-1">
              {flatChapters.map((t) => {
                const checked = completedTopicIDs.includes(t.id);
                return (
                  <button
                    key={t.id}
                    type="button"
                    onClick={() => toggleTopic(t.id)}
                    className={`flex w-full items-center justify-between rounded-md border px-3 py-2 text-left text-xs transition-colors cursor-pointer ${
                      checked
                        ? "border-emerald-500/50 bg-emerald-500/10"
                        : "bg-[var(--surface-2)] hover:border-[var(--muted)]"
                    }`}
                  >
                    <div>
                      <p className="font-medium">{t.title}</p>
                      <p className="text-[11px] text-[var(--muted)]">
                        {t.subject_name} · {t.estimated_hours}h · {t.difficulty}
                      </p>
                    </div>
                    {checked && <Check className="h-4 w-4 text-emerald-400" />}
                  </button>
                );
              })}
            </div>

            <div className="flex justify-between pt-2">
              <Button variant="secondary" onClick={() => setStep(1)}>
                Back
              </Button>
              <Button onClick={handleSaveAndGenerate} disabled={busy}>
                {busy ? "Generating Plan..." : "Generate Proposed Plan"}
              </Button>
            </div>
          </Card>
        )}

        {step === 3 && proposedPlan && (
          <Card className="space-y-4 p-6">
            <div>
              <h2 className="text-sm font-semibold">
                3. Review & Confirm Initial Study Plan
              </h2>
              <p className="text-xs text-[var(--muted)]">
                {proposedPlan.feasibility_note}
              </p>
            </div>

            <div className="max-h-80 overflow-y-auto space-y-2 pr-1">
              {proposedPlan.tasks.slice(0, 15).map((task) => (
                <div
                  key={task.id}
                  className="flex items-center justify-between rounded-md border bg-[var(--surface-2)] px-3 py-2 text-xs"
                >
                  <div>
                    <p className="font-medium">{task.title}</p>
                    <p className="text-[11px] text-[var(--muted)]">
                      {task.scheduled_date} · {task.activity_type} · {task.estimated_minutes}m
                    </p>
                  </div>
                  <Badge tone="amber">P{task.priority}</Badge>
                </div>
              ))}
            </div>

            <div className="flex justify-between pt-2">
              <Button variant="secondary" onClick={() => setStep(2)}>
                Adjust Completed Topics
              </Button>
              <Button onClick={confirmPlan} disabled={busy}>
                {busy ? "Activating..." : "Confirm & Open Dashboard"}
              </Button>
            </div>
          </Card>
        )}
      </div>
    </div>
  );
}
