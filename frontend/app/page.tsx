"use client";

import { useEffect } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import {
  ArrowRight,
  BookOpen,
  CalendarClock,
  CheckCircle2,
  RefreshCw,
  Sparkles,
} from "lucide-react";
import { useAuth } from "@/components/providers/AuthProvider";
import { Button, Card } from "@/components/ui/primitives";

export default function HomePage() {
  const { profile, loading } = useAuth();
  const router = useRouter();

  useEffect(() => {
    if (!loading && profile) {
      router.replace("/dashboard");
    }
  }, [loading, profile, router]);

  return (
    <div className="min-h-screen bg-[var(--background)] text-[var(--foreground)] flex flex-col">
      <header className="border-b bg-[var(--surface)]">
        <div className="mx-auto flex max-w-6xl items-center justify-between px-4 py-3.5">
          <div className="flex items-center gap-2">
            <div className="flex h-8 w-8 items-center justify-center rounded-md bg-emerald-600 font-bold text-white">
              S
            </div>
            <span className="text-base font-bold tracking-tight">SyllabusOS</span>
          </div>
          <div className="flex items-center gap-2">
            <Link href="/login">
              <Button variant="ghost">Sign In</Button>
            </Link>
            <Link href="/register">
              <Button>Get Started</Button>
            </Link>
          </div>
        </div>
      </header>

      <main className="mx-auto flex max-w-6xl flex-1 flex-col justify-center px-4 py-12">
        <div className="max-w-3xl space-y-5">
          <span className="inline-flex items-center gap-1.5 rounded-full border border-emerald-500/30 bg-emerald-500/10 px-3 py-1 text-xs font-medium text-emerald-400">
            <Sparkles className="h-3.5 w-3.5" />
            Adaptive UPSC Civil Services Preparation OS
          </span>
          <h1 className="text-3xl font-bold tracking-tight sm:text-5xl">
            Never rebuild your UPSC strategy when your schedule slips.
          </h1>
          <p className="text-base text-[var(--muted)] sm:text-lg">
            SyllabusOS combines a structured UPSC CSE syllabus, chapter-level learning
            workspace, spaced-repetition revision engine, PYQ practice arena, and
            deterministic + Ollama adaptive replanning in one unified platform.
          </p>
          <div className="flex flex-wrap gap-3 pt-2">
            <Link href="/register">
              <Button size="lg">
                Start Preparing
                <ArrowRight className="h-4 w-4" />
              </Button>
            </Link>
            <Link href="/login">
              <Button size="lg" variant="secondary">
                Sign In to Workspace
              </Button>
            </Link>
          </div>
        </div>

        <div className="mt-12 grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
          <Card className="space-y-2">
            <BookOpen className="h-5 w-5 text-emerald-400" />
            <h2 className="text-sm font-semibold">Hierarchical UPSC Syllabus</h2>
            <p className="text-xs text-[var(--muted)]">
              Prelims GS I, CSAT, Mains GS I–IV, Essay, Optional & Interview mapped
              across papers without duplication.
            </p>
          </Card>
          <Card className="space-y-2">
            <CalendarClock className="h-5 w-5 text-amber-400" />
            <h2 className="text-sm font-semibold">Missed-Day Replanning</h2>
            <p className="text-xs text-[var(--muted)]">
              Detects overdue tasks, redistributes workload within your daily hours, and
              preserves every plan version.
            </p>
          </Card>
          <Card className="space-y-2">
            <RefreshCw className="h-5 w-5 text-blue-400" />
            <h2 className="text-sm font-semibold">Spaced Revision Engine</h2>
            <p className="text-xs text-[var(--muted)]">
              1, 7, 21, 45, 90-day revision cycles automatically tuned by your quiz
              accuracy and confidence rating.
            </p>
          </Card>
          <Card className="space-y-2">
            <CheckCircle2 className="h-5 w-5 text-emerald-400" />
            <h2 className="text-sm font-semibold">PYQs, Mocks & Mains</h2>
            <p className="text-xs text-[var(--muted)]">
              Verified UPSC PYQs, timed negative-marked mocks, and rubric-guided Mains
              answer writing.
            </p>
          </Card>
        </div>
      </main>
    </div>
  );
}
