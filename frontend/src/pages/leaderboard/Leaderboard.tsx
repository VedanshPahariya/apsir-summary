import { useMemo, useState, type ReactNode } from "react";
import { LayoutList, Table2 } from "lucide-react";
import { useNavigate, useSearchParams } from "react-router";
import type { ColumnDef } from "@tanstack/react-table";
import { Bar, BarChart, CartesianGrid, XAxis, YAxis } from "recharts";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { ChartContainer, ChartTooltip, ChartTooltipContent, type ChartConfig } from "@/components/ui/chart";
import { Label } from "@/components/ui/label";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group";
import { BIFilterBar, describeRange, useBIFilters } from "@/components/common/bi-filters";
import { DataTable } from "@/components/common/data-table";
import { cleanParams, ExportMenu } from "@/components/common/export-menu";
import { EmptyState, LoadingBlock, Page, PageHeader } from "@/components/common/page";
import { SimpleSelect } from "@/components/common/select";
import { MatchStatus } from "@/components/common/status";
import { ReportService, type F, type R } from "@/lib/api";
import type { AppError } from "@/lib/apperror";
import { formatDate, formatMonth, statusLabel } from "@/lib/format";
import { useApi } from "@/lib/query";
import { findingLabel } from "@/pages/matches/ScorecardView";
import { RankList, type RankItem, type RankStat } from "./RankList";

const tabs = [
  { id: "batting", label: "Batting" },
  { id: "bowling", label: "Bowling" },
  { id: "fielding", label: "Fielding" },
  { id: "teams", label: "Teams" },
  { id: "results", label: "Results" },
  { id: "matches", label: "Matches" },
  { id: "players", label: "Players" },
  { id: "quality", label: "Data quality" },
] as const;

/** sortComputed orders by a Computed value; nulls last. */
const byComputed = (get: (r: any) => F.Computed) => (a: any, b: any) => {
  const x = get(a.original), y = get(b.original);
  if (x.null && y.null) return 0;
  if (x.null) return -1;
  if (y.null) return 1;
  return Number(x.value) - Number(y.value); // display-only ordering of already-computed values
};

function Bars({ rows, label, color, horizontal }: { rows: { name: string; value: number }[]; label: string; color: string; horizontal?: boolean }) {
  const config = { value: { label, color } } satisfies ChartConfig;
  if (rows.length === 0) return null;
  return horizontal ? (
    <ChartContainer config={config} className="w-full" style={{ height: Math.max(140, rows.length * 30) }}>
      <BarChart data={rows} layout="vertical" margin={{ right: 28 }}>
        <XAxis type="number" hide allowDecimals={false} />
        <YAxis type="category" dataKey="name" width={170} tickLine={false} axisLine={false} tick={{ fontSize: 12 }} />
        <ChartTooltip cursor={false} content={<ChartTooltipContent />} />
        <Bar dataKey="value" fill="var(--color-value)" radius={3} maxBarSize={18} label={{ position: "right", fontSize: 11, className: "fill-foreground" }} />
      </BarChart>
    </ChartContainer>
  ) : (
    <ChartContainer config={config} className="h-60 w-full">
      <BarChart data={rows} margin={{ left: -16 }}>
        <CartesianGrid vertical={false} />
        <XAxis dataKey="name" tickLine={false} axisLine={false} tick={{ fontSize: 11 }} interval={0} />
        <YAxis allowDecimals={false} tickLine={false} axisLine={false} width={40} />
        <ChartTooltip content={<ChartTooltipContent />} />
        <Bar dataKey="value" fill="var(--color-value)" radius={[3, 3, 0, 0]} maxBarSize={48} />
      </BarChart>
    </ChartContainer>
  );
}

// ── Grouping ───────────────────────────────────────────────────────────

/** How a leaderboard is split: one overall table, or one per group. */
type GroupBy = "overall" | "tournament" | "zone" | "category";

const groupByOptions: { value: GroupBy; label: string }[] = [
  { value: "overall", label: "Overall" },
  { value: "tournament", label: "By tournament" },
  { value: "zone", label: "By zone" },
  { value: "category", label: "By category" },
];

interface Group {
  key: string;
  label: string;
  hint: string;
  filters: R.Filters;
}

/** useGroups lists the tournaments, zones or categories that have counting
 *  matches under the page filters, each with the filter that selects it. */
