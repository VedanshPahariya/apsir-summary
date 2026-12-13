import { cn } from "@/lib/utils";

/**
 * BrandMark is a neutral placeholder (a stumps-and-ball glyph) until the
 * approved UPCA logo file is supplied (Q-D4). It never imitates the logo.
 */
export function BrandMark({ className }: { className?: string }) {
  return (
    <svg viewBox="0 0 40 40" className={cn("size-9", className)} aria-hidden>
      <rect width="40" height="40" rx="7" className="fill-sidebar-primary" />
      <g className="stroke-sidebar-primary-foreground" strokeWidth="2.4" strokeLinecap="round">
        <line x1="13" y1="12" x2="13" y2="29" />
        <line x1="20" y1="12" x2="20" y2="29" />
        <line x1="27" y1="12" x2="27" y2="29" />
        <line x1="11.5" y1="10.5" x2="28.5" y2="10.5" />
      </g>
      <circle cx="30.5" cy="29" r="3.2" className="fill-sidebar-primary-foreground" />
    </svg>
  );
}

export function BrandName({ className, compact }: { className?: string; compact?: boolean }) {
  return (
    <div className={cn("leading-tight", className)}>
      <div className="font-semibold tracking-tight">UPCA Cricket Summary</div>
      {!compact && <div className="text-xs opacity-70">by AP Sir, Uttar Pradesh Cricket Association</div>}
    </div>
  );
}
