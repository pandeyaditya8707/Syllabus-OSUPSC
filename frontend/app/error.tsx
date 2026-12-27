"use client";

import React, { useEffect } from "react";
import Link from "next/link";
import { AlertTriangle, Home, RefreshCw } from "lucide-react";
import { Button, Card } from "@/components/ui/primitives";

export default function AppError({
  error,
  reset,
}: {
  error: Error & { digest?: string };
  reset: () => void;
}) {
  useEffect(() => {
    console.error("Unhandled application error:", error);
  }, [error]);

  return (
    <div className="min-h-screen bg-[var(--background)] text-[var(--foreground)] flex items-center justify-center p-4">
      <Card className="w-full max-w-md space-y-4 p-6">
        <div className="flex items-center gap-3">
          <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg border border-red-500/30 bg-red-500/10 text-red-400">
            <AlertTriangle className="h-5 w-5" />
          </div>
          <div>
            <h1 className="text-base font-semibold">Something went wrong</h1>
            <p className="text-xs text-[var(--muted)]">
              An unexpected error occurred while rendering this view.
            </p>
          </div>
        </div>

        <div className="rounded-md border bg-[var(--surface-2)] p-3 text-xs text-[var(--muted)] break-words">
          {error?.message || "Unexpected application error."}
          {error?.digest && (
            <p className="mt-1 font-mono text-[11px]">Ref: {error.digest}</p>
          )}
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <Button onClick={reset}>
            <RefreshCw className="h-3.5 w-3.5" />
            Try Again
          </Button>
          <Link href="/dashboard">
            <Button variant="secondary">
              <Home className="h-3.5 w-3.5" />
              Back to Dashboard
            </Button>
          </Link>
        </div>
      </Card>
    </div>
  );
}
