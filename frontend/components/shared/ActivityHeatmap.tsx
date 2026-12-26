"use client";

import React, { useState } from "react";
import type { DailyActivity } from "@/types";
import { formatMinutes } from "@/lib/utils";
import { Card } from "@/components/ui/primitives";

const LEVEL_CLASSES = [
  "bg-[var(--surface-2)] border-[var(--border)]",
  "bg-emerald-950/80 border-emerald-800/50",
  "bg-emerald-800/80 border-emerald-600/50",
  "bg-emerald-600 border-emerald-400/50",
  "bg-emerald-400 border-emerald-300",
];

export function ActivityHeatmap({ data }: { data: DailyActivity[] }) {
  const [selected, setSelected] = useState<DailyActivity | null>(
    data.length > 0 ? data[data.length - 1] : null
  );

  // Group into 7-day columns (weeks)
  const weeks: DailyActivity[][] = [];
  for (let i = 0; i < data.length; i += 7) {
    weeks.push(data.slice(i, i + 7));
  }

  return (
    <Card className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h3 className="text-sm font-semibold">Study Activity Heatmap</h3>
          <p className="text-xs text-[var(--muted)]">
            Daily study duration, completed tasks, revisions & quiz practice (click a day to inspect)
          </p>
        </div>
        <div className="flex items-center gap-1.5 text-[11px] text-[var(--muted)]">
          <span>Less</span>
          {LEVEL_CLASSES.map((cls, i) => (
            <span key={i} className={`h-3 w-3 rounded-[2px] border ${cls}`} />
          ))}
          <span>More</span>
        </div>
      </div>

      <div className="overflow-x-auto pb-1">
        <div className="inline-flex gap-1">
          {weeks.map((week, wIdx) => (
            <div key={wIdx} className="flex flex-col gap-1">
              {week.map((day) => {
                const isSelected = selected?.date === day.date;
                return (
                  <button
                    key={day.date}
                    type="button"
                    onClick={() => setSelected(day)}
                    title={`${day.date}: ${formatMinutes(day.study_minutes)}, ${day.completed_tasks} tasks, ${day.revisions_count} revisions, ${day.quizzes_count} quizzes`}
                    className={`h-3.5 w-3.5 rounded-[3px] border transition-transform hover:scale-110 cursor-pointer ${
                      LEVEL_CLASSES[day.intensity_level] || LEVEL_CLASSES[0]
                    } ${isSelected ? "ring-2 ring-white/70" : ""}`}
                  />
                );
              })}
            </div>
          ))}
        </div>
      </div>

      {selected && (
        <div className="flex flex-wrap items-center justify-between gap-3 rounded-md border bg-[var(--surface-2)] px-3 py-2 text-xs">
          <span className="font-mono font-semibold text-emerald-400">
            {selected.date}
          </span>
          <div className="flex flex-wrap gap-4 text-[var(--muted)]">
            <span>
              Study:{" "}
              <strong className="text-[var(--foreground)]">
                {formatMinutes(selected.study_minutes)}
              </strong>
            </span>
            <span>
              Tasks:{" "}
              <strong className="text-[var(--foreground)]">
                {selected.completed_tasks}
              </strong>
            </span>
            <span>
              Revisions:{" "}
              <strong className="text-[var(--foreground)]">
                {selected.revisions_count}
              </strong>
            </span>
            <span>
              Quizzes:{" "}
              <strong className="text-[var(--foreground)]">
                {selected.quizzes_count}
              </strong>
            </span>
          </div>
        </div>
      )}
    </Card>
  );
}
