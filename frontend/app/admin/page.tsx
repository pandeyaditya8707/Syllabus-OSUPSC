"use client";

import React, { useState } from "react";
import { Upload } from "lucide-react";
import { AppShell } from "@/components/layout/AppShell";
import { useAuth } from "@/components/providers/AuthProvider";
import {
  Button,
  Card,
  ErrorBanner,
  Textarea,
} from "@/components/ui/primitives";
import { apiFetch } from "@/lib/api";

const SAMPLE_JSON = `[
  {
    "topic_code": "POL_FR",
    "question_type": "single_choice",
    "prompt": "Which Constitutional Amendment Act inserted Article 21A (Right to Education)?",
    "options": ["42nd Amendment", "44th Amendment", "86th Amendment", "97th Amendment"],
    "correct_indices": [2],
    "explanation": "The 86th Constitutional Amendment Act, 2002 inserted Article 21A.",
    "difficulty": "easy",
    "exam_stage": "prelims",
    "is_pyq": false,
    "source_reference": "Admin Import"
  }
]`;

export default function AdminPage() {
  const { profile } = useAuth();
  const [jsonInput, setJsonInput] = useState(SAMPLE_JSON);
  const [status, setStatus] = useState("");
  const [error, setError] = useState("");

  if (profile?.user.role !== "admin") {
    return (
      <AppShell title="Admin Content Studio">
        <ErrorBanner message="Administrator role is required to access content management tools." />
      </AppShell>
    );
  }

  const importQuestions = async () => {
    setError("");
    setStatus("");
    try {
      const parsed = JSON.parse(jsonInput);
      const res = await apiFetch<{ imported: number }>(
        "/api/v1/admin/import/questions/json",
        {
          method: "POST",
          body: JSON.stringify(parsed),
        }
      );
      setStatus(`Successfully imported ${res.imported} question(s).`);
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : "Failed to import questions");
    }
  };

  return (
    <AppShell
      title="Admin Content Studio"
      breadcrumbs={[{ label: "Overview", href: "/dashboard" }, { label: "Admin Studio" }]}
    >
      <div className="space-y-4 max-w-3xl">
        {error && <ErrorBanner message={error} />}
        {status && (
          <div className="rounded border border-emerald-500/30 bg-emerald-500/10 p-3 text-xs text-emerald-400">
            {status}
          </div>
        )}
        <Card className="space-y-3">
          <h2 className="text-sm font-semibold">Bulk Import Questions (JSON)</h2>
          <Textarea
            rows={14}
            className="font-mono text-xs"
            value={jsonInput}
            onChange={(e) => setJsonInput(e.target.value)}
          />
          <Button onClick={importQuestions}>
            <Upload className="h-3.5 w-3.5" />
            Import Questions
          </Button>
        </Card>
      </div>
    </AppShell>
  );
}
