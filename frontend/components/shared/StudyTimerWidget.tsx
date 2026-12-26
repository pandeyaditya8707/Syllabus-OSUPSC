"use client";

import React, { useEffect, useState } from "react";
import { Pause, Play, Square, Timer } from "lucide-react";
import { apiFetch } from "@/lib/api";
import { formatTimer } from "@/lib/utils";
import type { StudySession } from "@/types";
import { Button, Select } from "@/components/ui/primitives";

const CATEGORIES: { value: StudySession["category"]; label: string }[] = [
  { value: "reading", label: "Reading" },
  { value: "note_making", label: "Note Making" },
  { value: "revision", label: "Revision" },
  { value: "mcq_practice", label: "MCQ Practice" },
  { value: "answer_writing", label: "Answer Writing" },
  { value: "mock_test", label: "Mock Test" },
];

export function StudyTimerWidget({
  onSessionStopped,
}: {
  onSessionStopped?: () => void;
}) {
  const [session, setSession] = useState<StudySession | null>(null);
  const [elapsed, setElapsed] = useState(0);
  const [category, setCategory] = useState<StudySession["category"]>("reading");
  const [busy, setBusy] = useState(false);

  const computeElapsed = (s: StudySession): number => {
    if (s.status === "paused") return s.accumulated_seconds || 0;
    if (s.status === "active") {
      const refIso =
        s.accumulated_seconds > 0 ? s.paused_at || s.started_at : s.started_at;
      const started = new Date(refIso).getTime();
      const diff = Math.max(0, Math.floor((Date.now() - started) / 1000));
      return (s.accumulated_seconds || 0) + (s.accumulated_seconds > 0 ? 0 : diff);
    }
    return s.accumulated_seconds || 0;
  };

  useEffect(() => {
    let mounted = true;
    apiFetch<StudySession | null>("/api/v1/study-sessions/active")
      .then((s) => {
        if (!mounted || !s) return;
        setSession(s);
        setCategory(s.category);
        setElapsed(computeElapsed(s));
      })
      .catch(() => {});
    return () => {
      mounted = false;
    };
  }, []);

  useEffect(() => {
    if (!session || session.status !== "active") return;
    const id = setInterval(() => {
      setElapsed((prev) => prev + 1);
    }, 1000);
    return () => clearInterval(id);
  }, [session]);

  const startNew = async () => {
    setBusy(true);
    try {
      const key = `sess-${Date.now()}-${Math.random().toString(36).slice(2, 7)}`;
      const s = await apiFetch<StudySession>("/api/v1/study-sessions", {
        method: "POST",
        body: JSON.stringify({
          category,
          planned_minutes: 60,
          client_session_key: key,
        }),
      });
      setSession(s);
      setElapsed(computeElapsed(s));
    } finally {
      setBusy(false);
    }
  };

  const handleAction = async (action: "pause" | "resume" | "stop") => {
    if (!session) return;
    setBusy(true);
    try {
      const updated = await apiFetch<StudySession>(
        `/api/v1/study-sessions/${session.id}`,
        {
          method: "PATCH",
          body: JSON.stringify({
            action,
            accumulated_seconds: elapsed,
          }),
        }
      );
      if (action === "stop") {
        setSession(null);
        setElapsed(0);
        onSessionStopped?.();
      } else {
        setSession(updated);
      }
    } finally {
      setBusy(false);
    }
  };

  if (!session) {
    return (
      <div className="flex items-center gap-2">
        <Select
          value={category}
          onChange={(e) => setCategory(e.target.value as StudySession["category"])}
          className="h-8 w-32 py-1 text-xs"
          aria-label="Study session category"
        >
          {CATEGORIES.map((c) => (
            <option key={c.value} value={c.value}>
              {c.label}
            </option>
          ))}
        </Select>
        <Button size="sm" onClick={startNew} disabled={busy}>
          <Play className="h-3.5 w-3.5" />
          Start Timer
        </Button>
      </div>
    );
  }

  return (
    <div className="flex items-center gap-2 rounded-md border bg-[var(--surface-2)] px-2.5 py-1">
      <Timer
        className={`h-3.5 w-3.5 ${
          session.status === "active"
            ? "text-emerald-400 animate-pulse"
            : "text-amber-400"
        }`}
      />
      <span className="font-mono text-xs font-semibold tabular-nums">
        {formatTimer(elapsed)}
      </span>
      <span className="hidden sm:inline text-[11px] text-[var(--muted)] capitalize">
        {session.category.replace("_", " ")}
      </span>
      {session.status === "active" ? (
        <button
          onClick={() => handleAction("pause")}
          disabled={busy}
          title="Pause study session"
          className="rounded p-1 hover:bg-[var(--border)] cursor-pointer"
        >
          <Pause className="h-3.5 w-3.5 text-amber-400" />
        </button>
      ) : (
        <button
          onClick={() => handleAction("resume")}
          disabled={busy}
          title="Resume study session"
          className="rounded p-1 hover:bg-[var(--border)] cursor-pointer"
        >
          <Play className="h-3.5 w-3.5 text-emerald-400" />
        </button>
      )}
      <button
        onClick={() => handleAction("stop")}
        disabled={busy}
        title="Stop and save study session"
        className="rounded p-1 hover:bg-[var(--border)] cursor-pointer"
      >
        <Square className="h-3.5 w-3.5 text-red-400" />
      </button>
    </div>
  );
}
