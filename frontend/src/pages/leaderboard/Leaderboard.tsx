import { useMemo, useState, type ReactNode } from "react";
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
import { formatDate, formatMonth, statusLabel } from "@/lib/format";
import { useApi } from "@/lib/query";
import { findingLabel } from "@/pages/matches/ScorecardView";

const tabs = [
  { id: "batting", label: "Batting" },
  { id: "bowling", label: "Bowling" },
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

function TableBar({ children, exportMenu }: { children?: ReactNode; exportMenu: ReactNode }) {
  return (
    <div className="flex flex-wrap items-end gap-3">
      {children}
      <div className="ml-auto">{exportMenu}</div>
    </div>
  );
}

// ── Batting ────────────────────────────────────────────────────────────

const battingSorts = [
  { value: "runs", label: "Runs" }, { value: "average", label: "Average" }, { value: "strike_rate", label: "Strike rate" },
  { value: "hundreds", label: "Hundreds" }, { value: "fifties", label: "Fifties" }, { value: "sixes", label: "Sixes" }, { value: "high_score", label: "High score" },
];

function BattingTable({ f, sort, grouped }: { f: R.Filters; sort: string; grouped: boolean }) {
  // Everyone who batted at least once is ranked; there is no qualifying minimum.
  const q = useApi(["lb-bat", f, sort], () => ReportService.BattingLeaderboard(f, sort, 1, 0));
  const cols = useMemo<ColumnDef<R.BattingRow, unknown>[]>(
    () => [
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
    ],
    [],
  );
  const data = q.data ?? [];
  const { shown, more } = useTop(data, grouped);
  return (
    <div className="space-y-2">
      {!grouped && data.length > 0 && (
        <Card className="gap-2 py-4">
          <CardHeader className="px-4">
            <CardTitle className="text-sm">Top 10 run scorers</CardTitle>
          </CardHeader>
          <CardContent className="px-4">
            <Bars horizontal label="Runs" color="var(--chart-1)" rows={[...data].sort((a, b) => b.runs - a.runs).slice(0, 10).map((r) => ({ name: r.player, value: r.runs }))} />
          </CardContent>
        </Card>
      )}
      <DataTable columns={cols} data={shown} loading={q.isLoading} error={q.error} dense empty={<EmptyState title="No batting in completed matches" hint="Only completed and finalized matches count for statistics." />} />
      {more}
    </div>
  );
}

function Batting({ f, by, sp, setOpt }: TabProps) {
  const sort = sp.get("sort") || "runs";
  return (
    <div className="space-y-4">
      <TableBar exportMenu={by === "overall" && <ExportMenu label="Download" dataset="batting" params={cleanParams({ ...f, sort, min_innings: 1 })} />}>
        <RankBy options={battingSorts} value={sort} onChange={(v) => setOpt("sort", v)} />
        <StatsNote>Strike rate counts the balls entered for each batter (legal balls and no-balls, not wides). Average is runs ÷ times out.</StatsNote>
      </TableBar>
      <Grouped f={f} by={by} download={(gf) => <ExportMenu label="Download" dataset="batting" params={cleanParams({ ...gf, sort, min_innings: 1 })} />} empty="No batting in completed matches" render={(gf, grouped) => <BattingTable f={gf} sort={sort} grouped={grouped} />} />
    </div>
  );
}

// ── Bowling ────────────────────────────────────────────────────────────

const bowlingSorts = [
  { value: "wickets", label: "Wickets" }, { value: "economy", label: "Economy (lowest)" }, { value: "average", label: "Average (lowest)" },
  { value: "strike_rate", label: "Strike rate (lowest)" }, { value: "maidens", label: "Maidens" }, { value: "overs", label: "Overs" },
];

function BowlingTable({ f, sort, grouped }: { f: R.Filters; sort: string; grouped: boolean }) {
  const q = useApi(["lb-bowl", f, sort], () => ReportService.BowlingLeaderboard(f, sort, 0, 0));
  const cols = useMemo<ColumnDef<R.BowlingRow, unknown>[]>(
    () => [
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
    ],
    [],
  );
  const data = q.data ?? [];
  const { shown, more } = useTop(data, grouped);
  return (
    <div className="space-y-2">
      {!grouped && data.length > 0 && (
        <Card className="gap-2 py-4">
          <CardHeader className="px-4">
            <CardTitle className="text-sm">Top 10 wicket-takers</CardTitle>
          </CardHeader>
          <CardContent className="px-4">
            <Bars horizontal label="Wickets" color="var(--chart-3)" rows={[...data].sort((a, b) => b.wickets - a.wickets).slice(0, 10).map((r) => ({ name: r.player, value: r.wickets }))} />
          </CardContent>
        </Card>
      )}
      <DataTable columns={cols} data={shown} loading={q.isLoading} error={q.error} dense empty={<EmptyState title="No bowling in completed matches" />} />
      {more}
    </div>
  );
}

function Bowling({ f, by, sp, setOpt }: TabProps) {
  const sort = sp.get("sort") || "wickets";
  return (
    <div className="space-y-4">
      <TableBar exportMenu={by === "overall" && <ExportMenu label="Download" dataset="bowling" params={cleanParams({ ...f, sort, min_balls: 0 })} />}>
        <RankBy options={bowlingSorts} value={sort} onChange={(v) => setOpt("sort", v)} />
        <StatsNote>Balls bowled leave out wides and no-balls. Strike rate is balls ÷ wickets; economy is runs ÷ overs.</StatsNote>
      </TableBar>
      <Grouped f={f} by={by} download={(gf) => <ExportMenu label="Download" dataset="bowling" params={cleanParams({ ...gf, sort, min_balls: 0 })} />} empty="No bowling in completed matches" render={(gf, grouped) => <BowlingTable f={gf} sort={sort} grouped={grouped} />} />
    </div>
  );
}

// ── Team standings ─────────────────────────────────────────────────────

const teamSorts = [
  { value: "won", label: "Wins" }, { value: "net_run_rate", label: "Net run rate" }, { value: "run_quotient", label: "Run quotient" },
  { value: "run_rate", label: "Runs per over" }, { value: "over_rate", label: "Over rate" },
];

/** signed shows a positive net run rate with a plus sign, as tables do. */
const signed = (c: F.Computed) => (c.null ? c.display : c.value && !c.value.startsWith("-") && c.value !== "0.00" ? `+${c.display}` : c.display);

function TeamsTable({ f, sort, grouped }: { f: R.Filters; sort: string; grouped: boolean }) {
  const q = useApi(["lb-teams", f, sort], () => ReportService.TeamStandings(f, sort));
  const cols = useMemo<ColumnDef<R.StandingRow, unknown>[]>(
    () => [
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
          const c = row.original.net_run_rate;
          const neg = c.value?.startsWith("-");
          return <span className={neg ? "font-semibold text-destructive" : "font-semibold text-success"}>{signed(c)}</span>;
        },
      },
      { header: "RQ", id: "rq", accessorFn: (r) => r.run_quotient.display, sortingFn: byComputed((r) => r.run_quotient), meta: { align: "right" } },
      { header: "Over rate", id: "or", accessorFn: (r) => r.over_rate.display, sortingFn: byComputed((r) => r.over_rate), meta: { align: "right" } },
    ],
    [],
  );
  const data = q.data ?? [];
  return (
    <div className="space-y-2">
      <DataTable columns={cols} data={data} loading={q.isLoading} error={q.error} dense empty={<EmptyState title="No completed matches" hint="Team standings count completed and finalized matches." />} />
    </div>
  );
}

