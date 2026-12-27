import Link from "next/link";
import { ArrowLeft, Compass } from "lucide-react";
import { Button, Card } from "@/components/ui/primitives";

export default function NotFound() {
  return (
    <div className="min-h-screen bg-[var(--background)] text-[var(--foreground)] flex items-center justify-center p-4">
      <Card className="w-full max-w-md space-y-4 p-6 text-center">
        <div className="mx-auto flex h-11 w-11 items-center justify-center rounded-lg border border-emerald-500/30 bg-emerald-500/10 text-emerald-400">
          <Compass className="h-5 w-5" />
        </div>
        <div className="space-y-1">
          <p className="font-mono text-xs font-semibold text-emerald-400">404</p>
          <h1 className="text-lg font-semibold">Page not found</h1>
          <p className="text-xs text-[var(--muted)]">
            The syllabus route or workspace page you requested does not exist or has moved.
          </p>
        </div>
        <div className="flex flex-wrap items-center justify-center gap-2 pt-1">
          <Link href="/dashboard">
            <Button>
              <ArrowLeft className="h-3.5 w-3.5" />
              Go to Dashboard
            </Button>
          </Link>
          <Link href="/">
            <Button variant="secondary">Home</Button>
          </Link>
        </div>
      </Card>
    </div>
  );
}
