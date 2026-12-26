"use client";

import React, { useState } from "react";
import { Save } from "lucide-react";
import { AppShell } from "@/components/layout/AppShell";
import { useAuth } from "@/components/providers/AuthProvider";
import {
  Button,
  Card,
  ErrorBanner,
  Input,
  Select,
} from "@/components/ui/primitives";
import { apiFetch } from "@/lib/api";
import type { ProfileResponse } from "@/types";

function SettingsForm({
  profile,
  theme,
  setTheme,
  refreshProfile,
}: {
  profile: ProfileResponse;
  theme: "dark" | "light";
  setTheme: (t: "dark" | "light") => void;
  refreshProfile: () => Promise<ProfileResponse | null>;
}) {
  const [fullName, setFullName] = useState(profile.user.full_name || "");
  const [targetAttempt, setTargetAttempt] = useState(
    profile.current_goal?.target_attempt || "UPSC CSE 2027"
  );
  const [targetDate, setTargetDate] = useState(
    profile.current_goal?.target_exam_date || "2027-05-23"
  );
  const [optionalSubject, setOptionalSubject] = useState(
    profile.current_goal?.optional_subject || ""
  );
  const [dailyHours, setDailyHours] = useState(
    profile.current_goal?.daily_hours || profile.preferences?.daily_study_hours || 6
  );
  const [prepStage, setPrepStage] = useState(
    profile.preferences?.preparation_stage || "beginner"
  );
  const [intervals, setIntervals] = useState(
    profile.preferences?.revision_intervals_json?.replace(/[\[\]\s]/g, "") ||
      "1,7,21,45,90"
  );
  const [msg, setMsg] = useState("");
  const [error, setError] = useState("");

  const handleSave = async (e: React.FormEvent) => {
    e.preventDefault();
    setMsg("");
    setError("");
    try {
      await apiFetch("/api/v1/users/me", {
        method: "PATCH",
        body: JSON.stringify({ full_name: fullName }),
      });

      const parsedIntervals = intervals
        .split(",")
        .map((n) => parseInt(n.trim(), 10))
        .filter((n) => !Number.isNaN(n) && n > 0);

      await apiFetch("/api/v1/users/preferences", {
        method: "PATCH",
        body: JSON.stringify({
          theme,
          daily_study_hours: Number(dailyHours),
          preparation_stage: prepStage,
          ...(parsedIntervals.length > 0 ? { revision_intervals: parsedIntervals } : {}),
        }),
      });

      if (profile.current_goal) {
        await apiFetch(`/api/v1/goals/${profile.current_goal.id}`, {
          method: "PATCH",
          body: JSON.stringify({
            target_attempt: targetAttempt,
            target_exam_date: targetDate,
            optional_subject: optionalSubject,
            daily_hours: Number(dailyHours),
          }),
        });
      } else {
        await apiFetch("/api/v1/goals", {
          method: "POST",
          body: JSON.stringify({
            target_attempt: targetAttempt,
            target_exam_date: targetDate,
            optional_subject: optionalSubject,
            daily_hours: Number(dailyHours),
          }),
        });
      }
      await refreshProfile();
      setMsg("Settings and examination goal saved.");
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : "Failed to save settings");
    }
  };

  return (
    <div className="max-w-2xl space-y-5">
      {error && <ErrorBanner message={error} />}
      {msg && (
        <div className="rounded-md border border-emerald-500/30 bg-emerald-500/10 p-3 text-xs text-emerald-400">
          {msg}
        </div>
      )}

      <Card className="space-y-2">
        <h2 className="text-sm font-semibold">Live AI-Evaluated Profile Status</h2>
        {profile.preferences.ai_last_evaluated_at ? (
          <div className="space-y-1.5 text-xs text-[var(--muted)]">
            <p>
              Readiness Score:{" "}
              <strong className="text-emerald-400">
                {profile.preferences.ai_readiness_score ?? 0}/100
              </strong>{" "}
              · Evaluated Stage:{" "}
              <strong className="text-[var(--foreground)] capitalize">
                {profile.preferences.preparation_stage}
              </strong>{" "}
              · Model: <strong>{profile.preferences.ai_evaluation_model}</strong>
            </p>
            <p>{profile.preferences.ai_profile_summary}</p>
            <p className="text-[11px]">
              Last evaluated:{" "}
              {profile.preferences.ai_last_evaluated_at.slice(0, 19).replace("T", " ")} UTC
            </p>
          </div>
        ) : (
          <p className="text-xs text-[var(--muted)]">
            Not yet evaluated by Ollama. The background AI engine evaluates active
            profiles automatically and after study/quiz/revision events.
          </p>
        )}
      </Card>

      <Card className="space-y-4">
        <h2 className="text-sm font-semibold">Profile, Exam Target & Revision Engine</h2>
        <form onSubmit={handleSave} className="grid gap-4 sm:grid-cols-2">
          <div className="space-y-1">
            <label className="text-xs font-medium">Full Name</label>
            <Input value={fullName} onChange={(e) => setFullName(e.target.value)} />
          </div>
          <div className="space-y-1">
            <label className="text-xs font-medium">Theme</label>
            <Select
              value={theme}
              onChange={(e) => setTheme(e.target.value as "dark" | "light")}
            >
              <option value="dark">Dark (Default)</option>
              <option value="light">Light</option>
            </Select>
          </div>
          <div className="space-y-1">
            <label className="text-xs font-medium">Target Attempt</label>
            <Input
              value={targetAttempt}
              onChange={(e) => setTargetAttempt(e.target.value)}
            />
          </div>
          <div className="space-y-1">
            <label className="text-xs font-medium">Target Exam Date</label>
            <Input
              type="date"
              value={targetDate}
              onChange={(e) => setTargetDate(e.target.value)}
            />
          </div>
          <div className="space-y-1">
            <label className="text-xs font-medium">Optional Subject</label>
            <Input
              value={optionalSubject}
              onChange={(e) => setOptionalSubject(e.target.value)}
            />
          </div>
          <div className="space-y-1">
            <label className="text-xs font-medium">Daily Study Hours</label>
            <Input
              type="number"
              min={0.5}
              max={16}
              step={0.5}
              value={dailyHours}
              onChange={(e) => setDailyHours(Number(e.target.value))}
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
            <label className="text-xs font-medium">Revision Intervals (days)</label>
            <Input
              value={intervals}
              onChange={(e) => setIntervals(e.target.value)}
              placeholder="1,7,21,45,90"
            />
          </div>
          <div className="sm:col-span-2 flex justify-end pt-2">
            <Button type="submit">
              <Save className="h-3.5 w-3.5" />
              Save Changes
            </Button>
          </div>
        </form>
      </Card>
    </div>
  );
}

export default function SettingsPage() {
  const { profile, theme, setTheme, refreshProfile } = useAuth();

  return (
    <AppShell
      title="Settings & Exam Goal"
      breadcrumbs={[{ label: "Overview", href: "/dashboard" }, { label: "Settings" }]}
    >
      {profile && (
        <SettingsForm
          key={`${profile.user.id}:${profile.current_goal?.id || "none"}`}
          profile={profile}
          theme={theme}
          setTheme={setTheme}
          refreshProfile={refreshProfile}
        />
      )}
    </AppShell>
  );
}
