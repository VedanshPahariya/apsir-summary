import type { ReactNode } from "react";
import { Label } from "@/components/ui/label";
import { cn } from "@/lib/utils";
import type { AppError } from "@/lib/apperror";

/** errorFor returns Go's messages for a field path (or any path under it). */
export function errorFor(err: AppError | null | undefined, ...paths: string[]): string | undefined {
  if (!err?.details) return undefined;
  for (const p of paths) {
    for (const [k, v] of Object.entries(err.details)) {
      if (k === p || k.startsWith(p + ".")) return v.join(" ");
    }
  }
  return undefined;
}

export function Field({ label, htmlFor, error, hint, children, className, required }: {
  label: string;
  htmlFor?: string;
  error?: string;
  hint?: string;
  children: ReactNode;
  className?: string;
  required?: boolean;
}) {
  return (
    <div className={cn("space-y-1.5", className)}>
      <Label htmlFor={htmlFor} className={cn(error && "text-destructive")}>
        {label}
        {required && <span className="text-destructive">*</span>}
      </Label>
      {children}
      {error ? <p className="text-xs text-destructive">{error}</p> : hint ? <p className="text-xs text-muted-foreground">{hint}</p> : null}
    </div>
  );
}

/** FormError lists a top-level error not tied to a visible field. */
export function FormError({ err, shown }: { err: AppError | null | undefined; shown: string[] }) {
  if (!err) return null;
  const rest = Object.entries(err.details ?? {}).filter(([k]) => !shown.some((s) => k === s || k.startsWith(s + ".")));
  if (err.details && rest.length === 0) return null;
  return (
    <div role="alert" className="rounded-md border border-destructive/40 bg-destructive/5 p-3 text-sm text-destructive">
      <div className="font-medium">{err.message}</div>
      {rest.map(([k, v]) => (
        <div key={k} className="text-xs">
          {k}: {v.join(" ")}
        </div>
      ))}
    </div>
  );
}
