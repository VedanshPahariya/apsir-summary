import { cn } from "@/lib/utils";

// Empty until `go run ./scripts/setlogo` adds the file (src/assets/README.md).
const logo = Object.values(import.meta.glob<string>("../assets/upca-logo.png", { eager: true, query: "?url", import: "default" }))[0];

/** UpcaLogo is the UPCA logo alone, for light surfaces; nothing without the file. */
export function UpcaLogo({ className }: { className?: string }) {
  return logo ? <img src={logo} alt="UPCA logo" className={cn("size-11 shrink-0 object-contain", className)} /> : null;
}

/**
 * BrandMark is the UPCA logo on a white tile, so it reads on every theme.
 * Without the logo file it is a neutral stumps-and-ball placeholder, which
 * never imitates the logo.
 */
export function BrandMark({ className }: { className?: string }) {
  if (logo) return <img src={logo} alt="" className={cn("size-9 shrink-0 rounded-md bg-white object-contain p-0.5", className)} />;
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
