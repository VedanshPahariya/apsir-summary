import { useState, type ReactNode } from "react";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { cn } from "@/lib/utils";

/** One figure in a card's stat row. */
export interface RankStat {
  label: string;
  value: ReactNode;
  tone?: "up" | "down";
}

/** One ranked entry: a player or a team. */
export interface RankItem {
  id: string;
  name: string;
  /** Team for a player; record line for a team. */
  subtitle: string;
  /** Seed for the avatar colour (usually the team), so teammates match. */
  colorSeed: string;
  /** The figure the list is ranked by, shown large on the right. */
  primary: { value: string; label: string; tone?: "up" | "down" };
  stats: RankStat[];
  /** Numeric value of the ranked figure for the bar; null = no bar. */
  score: number | null;
  cap?: { color: "orange" | "purple"; title: string };
}

const palette = ["var(--chart-1)", "var(--chart-2)", "var(--chart-3)", "var(--chart-4)", "var(--chart-5)"];


export function initials(name: string) {
  const parts = name.trim().split(/\s+/).filter(Boolean);
  if (parts.length === 0) return "?";
  return ((parts[0][0] ?? "") + (parts.length > 1 ? parts[parts.length - 1][0] : (parts[0][1] ?? ""))).toUpperCase();
}

function Avatar({ name, color: c }: { name: string; color: string }) {
  return (
    <span
      aria-hidden
      className="flex size-11 shrink-0 items-center justify-center rounded-full font-display text-[15px] font-bold"
      style={{ background: `color-mix(in oklab, ${c} 16%, var(--card))`, color: `color-mix(in oklab, ${c} 75%, var(--foreground))`, boxShadow: `inset 0 0 0 1.5px color-mix(in oklab, ${c} 45%, transparent)` }}
    >
      {initials(name)}
    </span>
  );
}

/** Cap is the leader's cap: orange for runs, purple for wickets. */
function Cap({ color, title }: { color: "orange" | "purple"; title: string }) {
  const fill = color === "orange" ? "#ef7d1a" : "#7a3fb0";
  return (
    <svg viewBox="0 0 28 18" className="h-[15px] w-[23px] shrink-0" role="img" aria-label={title}>
      <title>{title}</title>
      <path d="M3 13.5C3 6.5 7.5 2 13.5 2S24 6.2 24 12.5V13.5Z" fill={fill} />
      <path d="M13 13.5H27.2C27.2 15.4 25 16.5 21.5 16.5H13Z" fill={fill} opacity=".8" />
      <path d="M13.5 2V13.5" stroke="#fff" strokeOpacity=".45" strokeWidth="1.1" />
      <circle cx="13.5" cy="2.4" r="1.4" fill="#fff" fillOpacity=".7" />
    </svg>
  );
}

function RankCard({ item, rank, share, leader, color }: { item: RankItem; rank: number; share: number; leader: boolean; color: string }) {
  const tone = (t?: "up" | "down") => (t === "up" ? "text-success" : t === "down" ? "text-destructive" : undefined);
  return (
    <li className={cn("relative overflow-hidden rounded-lg border bg-card", leader && "border-ring/50")}>
      <div className="flex items-center gap-3.5 px-4 pt-3 pb-3.5">
        <span className={cn("w-8 shrink-0 text-right font-display text-2xl leading-none font-bold tabular-nums", leader ? "text-ring" : "text-muted-foreground/70")}>
          {String(rank).padStart(2, "0")}
        </span>
        <Avatar name={item.name} color={color} />
        <div className="min-w-0 flex-1">
          <div className="flex min-w-0 items-center gap-1.5">
            <span className="truncate text-[15px] font-semibold">{item.name}</span>
            {item.cap && <Cap {...item.cap} />}
          </div>
          <div className="truncate text-[13px] text-muted-foreground">{item.subtitle}</div>
          <dl className="mt-1 flex flex-wrap gap-x-3.5 gap-y-0.5 text-[13px]">
            {item.stats.map((s) => (
              <div key={s.label} className="flex items-baseline gap-1">
                <dt className="text-muted-foreground">{s.label}</dt>
                <dd className={cn("font-medium tabular-nums", tone(s.tone))}>{s.value}</dd>
              </div>
            ))}
          </dl>
        </div>
        <div className="shrink-0 text-right">
          <div className={cn("font-display text-[1.75rem] leading-none font-bold tabular-nums", tone(item.primary.tone))}>{item.primary.value}</div>
          <div className="mt-0.5 text-xs text-muted-foreground">{item.primary.label}</div>
        </div>
      </div>
      {item.score !== null && (
        <div className="absolute inset-x-0 bottom-0 h-1 bg-muted" aria-hidden>
          <div className={cn("h-full", leader ? "bg-ring" : "bg-brand/70 dark:bg-brand-line")} style={{ width: `${Math.max(2, Math.round(share * 100))}%` }} />
        </div>
      )}
    </li>
  );
}

/**
 * RankList shows a leaderboard as ranked cards, in the order given. The bar
 * under each card compares the ranked figure with the leader's; for
 * lower-is-better figures (economy, average) the leader's bar is full and
 * the others shrink in proportion.
 */
export function RankList({ items, loading, lowerBetter, pageSize = 20, empty }: { items: RankItem[]; loading?: boolean; lowerBetter?: boolean; pageSize?: number; empty: ReactNode }) {
  const [shown, setShown] = useState(pageSize);
  if (loading) {
    return (
      <ul className="grid gap-3 lg:grid-cols-2" aria-busy>
        {Array.from({ length: 6 }, (_, i) => (
          <Skeleton key={i} className="h-[92px] rounded-lg" />
        ))}
      </ul>
    );
  }
  if (items.length === 0) return <>{empty}</>;
  const scores = items.map((i) => i.score).filter((s): s is number => s !== null && Number.isFinite(s));
  const best = scores.length ? (lowerBetter ? Math.min(...scores) : Math.max(...scores)) : 0;
  const share = (s: number | null) => {
    if (s === null || !Number.isFinite(s) || best === 0) return 0;
    if (lowerBetter) return s <= 0 ? 0 : Math.min(1, best / s);
    return Math.max(0, Math.min(1, s / best));
  };
  const visible = items.slice(0, shown);
  // Teams get colours in order of first appearance, so the first five differ.
  const seeds: string[] = [];
  for (const it of items) if (!seeds.includes(it.colorSeed)) seeds.push(it.colorSeed);
  const colorOf = (seed: string) => palette[seeds.indexOf(seed) % palette.length];
  return (
    <div className="@container space-y-2">
      <ol className="grid gap-3 @[64rem]:grid-cols-2">
        {visible.map((it, i) => (
          <RankCard key={it.id} item={it} rank={i + 1} share={share(it.score)} leader={i === 0} color={colorOf(it.colorSeed)} />
        ))}
      </ol>
      {items.length > visible.length && (
        <div className="flex justify-center">
          <Button variant="outline" size="sm" onClick={() => setShown((n) => n + pageSize * 2)}>
            Show more ({items.length - visible.length} left)
          </Button>
        </div>
      )}
    </div>
  );
}