function useGroups(f: R.Filters, by: GroupBy) {
  const byT = useApi(["lb-groups-t", f], () => ReportService.MatchesByTournament(f), { enabled: by === "tournament" });
  const byZ = useApi(["lb-groups-z", f], () => ReportService.MatchesByZoneCategory(f), { enabled: by === "zone" || by === "category" });
  const groups = useMemo<Group[]>(() => {
    const count = (n: number) => `${n} completed ${n === 1 ? "match" : "matches"}`;
    if (by === "tournament") {
      return (byT.data ?? []).filter((g) => g.key && g.completed > 0).map((g) => ({ key: g.key, label: g.label, hint: count(g.completed), filters: { ...f, tournament_id: g.key } }));
    }
    if (by === "zone" || by === "category") {
      const acc = new Map<string, Group & { n: number }>();
      for (const g of byZ.data ?? []) {
        const [zone, cat] = g.key.split("|");
        const key = by === "zone" ? zone : cat;
        if (!key || g.completed === 0) continue;
        const label = by === "zone" ? g.label : g.secondary ?? "";
        const x = acc.get(key) ?? { key, label, hint: "", n: 0, filters: by === "zone" ? { ...f, zone_id: key } : { ...f, competition_category_id: key } };
        x.n += g.completed;
        acc.set(key, x);
      }
      return [...acc.values()].map((x) => ({ ...x, hint: count(x.n) })).sort((a, b) => a.label.localeCompare(b.label));
    }
    return [];
  }, [by, byT.data, byZ.data, f]);
  return { groups, loading: byT.isLoading || byZ.isLoading };
}

/** Grouped renders one leaderboard per group, or the overall one. */
function Grouped({ f, by, render, download, empty }: { f: R.Filters; by: GroupBy; render: (gf: R.Filters, grouped: boolean) => ReactNode; download: (gf: R.Filters) => ReactNode; empty: string }) {
  const { groups, loading } = useGroups(f, by);
  if (by === "overall") return <>{render(f, false)}</>;
  if (loading) return <LoadingBlock rows={6} />;
  if (groups.length === 0) return <EmptyState title={empty} hint="Only completed and finalized matches count. Matches without a zone are left out of the zone view." />;
  return (
    <div className="space-y-6">
      {groups.map((g) => (
        <section key={g.key} aria-label={g.label} className="space-y-2">
          <div className="flex items-baseline gap-3 border-b-2 border-brand pb-1">
            <h3 className="font-display text-lg font-bold">{g.label}</h3>
            <span className="text-sm text-muted-foreground">{g.hint}</span>
            <div className="ml-auto self-center">{download(g.filters)}</div>
          </div>
          {render(g.filters, true)}
        </section>
      ))}
    </div>
  );
}

/** Shows the top rows of a grouped table, with the rest one click away. */
function useTop<T>(rows: T[], grouped: boolean, n = 10) {
  const [all, setAll] = useState(false);
  const shown = grouped && !all ? rows.slice(0, n) : rows;
  const more = grouped && rows.length > n ? (
    <Button variant="ghost" size="sm" className="text-muted-foreground" onClick={() => setAll((x) => !x)}>
      {all ? "Show top 10" : `Show all ${rows.length}`}
    </Button>
  ) : null;
  return { shown, more };
}

// ── Boards ─────────────────────────────────────────────────────────────

type View = "cards" | "table";

interface SortOption {
  value: string;
  label: string;
}

/** num reads a Computed value for the bar only (ordering comes from Go). */
const num = (c: F.Computed) => (c.null || c.value === null ? null : Number(c.value));

/** Board is one leaderboard (one group, or overall) as cards or a table. */
function Board<T>({ rows, loading, error, view, grouped, toItem, lowerBetter, columns, empty }: {
  rows: T[];
  loading: boolean;
  error: AppError | null;
  view: View;
  grouped: boolean;
  toItem: (row: T, rank: number) => RankItem;
  lowerBetter?: boolean;
  columns: ColumnDef<T, unknown>[];
  empty: ReactNode;
}) {
  const { shown, more } = useTop(rows, grouped && view === "table");
  if (error) return <DataTable columns={columns} data={[]} error={error} />;
  if (view === "table") {
    return (
      <div className="space-y-2">
        <DataTable columns={columns} data={shown} loading={loading} dense empty={empty} />
        {more}
      </div>
    );
  }
  return <RankList items={rows.map((r, i) => toItem(r, i + 1))} loading={loading} lowerBetter={lowerBetter} pageSize={grouped ? 6 : 20} empty={empty} />;
}

// ── Batting ────────────────────────────────────────────────────────────

const battingSorts: SortOption[] = [
  { value: "runs", label: "Most runs" }, { value: "average", label: "Best average" }, { value: "strike_rate", label: "Best strike rate" },
  { value: "high_score", label: "Highest score" }, { value: "hundreds", label: "Most hundreds" }, { value: "fifties", label: "Most fifties" },
  { value: "sixes", label: "Most sixes" },
];

