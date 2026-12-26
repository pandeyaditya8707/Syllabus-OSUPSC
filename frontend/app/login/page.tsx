"use client";

import React, { useState } from "react";
import Link from "next/link";
import { useAuth } from "@/components/providers/AuthProvider";
import { Button, Card, ErrorBanner, Input } from "@/components/ui/primitives";

export default function LoginPage() {
  const { login } = useAuth();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [submitting, setSubmitting] = useState(false);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError("");
    if (!email.trim() || !password) {
      setError("Please enter both email and password.");
      return;
    }
    setSubmitting(true);
    try {
      await login(email.trim(), password);
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : "Login failed");
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="min-h-screen flex items-center justify-center bg-[var(--background)] px-4">
      <Card className="w-full max-w-md space-y-5 p-6">
        <div className="space-y-1">
          <Link href="/" className="text-xs font-semibold text-emerald-400">
            ← Back to SyllabusOS
          </Link>
          <h1 className="text-xl font-bold">Sign in to SyllabusOS</h1>
          <p className="text-xs text-[var(--muted)]">
            Resume your UPSC preparation plan, study timer, and revision queue.
          </p>
        </div>

        {error && <ErrorBanner message={error} />}

        <form onSubmit={handleSubmit} className="space-y-4">
          <div className="space-y-1.5">
            <label className="text-xs font-medium">Email</label>
            <Input
              type="email"
              placeholder="you@example.com"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              required
            />
          </div>
          <div className="space-y-1.5">
            <label className="text-xs font-medium">Password</label>
            <Input
              type="password"
              placeholder="••••••••"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              required
            />
          </div>
          <Button type="submit" className="w-full" disabled={submitting}>
            {submitting ? "Signing in..." : "Sign In"}
          </Button>
        </form>

        <div className="rounded-md border bg-[var(--surface-2)] p-3 text-xs space-y-1.5">
          <p className="font-medium text-[var(--muted)]">Seeded local demo account:</p>
          <div className="flex items-center justify-between gap-2">
            <span className="font-mono text-[11px]">aspirant@syllabusos.in</span>
            <Button
              type="button"
              size="sm"
              variant="secondary"
              onClick={() => {
                setEmail("aspirant@syllabusos.in");
                setPassword("Aspirant@2027");
              }}
            >
              Fill Demo
            </Button>
          </div>
        </div>

        <p className="text-center text-xs text-[var(--muted)]">
          New to SyllabusOS?{" "}
          <Link href="/register" className="text-emerald-400 hover:underline">
            Create an aspirant account
          </Link>
        </p>
      </Card>
    </div>
  );
}