function Teams({ f, by, sp, setOpt }: TabProps) {
  const sort = sp.get("sort") || "won";
  return (
    <div className="space-y-4">
      <TableBar exportMenu={by === "overall" && <ExportMenu label="Download" dataset="standings" params={cleanParams({ ...f, sort })} />}>
        <RankBy options={teamSorts} value={sort} onChange={(v) => setOpt("sort", v)} />
      </TableBar>
      <Grouped f={f} by={by} download={(gf) => <ExportMenu label="Download" dataset="standings" params={cleanParams({ ...gf, sort })} />} empty="No completed matches" render={(gf, grouped) => <TeamsTable f={gf} sort={sort} grouped={grouped} />} />
      <dl className="grid gap-x-6 gap-y-1 rounded-md border bg-card p-3 text-xs text-muted-foreground sm:grid-cols-2 xl:grid-cols-4">
        <div><dt className="inline font-semibold text-foreground">ND</dt> <dd className="inline">tied, no result or abandoned.</dd></div>
        <div><dt className="inline font-semibold text-foreground">NRR</dt> <dd className="inline">runs scored ÷ overs faced − runs conceded ÷ overs bowled. A side bowled out counts its full overs.</dd></div>
        <div><dt className="inline font-semibold text-foreground">RQ</dt> <dd className="inline">(runs scored ÷ wickets lost) ÷ (runs conceded ÷ wickets taken).</dd></div>
        <div><dt className="inline font-semibold text-foreground">Over rate</dt> <dd className="inline">overs bowled per hour, from innings with a recorded time.</dd></div>
      </dl>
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

function RankBy({ options, value, onChange }: { options: { value: string; label: string }[]; value: string; onChange: (v: string) => void }) {
  return (
    <div className="space-y-1">
      <Label className="text-xs">Rank by</Label>
      <SimpleSelect className="w-48" options={options} value={value} onChange={(v) => onChange(v ?? options[0].value)} placeholder="Rank by" />
    </div>
  );
}

function StatsNote({ children }: { children: ReactNode }) {
  return <p className="max-w-xl pb-1.5 text-xs text-muted-foreground">{children}</p>;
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
  const ranked = tab === "batting" || tab === "bowling" || tab === "teams";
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
      {tab === "batting" && <Batting f={f} by={by} sp={sp} setOpt={setOpt} />}
      {tab === "bowling" && <Bowling f={f} by={by} sp={sp} setOpt={setOpt} />}
      {tab === "teams" && <Teams f={f} by={by} sp={sp} setOpt={setOpt} />}
      {tab === "results" && <Results f={f} />}
      {tab === "matches" && <Matches f={f} />}
      {tab === "players" && <Players f={f} sp={sp} setOpt={setOpt} />}
      {tab === "quality" && <Quality f={f} />}
    </Page>
  );
}