function battingItem(sort: string) {
  return (r: R.BattingRow, rank: number): RankItem => {
    const stats: RankStat[] = [
      { label: "Inn", value: r.innings },
      { label: "Runs", value: r.runs },
      { label: "Avg", value: r.average.display },
      { label: "SR", value: r.strike_rate.display },
    ];
    const primary = {
      runs: { value: String(r.runs), label: "runs", score: r.runs },
      average: { value: r.average.display, label: "average", score: num(r.average) },
      strike_rate: { value: r.strike_rate.display, label: "strike rate", score: num(r.strike_rate) },
      high_score: { value: r.high_score, label: "highest score", score: parseInt(r.high_score, 10) || 0 },
      hundreds: { value: String(r.hundreds), label: r.hundreds === 1 ? "hundred" : "hundreds", score: r.hundreds },
      fifties: { value: String(r.fifties), label: r.fifties === 1 ? "fifty" : "fifties", score: r.fifties },
      sixes: { value: String(r.sixes), label: "sixes", score: r.sixes },
    }[sort] ?? { value: String(r.runs), label: "runs", score: r.runs };
    // The ranked figure is shown large, so drop it from the small row.
    const label = { runs: "Runs", average: "Avg", strike_rate: "SR" }[sort];
    return {
      id: r.player_id, name: r.player, subtitle: r.team || "No team", colorSeed: r.team || r.player,
      primary, score: primary.score, stats: stats.filter((s) => s.label !== label),
      cap: rank === 1 && sort === "runs" ? { color: "orange", title: "Orange cap: most runs" } : undefined,
    };
  };
}

function battingColumns(): ColumnDef<R.BattingRow, unknown>[] {
  return [
    { header: "#", id: "rank", enableSorting: false, meta: { align: "right", width: "48px" }, cell: ({ row }) => row.index + 1 },
    { header: "Batter", accessorKey: "player", cell: ({ row }) => <span className="font-medium">{row.original.player}</span> },
    { header: "Team", accessorKey: "team" },
    { header: "M", accessorKey: "matches", meta: { align: "right" } },
    { header: "Inns", accessorKey: "innings", meta: { align: "right" } },
    { header: "NO", accessorKey: "not_outs", meta: { align: "right" } },
    { header: "Runs", accessorKey: "runs", meta: { align: "right" }, cell: ({ row }) => <span className="font-semibold">{row.original.runs}</span> },
    { header: "Balls", accessorKey: "balls", meta: { align: "right" } },
    { header: "HS", accessorKey: "high_score", meta: { align: "right" } },
    { header: "Avg", id: "avg", accessorFn: (r) => r.average.display, sortingFn: byComputed((r) => r.average), meta: { align: "right" } },
    { header: "SR", id: "sr", accessorFn: (r) => r.strike_rate.display, sortingFn: byComputed((r) => r.strike_rate), meta: { align: "right" } },
    { header: "50s", accessorKey: "fifties", meta: { align: "right" } },
    { header: "100s", accessorKey: "hundreds", meta: { align: "right" } },
    { header: "4s", accessorKey: "fours", meta: { align: "right" } },
    { header: "6s", accessorKey: "sixes", meta: { align: "right" } },
  ];
}

function BattingBoard({ f, sort, view, grouped }: BoardProps) {
  // Everyone who batted at least once is ranked; there is no qualifying minimum.
  const q = useApi(["lb-bat", f, sort], () => ReportService.BattingLeaderboard(f, sort, 1, 0));
  const columns = useMemo(battingColumns, []);
  return (
    <Board rows={q.data ?? []} loading={q.isLoading} error={q.error} view={view} grouped={grouped} toItem={battingItem(sort)} columns={columns}
      empty={<EmptyState title="No batting in completed matches" hint="Only completed and finalized matches count for statistics." />} />
  );
}

// ── Bowling ────────────────────────────────────────────────────────────

const bowlingSorts: SortOption[] = [
  { value: "wickets", label: "Most wickets" }, { value: "economy", label: "Best economy" }, { value: "average", label: "Best average" },
  { value: "strike_rate", label: "Best strike rate" }, { value: "maidens", label: "Most maidens" }, { value: "overs", label: "Most overs" },
];

function bowlingItem(sort: string) {
  return (r: R.BowlingRow, rank: number): RankItem => {
    const stats: RankStat[] = [
      { label: "M", value: r.matches },
      { label: "W", value: r.wickets },
      { label: "Econ", value: r.economy.display },
      { label: "Avg", value: r.average.display },
      { label: "Best", value: r.best },
    ];
    const primary = {
      wickets: { value: String(r.wickets), label: r.wickets === 1 ? "wicket" : "wickets", score: r.wickets },
      economy: { value: r.economy.display, label: "economy", score: num(r.economy) },
      average: { value: r.average.display, label: "average", score: num(r.average) },
      strike_rate: { value: r.strike_rate.display, label: "balls per wicket", score: num(r.strike_rate) },
      maidens: { value: String(r.maidens), label: r.maidens === 1 ? "maiden" : "maidens", score: r.maidens },
      overs: { value: r.overs.overs, label: "overs", score: r.overs.legal_balls },
    }[sort] ?? { value: String(r.wickets), label: "wickets", score: r.wickets };
    const label = { wickets: "W", economy: "Econ", average: "Avg" }[sort];
    return {
      id: r.player_id, name: r.player, subtitle: r.team || "No team", colorSeed: r.team || r.player,
      primary, score: primary.score, stats: stats.filter((s) => s.label !== label),
      cap: rank === 1 && sort === "wickets" ? { color: "purple", title: "Purple cap: most wickets" } : undefined,
    };
  };
}

