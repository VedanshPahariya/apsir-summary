import type { InputHTMLAttributes, ReactNode } from "react";
import { cn } from "@/lib/utils";
import { gridKeys } from "../grid";

/** Class for comboboxes and selects that sit on a ruled "form line". */
export const lineControl =
  "h-8 w-full rounded-none border-0 border-b border-input bg-transparent px-1 font-medium shadow-none hover:bg-transparent focus-visible:border-ring focus-visible:ring-0 data-[placeholder]:text-muted-foreground dark:bg-transparent dark:hover:bg-transparent";

/** LineField is one labelled blank on the paper card: label, then a ruled line. */
export function LineField({ label, children, className, error, htmlFor, required }: {
  label: string;
  children: ReactNode;
  className?: string;
  error?: string;
  htmlFor?: string;
  required?: boolean;
}) {
  return (
    <div className={cn("flex min-w-0 items-end gap-2", className)} title={error}>
      <label htmlFor={htmlFor} className={cn("shrink-0 pb-1.5 text-sm text-muted-foreground", error && "text-destructive")}>
        {label}
        {required && <span className="sr-only"> (required)</span>}
      </label>
      <div className={cn("min-w-0 flex-1", error && "[&_*]:border-destructive")}>{children}</div>
    </div>
  );
}

/** LineInput is a plain input on a ruled line. */
export function LineInput({ className, ...p }: InputHTMLAttributes<HTMLInputElement>) {
  return <input {...p} className={cn("sheet-line", className)} />;
}

/** NumCell is a numeric grid cell; text is filtered to digits (and a dot for overs). */
export function NumCell({ value, onValue, overs, invalid, title, r, c, className, ...p }: Omit<InputHTMLAttributes<HTMLInputElement>, "onChange" | "value"> & {
  value: string;
  onValue: (v: string) => void;
  overs?: boolean;
  invalid?: boolean;
  r?: number;
  c?: string;
}) {
  return (
    <input
      {...p}
      data-r={r}
      data-c={c}
      inputMode={overs ? "decimal" : "numeric"}
      value={value}
      title={title}
      aria-invalid={invalid || undefined}
      autoComplete="off"
      onKeyDown={gridKeys}
      onChange={(e) => onValue(e.target.value.replace(overs ? /[^\d.]/g : /[^\d]/g, ""))}
      className={cn("sheet-cell text-right tabular", invalid && "sheet-cell-invalid", className)}
    />
  );
}

/** SelectCell is a native select styled as a grid cell (fast to key through). */
export function SelectCell({ value, onValue, children, invalid, title, disabled, r, c, className, ...rest }: {
  value: string;
  onValue: (v: string) => void;
  children: ReactNode;
  invalid?: boolean;
  title?: string;
  disabled?: boolean;
  r?: number;
  c?: string;
  className?: string;
  "aria-label"?: string;
}) {
  return (
    <select
      {...rest}
      data-r={r}
      data-c={c}
      value={value}
      title={title}
      disabled={disabled}
      aria-invalid={invalid || undefined}
      onKeyDown={gridKeys}
      onChange={(e) => onValue(e.target.value)}
      className={cn("sheet-cell cursor-pointer pr-0", !value && "text-muted-foreground", invalid && "sheet-cell-invalid", className)}
    >
      {children}
    </select>
  );
}

/** Computed shows a value Go calculated; stale while the sheet has unsaved edits. */
export function Computed({ value, stale, className }: { value: string | number | null | undefined; stale?: boolean; className?: string }) {
  const v = value === null || value === undefined || value === "" ? "–" : value;
  return (
    <span className={cn("tabular", stale && "opacity-50", className)} title={stale ? "Updates when you save the sheet" : undefined}>
      {v}
    </span>
  );
}
