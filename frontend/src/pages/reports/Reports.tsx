import { useMemo } from "react";
import { useNavigate, useSearchParams } from "react-router";
import type { ColumnDef } from "@tanstack/react-table";
import { Bar, BarChart, CartesianGrid, XAxis, YAxis } from "recharts";
import { Badge } from "@/components/ui/badge";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { ChartContainer, ChartTooltip, ChartTooltipContent, type ChartConfig } from "@/components/ui/chart";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { BIFilterBar, describeRange, useBIFilters } from "@/components/common/bi-filters";
import { DataTable } from "@/components/common/data-table";
import { cleanParams, ExportMenu } from "@/components/common/export-menu";
import { EmptyState, Page, PageHeader } from "@/components/common/page";
import { SimpleSelect } from "@/components/common/select";
import { MatchStatus } from "@/components/common/status";
import { ReportService, type F, type R } from "@/lib/api";
import { formatDate, formatMonth, statusLabel } from "@/lib/format";
import { useApi } from "@/lib/query";
import { findingLabel } from "@/pages/matches/ScorecardView";

const tabs = [
  { id: "batting", label: "Batting" },
  { id: "bowling", label: "Bowling" },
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

function Batting({ f, sp, setOpt }: { f: R.Filters; sp: URLSearchParams; setOpt: (k: string, v: string) => void }) {
  const sort = sp.get("sort") || "runs";
  const minInn = Number(sp.get("min_innings") || "1");
  const q = useApi(["rep-bat", f, sort, minInn], () => ReportService.BattingLeaderboard(f, sort, minInn, 0));
  const cols = useMemo<ColumnDef<R.BattingRow, unknown>[]>(
    () => [
      { header: "#", id: "rank", enableSorting: false, meta: { align: "right", width: "48px" }, cell: ({ row }) => row.index + 1 },
      { header: "Batter", accessorKey: "player", cell: ({ row }) => <span className="font-medium">{row.original.player}</span> },
      { header: "Team", accessorKey: "team" },
      { header: "M", accessorKey: "matches", meta: { align: "right" } },
      { header: "Inns", accessorKey: "innings", meta: { align: "right" } },
      { header: "NO", accessorKey: "not_outs", meta: { align: "right" } },
      { header: "Runs", accessorKey: "runs", meta: { align: "right" }, cell: ({ row }) => <span className="font-semibold">{row.original.runs}</span> },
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
  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-end gap-3">
        <div className="space-y-1">
          <Label className="text-xs">Rank by</Label>
          <SimpleSelect
            className="w-44"
            options={[
              { value: "runs", label: "Runs" }, { value: "average", label: "Average" }, { value: "strike_rate", label: "Strike rate" },
              { value: "hundreds", label: "Hundreds" }, { value: "fifties", label: "Fifties" }, { value: "sixes", label: "Sixes" }, { value: "high_score", label: "High score" },
            ]}
            value={sort}
            onChange={(v) => setOpt("sort", v ?? "runs")}
            placeholder="Rank by"
          />
        </div>
        <div className="space-y-1">
          <Label className="text-xs" htmlFor="mi">Minimum innings</Label>
          <Input id="mi" type="number" min={0} className="h-9 w-28" value={minInn} onChange={(e) => setOpt("min_innings", e.target.value)} />
        </div>
        <div className="ml-auto">
          <ExportMenu dataset="batting" params={cleanParams({ ...f, sort, min_innings: minInn })} />
        </div>
      </div>
      {data.length > 0 && (
        <Card className="gap-2 py-4">
          <CardHeader className="px-4">
            <CardTitle className="text-sm">Top 10 by {sort.replace("_", " ")}</CardTitle>
          </CardHeader>
          <CardContent className="px-4">
            <Bars horizontal label="Runs" color="var(--chart-1)" rows={data.slice(0, 10).map((r) => ({ name: r.player, value: r.runs }))} />
          </CardContent>
        </Card>
      )}
      <DataTable columns={cols} data={data} loading={q.isLoading} error={q.error} dense empty={<EmptyState title="No batting in completed matches" hint="Only completed and finalized matches count for statistics." />} />
    </div>
  );
}

function Bowling({ f, sp, setOpt }: { f: R.Filters; sp: URLSearchParams; setOpt: (k: string, v: string) => void }) {
  const sort = sp.get("sort") || "wickets";
  const minOvers = Number(sp.get("min_overs") || "0");
  const q = useApi(["rep-bowl", f, sort, minOvers], () => ReportService.BowlingLeaderboard(f, sort, minOvers * 6, 0));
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
  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-end gap-3">
        <div className="space-y-1">
          <Label className="text-xs">Rank by</Label>
          <SimpleSelect
            className="w-44"
            options={[
              { value: "wickets", label: "Wickets" }, { value: "economy", label: "Economy (lowest)" }, { value: "average", label: "Average (lowest)" },
              { value: "strike_rate", label: "Strike rate (lowest)" }, { value: "maidens", label: "Maidens" }, { value: "overs", label: "Overs" },
            ]}
            value={sort}
            onChange={(v) => setOpt("sort", v ?? "wickets")}
            placeholder="Rank by"
          />
        </div>
        <div className="space-y-1">
          <Label className="text-xs" htmlFor="mo">Minimum overs</Label>
          <Input id="mo" type="number" min={0} className="h-9 w-28" value={minOvers} onChange={(e) => setOpt("min_overs", e.target.value)} />
        </div>
        <div className="ml-auto">
          <ExportMenu dataset="bowling" params={cleanParams({ ...f, sort, min_balls: minOvers * 6 })} />
        </div>
      </div>
      {data.length > 0 && (
        <Card className="gap-2 py-4">
          <CardHeader className="px-4">
            <CardTitle className="text-sm">Top 10 wicket-takers in this view</CardTitle>
          </CardHeader>
          <CardContent className="px-4">
            <Bars horizontal label="Wickets" color="var(--chart-2)" rows={data.slice(0, 10).map((r) => ({ name: r.player, value: r.wickets }))} />
          </CardContent>
        </Card>
      )}
      <DataTable columns={cols} data={data} loading={q.isLoading} error={q.error} dense empty={<EmptyState title="No bowling in completed matches" />} />
    </div>
  );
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

export default function Reports() {
  const bi = useBIFilters();
  const [sp, setSp] = useSearchParams();
  const tab = sp.get("tab") || "batting";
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
      <PageHeader title="Reports" description={`${describeRange(f)} · Statistics count only completed and finalized matches on this computer.`} />
      <BIFilterBar state={bi} />
      <Tabs
        value={tab}
        onValueChange={(t) =>
          setSp(
            (p) => {
              const n = new URLSearchParams(p);
              n.set("tab", t);
              ["sort", "min_innings", "min_overs", "dimension"].forEach((k) => n.delete(k));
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
      {tab === "batting" && <Batting f={f} sp={sp} setOpt={setOpt} />}
      {tab === "bowling" && <Bowling f={f} sp={sp} setOpt={setOpt} />}
      {tab === "results" && <Results f={f} />}
      {tab === "matches" && <Matches f={f} />}
      {tab === "players" && <Players f={f} sp={sp} setOpt={setOpt} />}
      {tab === "quality" && <Quality f={f} />}
    </Page>
  );
}