function bowlingColumns(): ColumnDef<R.BowlingRow, unknown>[] {
  return [
    { header: "#", id: "rank", enableSorting: false, meta: { align: "right", width: "48px" }, cell: ({ row }) => row.index + 1 },
    { header: "Bowler", accessorKey: "player", cell: ({ row }) => <span className="font-medium">{row.original.player}</span> },
    { header: "Team", accessorKey: "team" },
    { header: "M", accessorKey: "matches", meta: { align: "right" } },
    { header: "Overs", id: "overs", accessorFn: (r) => r.overs.legal_balls, cell: ({ row }) => row.original.overs.overs, meta: { align: "right" } },
    { header: "Mdns", accessorKey: "maidens", meta: { align: "right" } },
    { header: "Runs", accessorKey: "runs", meta: { align: "right" } },
    { header: "Wkts", accessorKey: "wickets", meta: { align: "right" }, cell: ({ row }) => <span className="font-semibold">{row.original.wickets}</span> },
    { header: "Best", accessorKey: "best", meta: { align: "right" } },
    { header: "Avg", id: "avg", accessorFn: (r) => r.average.display, sortingFn: byComputed((r) => r.average), meta: { align: "right" } },
    { header: "Econ", id: "econ", accessorFn: (r) => r.economy.display, sortingFn: byComputed((r) => r.economy), meta: { align: "right" } },
    { header: "SR", id: "sr", accessorFn: (r) => r.strike_rate.display, sortingFn: byComputed((r) => r.strike_rate), meta: { align: "right" } },
  ];
}

function BowlingBoard({ f, sort, view, grouped }: BoardProps) {
  const q = useApi(["lb-bowl", f, sort], () => ReportService.BowlingLeaderboard(f, sort, 0, 0));
  const columns = useMemo(bowlingColumns, []);
  return (
    <Board rows={q.data ?? []} loading={q.isLoading} error={q.error} view={view} grouped={grouped} toItem={bowlingItem(sort)} columns={columns}
      lowerBetter={sort === "economy" || sort === "average" || sort === "strike_rate"}
      empty={<EmptyState title="No bowling in completed matches" hint="Only completed and finalized matches count for statistics." />} />
  );
}

// ── Fielding ───────────────────────────────────────────────────────────

const fieldingSorts: SortOption[] = [
  { value: "dismissals", label: "Most dismissals" }, { value: "catches", label: "Most catches" },
  { value: "stumpings", label: "Most stumpings" }, { value: "run_outs", label: "Most run outs" },
];

function fieldingItem(sort: string) {
  return (r: R.FieldingRow): RankItem => {
    const stats: RankStat[] = [
      { label: "M", value: r.matches },
      { label: "Dismissals", value: r.dismissals },
      { label: "Catches", value: r.catches },
      { label: "Stumpings", value: r.stumpings },
      { label: "Run outs", value: r.run_outs },
    ];
    const key = { dismissals: "Dismissals", catches: "Catches", stumpings: "Stumpings", run_outs: "Run outs" }[sort] ?? "Dismissals";
    const value = { dismissals: r.dismissals, catches: r.catches, stumpings: r.stumpings, run_outs: r.run_outs }[sort] ?? r.dismissals;
    return {
      id: r.player_id, name: r.player, subtitle: r.team || "No team", colorSeed: r.team || r.player,
      primary: { value: String(value), label: key.toLowerCase(), score: value } as RankItem["primary"], score: value,
      stats: stats.filter((s) => s.label !== key),
    };
  };
}

function fieldingColumns(): ColumnDef<R.FieldingRow, unknown>[] {
  return [
    { header: "#", id: "rank", enableSorting: false, meta: { align: "right", width: "48px" }, cell: ({ row }) => row.index + 1 },
    { header: "Fielder", accessorKey: "player", cell: ({ row }) => <span className="font-medium">{row.original.player}</span> },
    { header: "Team", accessorKey: "team" },
    { header: "M", accessorKey: "matches", meta: { align: "right" } },
    { header: "Dismissals", accessorKey: "dismissals", meta: { align: "right" }, cell: ({ row }) => <span className="font-semibold">{row.original.dismissals}</span> },
    { header: "Catches", accessorKey: "catches", meta: { align: "right" } },
    { header: "Stumpings", accessorKey: "stumpings", meta: { align: "right" } },
    { header: "Run outs", accessorKey: "run_outs", meta: { align: "right" } },
  ];
}

function FieldingBoard({ f, sort, view, grouped }: BoardProps) {
  const q = useApi(["lb-field", f, sort], () => ReportService.FieldingLeaderboard(f, sort, 0));
  const columns = useMemo(fieldingColumns, []);
  return (
    <Board rows={q.data ?? []} loading={q.isLoading} error={q.error} view={view} grouped={grouped} toItem={fieldingItem(sort)} columns={columns}
      empty={<EmptyState title="No fielding dismissals in completed matches" hint="Catches, stumpings and run outs count when a fielder from the squad is named." />} />
  );
}

