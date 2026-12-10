import type { InputHTMLAttributes, KeyboardEvent, SelectHTMLAttributes } from "react";
import { cn } from "@/lib/utils";

/**
 * Grid cells for card-like entry. Tab moves along a row (native); Enter and
 * the arrow keys up/down move to the same column in the next/previous row.
 */
export function gridKeys(e: KeyboardEvent<HTMLElement>) {
  const el = e.currentTarget;
  const grid = el.closest("[data-grid]");
  const r = Number(el.dataset.r);
  const c = el.dataset.c;
  if (!grid || Number.isNaN(r) || !c) return;
  let next: number | null = null;
  if (e.key === "Enter" || (e.key === "ArrowDown" && el.tagName === "INPUT")) next = r + 1;
  if (e.key === "ArrowUp" && el.tagName === "INPUT") next = r - 1;
  if (next === null) return;
  const t = grid.querySelector<HTMLElement>(`[data-r="${next}"][data-c="${c}"]`);
  if (t) {
    e.preventDefault();
    t.focus();
    if (t instanceof HTMLInputElement) t.select();
  }
}

const cellBase =
  "h-8 w-full min-w-0 rounded-sm border border-transparent bg-transparent px-1.5 text-sm outline-none transition-colors hover:border-input focus:border-ring focus:bg-background focus:ring-2 focus:ring-ring/30";

export function CellInput({ invalid, className, r, c, ...p }: InputHTMLAttributes<HTMLInputElement> & { invalid?: boolean; r: number; c: string }) {
  return (
    <input
      {...p}
      data-r={r}
      data-c={c}
      onKeyDown={gridKeys}
      aria-invalid={invalid || undefined}
      className={cn(cellBase, "tabular", invalid && "border-destructive bg-destructive/5", className)}
    />
  );
}

export function CellSelect({ invalid, className, r, c, children, ...p }: SelectHTMLAttributes<HTMLSelectElement> & { invalid?: boolean; r: number; c: string }) {
  return (
    <select
      {...p}
      data-r={r}
      data-c={c}
      onKeyDown={gridKeys}
      aria-invalid={invalid || undefined}
      className={cn(cellBase, "cursor-pointer appearance-auto bg-transparent dark:[color-scheme:dark]", invalid && "border-destructive bg-destructive/5", className)}
    >
      {children}
    </select>
  );
}

/** num converts a cell string to an integer (or null for blank). */
export function num(s: string): number | null {
  if (s.trim() === "") return null;
  const n = Number(s);
  return Number.isFinite(n) ? Math.trunc(n) : null;
}

/** cellError finds Go's message for entries.<i>.<field>. */
export function cellError(details: Record<string, string[]> | undefined, prefix: string, i: number, ...fields: string[]): string | undefined {
  if (!details) return undefined;
  for (const f of fields) {
    const m = details[`${prefix}.${i}.${f}`];
    if (m) return m.join(" ");
  }
  return undefined;
}
