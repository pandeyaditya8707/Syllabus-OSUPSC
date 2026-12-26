"use client";

import React, { useEffect } from "react";
import Link from "next/link";
import "./globals.css";

export default function GlobalError({
  error,
  reset,
}: {
  error: Error & { digest?: string };
  reset: () => void;
}) {
  useEffect(() => {
    console.error("Critical global error:", error);
  }, [error]);

  return (
    <html lang="en" className="light h-full antialiased">
      <body className="min-h-full bg-[var(--background)] text-[var(--foreground)] flex items-center justify-center p-4">
        <div className="w-full max-w-md space-y-4 rounded-lg border bg-[var(--surface)] p-6">
          <div className="space-y-1">
            <span className="inline-block rounded border border-red-500/30 bg-red-500/10 px-2 py-0.5 text-[11px] font-medium text-red-400">
              Application Error
            </span>
            <h1 className="text-base font-semibold">SyllabusOS encountered a critical error</h1>
            <p className="text-xs text-[var(--muted)]">
              The workspace could not be loaded. You can retry or reload the home page.
            </p>
          </div>

          <div className="rounded-md border bg-[var(--surface-2)] p-3 text-xs text-[var(--muted)] break-words">
            {error?.message || "Unexpected fatal error."}
            {error?.digest && (
              <p className="mt-1 font-mono text-[11px]">Ref: {error.digest}</p>
            )}
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <button
              type="button"
              onClick={reset}
              className="inline-flex items-center justify-center rounded-md bg-emerald-600 px-3.5 py-2 text-sm font-medium text-white hover:bg-emerald-500 cursor-pointer"
            >
              Retry
            </button>
            <Link
              href="/"
              className="inline-flex items-center justify-center rounded-md border bg-[var(--surface-2)] px-3.5 py-2 text-sm font-medium text-[var(--foreground)] hover:bg-[var(--border)]"
            >
              Reload Home
            </Link>
          </div>
        </div>
      </body>
    </html>
  );
}