// ── Teams ──────────────────────────────────────────────────────────────

const teamSorts: SortOption[] = [
  { value: "won", label: "Most wins" }, { value: "net_run_rate", label: "Best net run rate" }, { value: "run_quotient", label: "Best run quotient" },
  { value: "run_rate", label: "Most runs per over" }, { value: "over_rate", label: "Fastest over rate" },
];

/** signed shows a positive net run rate with a plus sign, as tables do. */
const signed = (c: F.Computed) => (c.null ? c.display : c.value && !c.value.startsWith("-") && c.value !== "0.00" ? `+${c.display}` : c.display);
const nrrTone = (c: F.Computed): "up" | "down" | undefined => (c.null || c.value === "0.00" ? undefined : c.value?.startsWith("-") ? "down" : "up");

function teamItem(sort: string) {
  return (r: R.StandingRow): RankItem => {
    const stats: RankStat[] = [
      { label: "P", value: r.played },
      { label: "W", value: r.won },
      { label: "L", value: r.lost },
      ...(r.no_decision ? [{ label: "ND", value: r.no_decision }] : []),
      { label: "NRR", value: signed(r.net_run_rate), tone: nrrTone(r.net_run_rate) },
      { label: "RQ", value: r.run_quotient.display },
    ];
    const primary = {
      won: { value: String(r.won), label: r.won === 1 ? "win" : "wins", score: r.won },
      net_run_rate: { value: signed(r.net_run_rate), label: "net run rate", score: num(r.net_run_rate), tone: nrrTone(r.net_run_rate) },
      run_quotient: { value: r.run_quotient.display, label: "run quotient", score: num(r.run_quotient) },
      run_rate: { value: r.run_rate.display, label: "runs per over", score: num(r.run_rate) },
      over_rate: { value: r.over_rate.display, label: "overs per hour", score: num(r.over_rate) },
    }[sort] ?? { value: String(r.won), label: "wins", score: r.won };
    const label = { won: "W", net_run_rate: "NRR", run_quotient: "RQ" }[sort];
    // NRR can be negative, so its bar would mislead; it shows as a signed figure only.
    return {
      id: r.team_id, name: r.team, subtitle: `Scored ${r.runs_for}/${r.wickets_lost} in ${r.overs_for.overs} ov, conceded ${r.runs_against}/${r.wickets_taken} in ${r.overs_against.overs} ov`,
      colorSeed: r.team, primary, score: sort === "net_run_rate" ? null : primary.score, stats: stats.filter((s) => s.label !== label),
    };
  };
}

function teamColumns(): ColumnDef<R.StandingRow, unknown>[] {
  return [
    { header: "#", id: "rank", enableSorting: false, meta: { align: "right", width: "48px" }, cell: ({ row }) => row.index + 1 },
    { header: "Team", accessorKey: "team", cell: ({ row }) => <span className="font-medium">{row.original.team}</span> },
    { header: "P", accessorKey: "played", meta: { align: "right" } },
    { header: "W", accessorKey: "won", meta: { align: "right" }, cell: ({ row }) => <span className="font-semibold">{row.original.won}</span> },
    { header: "L", accessorKey: "lost", meta: { align: "right" } },
    { header: "ND", accessorKey: "no_decision", meta: { align: "right" } },
    { header: "For", id: "for", accessorFn: (r) => r.runs_for, cell: ({ row }) => `${row.original.runs_for}/${row.original.wickets_lost} (${row.original.overs_for.overs})`, meta: { align: "right" } },
    { header: "Against", id: "against", accessorFn: (r) => r.runs_against, cell: ({ row }) => `${row.original.runs_against}/${row.original.wickets_taken} (${row.original.overs_against.overs})`, meta: { align: "right" } },
    { header: "Runs/over", id: "rr", accessorFn: (r) => r.run_rate.display, sortingFn: byComputed((r) => r.run_rate), meta: { align: "right" } },
    {
      header: "NRR", id: "nrr", accessorFn: (r) => r.net_run_rate.display, sortingFn: byComputed((r) => r.net_run_rate), meta: { align: "right" },
      cell: ({ row }) => {
        const t = nrrTone(row.original.net_run_rate);
        return <span className={t === "down" ? "font-semibold text-destructive" : t === "up" ? "font-semibold text-success" : "font-semibold"}>{signed(row.original.net_run_rate)}</span>;
      },
    },
    { header: "RQ", id: "rq", accessorFn: (r) => r.run_quotient.display, sortingFn: byComputed((r) => r.run_quotient), meta: { align: "right" } },
    { header: "Over rate", id: "or", accessorFn: (r) => r.over_rate.display, sortingFn: byComputed((r) => r.over_rate), meta: { align: "right" } },
  ];
}

