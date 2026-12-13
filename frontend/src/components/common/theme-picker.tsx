import { Check } from "lucide-react";
import { themes, useTheme } from "@/lib/theme";
import { cn } from "@/lib/utils";

/** Swatch shows a theme's 60-30-10 split as proportional bands. */
function Swatch({ colors, className }: { colors: [string, string, string]; className?: string }) {
  return (
    <span className={cn("flex h-9 w-full overflow-hidden rounded-sm ring-1 ring-black/10", className)} aria-hidden>
      <span style={{ background: colors[0], flex: 6 }} />
      <span style={{ background: colors[1], flex: 3 }} />
      <span style={{ background: colors[2], flex: 1 }} />
    </span>
  );
}

/** ThemePicker lists the four themes as selectable cards. */
export function ThemePicker({ compact }: { compact?: boolean }) {
  const { theme, setTheme } = useTheme();
  return (
    <div role="radiogroup" aria-label="Colour theme" className={cn("grid gap-3", compact ? "grid-cols-2" : "sm:grid-cols-2 lg:grid-cols-4")}>
      {themes.map((t) => {
        const on = t.id === theme;
        return (
          <button
            key={t.id}
            type="button"
            role="radio"
            aria-checked={on}
            onClick={() => setTheme(t.id)}
            className={cn(
              "group relative flex flex-col gap-2 rounded-md border bg-card p-2.5 text-left outline-none transition-colors hover:border-ring/60 focus-visible:ring-2 focus-visible:ring-ring",
              on && "border-ring ring-1 ring-ring",
            )}
          >
            <Swatch colors={t.swatches} />
            <span className="flex items-center gap-1.5 text-sm font-semibold">
              {t.name}
              {t.dark && <span className="rounded-sm bg-muted px-1 text-[11px] font-medium text-muted-foreground">Dark</span>}
              {on && <Check className="ml-auto size-4 text-ring" />}
            </span>
            {!compact && <span className="text-xs leading-snug text-muted-foreground">{t.description}</span>}
          </button>
        );
      })}
    </div>
  );
}