function TeamsBoard({ f, sort, view, grouped }: BoardProps) {
  const q = useApi(["lb-teams", f, sort], () => ReportService.TeamStandings(f, sort));
  const columns = useMemo(teamColumns, []);
  return (
    <Board rows={q.data ?? []} loading={q.isLoading} error={q.error} view={view} grouped={grouped} toItem={teamItem(sort)} columns={columns}
      empty={<EmptyState title="No completed matches" hint="Team standings count completed and finalized matches." />} />
  );
}

function TeamsKey() {
  return (
    <dl className="grid gap-x-6 gap-y-1 rounded-md border bg-card p-3 text-xs text-muted-foreground sm:grid-cols-2 xl:grid-cols-4">
      <div><dt className="inline font-semibold text-foreground">ND</dt> <dd className="inline">tied, no result or abandoned.</dd></div>
      <div><dt className="inline font-semibold text-foreground">NRR</dt> <dd className="inline">runs scored ÷ overs faced − runs conceded ÷ overs bowled. A side bowled out counts its full overs.</dd></div>
      <div><dt className="inline font-semibold text-foreground">RQ</dt> <dd className="inline">(runs scored ÷ wickets lost) ÷ (runs conceded ÷ wickets taken).</dd></div>
      <div><dt className="inline font-semibold text-foreground">Over rate</dt> <dd className="inline">overs bowled per hour, from innings with a recorded time.</dd></div>
    </dl>
  );
}

// ── One tab for every board ────────────────────────────────────────────

interface BoardProps {
  f: R.Filters;
  sort: string;
  view: View;
  grouped: boolean;
}

const boards = {
  batting: { sorts: battingSorts, dataset: "batting", extra: { min_innings: 1 }, Board: BattingBoard, empty: "No batting in completed matches",
    note: "Strike rate counts the balls entered for each batter (legal balls and no-balls, not wides). Average is runs ÷ times out." },
  bowling: { sorts: bowlingSorts, dataset: "bowling", extra: { min_balls: 0 }, Board: BowlingBoard, empty: "No bowling in completed matches",
    note: "Balls bowled leave out wides and no-balls. Strike rate is balls ÷ wickets; economy is runs ÷ overs." },
  fielding: { sorts: fieldingSorts, dataset: "fielding", extra: {}, Board: FieldingBoard, empty: "No fielding dismissals in completed matches",
    note: "Catches, stumpings and run outs credited to a named fielder. Substitutes entered by name are not ranked." },
  teams: { sorts: teamSorts, dataset: "standings", extra: {}, Board: TeamsBoard, empty: "No completed matches", note: "" },
} as const;

type BoardKind = keyof typeof boards;

function BoardTab({ kind, f, by, sp, setOpt }: TabProps & { kind: BoardKind }) {
  const b = boards[kind];
  const sort = sp.get("sort") || b.sorts[0].value;
  const view = (sp.get("view") as View) || "cards";
  const download = (gf: R.Filters) => <ExportMenu label="Download" dataset={b.dataset} params={cleanParams({ ...gf, sort, ...b.extra })} />;
  const BoardC = b.Board;
  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-end gap-3">
        <SimpleSelect className="w-52" options={[...b.sorts]} value={sort} onChange={(v) => setOpt("sort", v ?? b.sorts[0].value)} placeholder="Rank by" />
        <ToggleGroup type="single" variant="outline" size="sm" value={view} onValueChange={(v) => v && setOpt("view", v === "cards" ? "" : v)} aria-label="Show as">
          <ToggleGroupItem value="cards" className="gap-1.5 px-3" aria-label="Cards">
            <LayoutList className="size-4" /> Cards
          </ToggleGroupItem>
          <ToggleGroupItem value="table" className="gap-1.5 px-3" aria-label="Table">
            <Table2 className="size-4" /> Table
          </ToggleGroupItem>
        </ToggleGroup>
        {b.note && <p className="max-w-xl pb-1.5 text-xs text-muted-foreground">{b.note}</p>}
        <div className="ml-auto">{by === "overall" && download(f)}</div>
      </div>
      <Grouped f={f} by={by} download={download} empty={b.empty} render={(gf, grouped) => <BoardC f={gf} sort={sort} view={view} grouped={grouped} />} />
      {kind === "teams" && <TeamsKey />}
    </div>
  );
}

// ── Shared bits ────────────────────────────────────────────────────────

interface TabProps {
  f: R.Filters;
  by: GroupBy;
  sp: URLSearchParams;
  setOpt: (k: string, v: string) => void;
}

function Results({ f }: { f: R.Filters }) {
  const nav = useNavigate();
  const q = useApi(["rep-results", f], () => ReportService.Results(f, 1000));
  const cols = useMemo<ColumnDef<R.Result, unknown>[]>(
    () => [
      { header: "Date", accessorKey: "match_date", cell: ({ row }) => formatDate(row.original.match_date), meta: { width: "120px" } },
      { header: "Match", id: "match", accessorFn: (r) => `${r.team_a} vs ${r.team_b}`, cell: ({ row }) => <span className="font-medium">{row.original.team_a} vs {row.original.team_b}</span> },
      { header: "Tournament", accessorKey: "tournament" },
      { header: "Result", accessorKey: "result_type" },
      { header: "Winner", accessorFn: (r) => r.winner ?? "—" },
      { header: "Margin", accessorFn: (r) => r.margin ?? "—" },
      { header: "Man of the match", accessorFn: (r) => r.player_of_match ?? "—" },
      { header: "Status", accessorKey: "status", cell: ({ row }) => <MatchStatus status={row.original.status} /> },
    ],
    [],
  );
  return (
    <div className="space-y-3">
      <div className="flex justify-end">
        <ExportMenu dataset="results" params={cleanParams({ ...f })} />
      </div>
      <DataTable columns={cols} data={q.data ?? []} loading={q.isLoading} error={q.error} onRowClick={(r) => nav(`/matches/${r.match_id}`)} empty={<EmptyState title="No results in this range" />} />
    </div>
  );
}

function Matches({ f }: { f: R.Filters }) {
  const byT = useApi(["rep-byt", f], () => ReportService.MatchesByTournament(f));
  const byZ = useApi(["rep-byz", f], () => ReportService.MatchesByZoneCategory(f));
  const months = useApi(["months", JSON.stringify(f)], () => ReportService.MatchesByMonth(f));
  const gcols = (first: string): ColumnDef<R.Grouping, unknown>[] => [
    { header: first, accessorKey: "label", cell: ({ row }) => <span className="font-medium">{row.original.label}</span> },
    { header: "Category", accessorKey: "secondary" },
    { header: "Matches", accessorKey: "matches", meta: { align: "right" } },
    { header: "Completed", accessorKey: "completed", meta: { align: "right" } },
    { header: "First", accessorKey: "first_date", cell: ({ row }) => formatDate(row.original.first_date) },
    { header: "Last", accessorKey: "last_date", cell: ({ row }) => formatDate(row.original.last_date) },
  ];
  return (
    <div className="space-y-4">
      <Card className="gap-2 py-4">
        <CardHeader className="px-4">
          <CardTitle className="text-sm">Matches per month</CardTitle>
          <CardDescription className="text-xs">All statuses</CardDescription>
        </CardHeader>
        <CardContent className="px-4">
          {(months.data ?? []).length === 0 ? <EmptyState title="No matches in this range" /> : <Bars label="Matches" color="var(--chart-1)" rows={(months.data ?? []).map((m) => ({ name: formatMonth(m.month), value: m.total }))} />}
        </CardContent>
      </Card>
      <div className="grid gap-4 xl:grid-cols-2">
        <div className="space-y-2">
          <div className="flex items-center justify-between">
            <h3 className="text-sm font-semibold">By tournament</h3>
            <ExportMenu dataset="matches_by_tournament" params={cleanParams({ ...f })} />
          </div>
          <DataTable columns={gcols("Tournament")} data={byT.data ?? []} loading={byT.isLoading} error={byT.error} dense />
        </div>
        <div className="space-y-2">
          <div className="flex items-center justify-between">
            <h3 className="text-sm font-semibold">By zone and category</h3>
            <ExportMenu dataset="matches_by_zone_category" params={cleanParams({ ...f })} />
          </div>
          <DataTable columns={gcols("Zone")} data={byZ.data ?? []} loading={byZ.isLoading} error={byZ.error} dense />
        </div>
      </div>
    </div>
  );
}

const dims = [
  { value: "district", label: "District" }, { value: "zone", label: "Zone" }, { value: "player_type", label: "Player type" },
  { value: "batting_style", label: "Batting style" }, { value: "bowling_type", label: "Bowling type" },
];

function Players({ f, sp, setOpt }: { f: R.Filters; sp: URLSearchParams; setOpt: (k: string, v: string) => void }) {
  const dim = sp.get("dimension") || "district";
  const q = useApi(["rep-pby", dim, f.team_id], () => ReportService.PlayersBy(dim, f.team_id));
  const cols = useMemo<ColumnDef<R.Count, unknown>[]>(
    () => [
      { header: dims.find((d) => d.value === dim)?.label ?? "Group", accessorKey: "label", cell: ({ row }) => <span className="font-medium">{row.original.label}</span> },
      { header: "Players", accessorKey: "count", meta: { align: "right", width: "120px" } },
    ],
    [dim],
  );
  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-end gap-3">
        <div className="space-y-1">
          <Label className="text-xs">Group players by</Label>
          <SimpleSelect className="w-44" options={dims} value={dim} onChange={(v) => setOpt("dimension", v ?? "district")} placeholder="Group by" />
        </div>
        <p className="pb-2 text-xs text-muted-foreground">{f.team_id ? "Players on the selected team's roster." : "All registered players (date and tournament filters do not apply)."}</p>
        <div className="ml-auto">
          <ExportMenu dataset="players_by" params={cleanParams({ dimension: dim, team_id: f.team_id })} />
        </div>
      </div>
      <div className="grid gap-4 xl:grid-cols-[1fr_360px]">
        <Card className="gap-2 py-4">
          <CardContent className="px-4">
            {(q.data ?? []).length === 0 ? <EmptyState title="No players yet" /> : <Bars horizontal label="Players" color="var(--chart-4)" rows={(q.data ?? []).map((c) => ({ name: c.label, value: c.count }))} />}
          </CardContent>
        </Card>
        <DataTable columns={cols} data={q.data ?? []} loading={q.isLoading} error={q.error} dense />
      </div>
    </div>
  );
}

function Quality({ f }: { f: R.Filters }) {
  const nav = useNavigate();
  const q = useApi(["quality-all", f], () => ReportService.DataQuality(f, 500));
  const cols = useMemo<ColumnDef<R.QualityIssue, unknown>[]>(
    () => [
      { header: "Date", accessorKey: "match_date", cell: ({ row }) => formatDate(row.original.match_date), meta: { width: "120px" } },
      { header: "Match", accessorKey: "title", cell: ({ row }) => <span className="font-medium">{row.original.title}</span> },
      { header: "Status", accessorKey: "status", cell: ({ row }) => statusLabel[row.original.status] ?? row.original.status },
      { header: "Warnings", accessorKey: "warnings", meta: { align: "right" } },
      { header: "Unsynced", accessorKey: "pending_changes", meta: { align: "right" } },
      {
        header: "Issues",
        id: "issues",
        enableSorting: false,
        cell: ({ row }) => (
          <div className="flex flex-wrap gap-1">
            {(row.original.incomplete ?? []).map((x) => <Badge key={x} variant="outline">{x}</Badge>)}
            {(row.original.warning_codes ?? []).map((c, i) => <Badge key={c + i} variant="outline" className="border-warning/50">{findingLabel[c] ?? c}</Badge>)}
          </div>
        ),
      },
    ],
    [],
  );
  return (
    <div className="space-y-3">
      <div className="flex items-center justify-between">
        <p className="text-sm text-muted-foreground">Checks the 500 most recent matches in the filter for warnings, missing parts and unsynced changes.</p>
        <ExportMenu dataset="data_quality" params={cleanParams({ ...f, limit: 500 })} />
      </div>
      <DataTable columns={cols} data={q.data ?? []} loading={q.isLoading} error={q.error} onRowClick={(r) => nav(`/matches/${r.match_id}`)} empty={<EmptyState title="Nothing needs attention" hint="Every match in this range is complete, adds up and is synced." />} />
    </div>
  );
}

/** Leaderboard (formerly Reports): batting, bowling and team rankings,
 *  overall or per tournament, zone or category, plus the match breakdowns.
 *  Every table downloads as PDF or Excel with all rows for its filters. */
export default function Leaderboard() {
  const bi = useBIFilters();
  const [sp, setSp] = useSearchParams();
  const tab = sp.get("tab") || "batting";
  const by = (sp.get("by") as GroupBy) || "overall";
  const ranked = tab === "batting" || tab === "bowling" || tab === "fielding" || tab === "teams";
  const setOpt = (k: string, v: string) =>
    setSp(
      (p) => {
        const n = new URLSearchParams(p);
        if (v) n.set(k, v);
        else n.delete(k);
        return n;
      },
      { replace: true },
    );
  const f = bi.filters;
  return (
    <Page>
      <PageHeader title="Leaderboard" description={`${describeRange(f)}. Rankings count only completed and finalized matches on this computer.`} />
      <BIFilterBar state={bi} />
      <div className="flex flex-wrap items-end justify-between gap-3">
        <Tabs
          value={tab}
          onValueChange={(t) =>
            setSp(
              (p) => {
                const n = new URLSearchParams(p);
                n.set("tab", t);
                ["sort", "dimension"].forEach((k) => n.delete(k));
                return n;
              },
              { replace: true },
            )
          }
        >
          <TabsList>
            {tabs.map((t) => (
              <TabsTrigger key={t.id} value={t.id}>
                {t.label}
              </TabsTrigger>
            ))}
          </TabsList>
        </Tabs>
        {ranked && (
          <ToggleGroup type="single" variant="outline" size="sm" value={by} onValueChange={(v) => v && setOpt("by", v === "overall" ? "" : v)} aria-label="Leaderboard by">
            {groupByOptions.map((o) => (
              <ToggleGroupItem key={o.value} value={o.value} className="px-3">
                {o.label}
              </ToggleGroupItem>
            ))}
          </ToggleGroup>
        )}
      </div>
      {ranked && <BoardTab key={tab} kind={tab as BoardKind} f={f} by={by} sp={sp} setOpt={setOpt} />}
      {tab === "results" && <Results f={f} />}
      {tab === "matches" && <Matches f={f} />}
      {tab === "players" && <Players f={f} sp={sp} setOpt={setOpt} />}
      {tab === "quality" && <Quality f={f} />}
    </Page>
  );
}
