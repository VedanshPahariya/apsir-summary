import { Link, useNavigate } from "react-router";
import { Bar, BarChart, CartesianGrid, XAxis, YAxis } from "recharts";
import { AlertTriangle, ArrowRight, CheckCircle2, CloudUpload, Info } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardAction, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { ChartContainer, ChartLegend, ChartLegendContent, ChartTooltip, ChartTooltipContent, type ChartConfig } from "@/components/ui/chart";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { BIFilterBar, describeRange, useBIFilters } from "@/components/common/bi-filters";
import { Kpi } from "@/components/common/kpi";
import { EmptyState, ErrorState, LoadingBlock, Page, PageHeader } from "@/components/common/page";
import { MatchStatus } from "@/components/common/status";
import { AppService, DevService, ReportService, type R } from "@/lib/api";
import { formatDate, formatDateTime, formatMonth } from "@/lib/format";
import { useAction, useApi } from "@/lib/query";
import { findingLabel } from "@/pages/matches/ScorecardView";

const statusConfig = {
  finalized: { label: "Finalized", color: "var(--chart-1)" },
  completed: { label: "Completed", color: "var(--chart-2)" },
  in_progress: { label: "In progress", color: "var(--chart-4)" },
  draft: { label: "Draft", color: "var(--chart-3)" },
} satisfies ChartConfig;

function qs(f: Record<string, string>, extra: Record<string, string> = {}) {
  const p = new URLSearchParams();
  for (const [k, v] of Object.entries({ ...f, ...extra })) if (v) p.set(k, v);
  const s = p.toString();
  return s ? "?" + s : "";
}

function MatchesPerMonth({ data, loading }: { data: R.MonthCount[] | undefined; loading: boolean }) {
  const rows = (data ?? []).map((m) => ({ month: formatMonth(m.month), ...(m.by_status ?? {}) }));
  if (loading) return <LoadingBlock rows={5} />;
  if (rows.length === 0) return <EmptyState title="No matches in this range" />;
  return (
    <ChartContainer config={statusConfig} className="h-64 w-full">
      <BarChart data={rows} margin={{ left: -16, right: 8 }}>
        <CartesianGrid vertical={false} />
        <XAxis dataKey="month" tickLine={false} axisLine={false} tickMargin={8} />
        <YAxis allowDecimals={false} tickLine={false} axisLine={false} width={40} />
        <ChartTooltip content={<ChartTooltipContent />} />
        <ChartLegend content={<ChartLegendContent />} />
        {(["finalized", "completed", "in_progress", "draft"] as const).map((k, i, a) => (
          <Bar key={k} dataKey={k} stackId="s" fill={`var(--color-${k})`} radius={i === a.length - 1 ? [3, 3, 0, 0] : 0} maxBarSize={44} />
        ))}
      </BarChart>
    </ChartContainer>
  );
}

function RankBars({ rows, valueKey, label, color }: { rows: { name: string; value: number }[]; valueKey: string; label: string; color: string }) {
  const config = { [valueKey]: { label, color } } satisfies ChartConfig;
  return (
    <ChartContainer config={config} className="w-full" style={{ height: Math.max(120, rows.length * 34) }}>
      <BarChart data={rows.map((r) => ({ name: r.name, [valueKey]: r.value }))} layout="vertical" margin={{ left: 0, right: 24 }}>
        <XAxis type="number" hide allowDecimals={false} />
        <YAxis type="category" dataKey="name" width={150} tickLine={false} axisLine={false} tick={{ fontSize: 12 }} />
        <ChartTooltip cursor={false} content={<ChartTooltipContent hideLabel={false} />} />
        <Bar dataKey={valueKey} fill={`var(--color-${valueKey})`} radius={3} maxBarSize={20} label={{ position: "right", fontSize: 11, className: "fill-foreground tabular" }} />
      </BarChart>
    </ChartContainer>
  );
}

function GetStarted() {
  const seed = useAction(() => DevService.SeedFakeData(), { success: "Sample data loaded" });
  const version = useApi(["version"], () => AppService.VersionInfo());
  const steps = [
    { n: 1, t: "Add teams and players", d: "Create teams, register players and put them on rosters.", to: "/teams" },
    { n: 2, t: "Create a tournament and match", d: "Pick the two teams, date, ground and overs.", to: "/matches" },
    { n: 3, t: "Enter the scorecard", d: "Choose squads, then fill the batting, bowling and fall of wickets.", to: "/matches" },
  ];
  return (
    <Card className="border-primary/20 bg-primary/[0.03]">
      <CardHeader>
        <CardTitle className="text-base">Get started</CardTitle>
        <CardDescription>Your dashboard fills in as you enter matches. Everything is saved on this computer.</CardDescription>
      </CardHeader>
      <CardContent className="grid gap-3 md:grid-cols-4">
        {steps.map((s) => (
          <Link key={s.n} to={s.to} className="rounded-md border bg-card p-3 hover:border-primary/40">
            <div className="text-xs font-semibold text-primary">Step {s.n}</div>
            <div className="text-sm font-medium">{s.t}</div>
            <div className="text-xs text-muted-foreground">{s.d}</div>
          </Link>
        ))}
        {version.data?.dev_mode && (
          <div className="flex flex-col justify-center gap-2 rounded-md border border-dashed p-3">
            <div className="text-sm font-medium">Just exploring?</div>
            <Button size="sm" variant="outline" onClick={() => seed.mutate(undefined)} disabled={seed.isPending}>
              Load sample data
            </Button>
          </div>
        )}
      </CardContent>
    </Card>
  );
}

export default function Dashboard() {
  const nav = useNavigate();
  const bi = useBIFilters();
  const f = bi.filters;
  const key = JSON.stringify(f);
  const overview = useApi(["ov", key], () => ReportService.Overview(f));
  const months = useApi(["months", key], () => ReportService.MatchesByMonth(f));
  const bat = useApi(["bat5", key], () => ReportService.BattingLeaderboard(f, "runs", 1, 5));
  const bowl = useApi(["bowl5", key], () => ReportService.BowlingLeaderboard(f, "wickets", 1, 5));
  const results = useApi(["results6", key], () => ReportService.Results(f, 6));
  const quality = useApi(["quality", key], () => ReportService.DataQuality(f, 50));
  const byDistrict = useApi(["pby", "district"], () => ReportService.PlayersBy("district", f.team_id));
  const byBowling = useApi(["pby", "bowling_type"], () => ReportService.PlayersBy("bowling_type", f.team_id));
  const o = overview.data;
  const completed = (o?.matches_by_status?.completed ?? 0) + (o?.matches_by_status?.finalized ?? 0);
  const filterQs = qs(bi.values);

  if (overview.error) return <Page><ErrorState error={overview.error} retry={() => overview.refetch()} /></Page>;

  return (
    <Page>
      <PageHeader
        title="Dashboard"
        description={
          <span className="flex flex-wrap items-center gap-x-2">
            <span>{describeRange(f)}</span>
            <span aria-hidden>·</span>
            <span>Data on this computer{o?.last_sync_at ? `, last synced ${formatDateTime(o.last_sync_at)}` : ", not yet synced with the server"}</span>
            {o?.provisional && (
              <Badge variant="outline" className="gap-1 font-normal">
                <Info className="size-3" /> Formulas provisional ({o.formula_set})
              </Badge>
            )}
          </span>
        }
      />
      {o && o.matches === 0 && o.players === 0 && !bi.active && <GetStarted />}
      <BIFilterBar state={bi} />

      <div className="grid grid-cols-2 gap-3 md:grid-cols-3 xl:grid-cols-6">
        <Kpi label="Matches" loading={overview.isLoading} value={o?.matches.toLocaleString("en-IN")} context={`${completed} completed or finalized`} />
        <Kpi label="In progress" loading={overview.isLoading} value={o?.matches_by_status?.in_progress ?? 0} context={`${o?.matches_by_status?.draft ?? 0} drafts`} />
        <Kpi label="Runs scored" loading={overview.isLoading} value={o?.runs_scored.toLocaleString("en-IN")} context={`By bat, ${o?.innings ?? 0} innings in completed matches`} />
        <Kpi label="Wickets" loading={overview.isLoading} value={o?.wickets_taken.toLocaleString("en-IN")} context="From dismissals, completed matches" />
        <Kpi label="Players · Teams" loading={overview.isLoading} value={`${o?.players ?? 0} · ${o?.teams ?? 0}`} context={`${o?.tournaments ?? 0} tournaments`} />
        <Kpi
          label="Unsynced changes"
          loading={overview.isLoading}
          value={
            <span className="flex items-center gap-2">
              {o?.pending_changes ?? 0}
              {(o?.pending_changes ?? 0) > 0 && <CloudUpload className="size-4 text-warning" />}
            </span>
          }
          context={<Link to="/sync" className="hover:underline">Saved here, waiting for the server</Link>}
        />
      </div>

      <div className="grid gap-4 xl:grid-cols-3">
        <Card className="xl:col-span-2">
          <CardHeader>
            <CardTitle className="text-base">Matches per month</CardTitle>
            <CardDescription>All matches by date played, split by status</CardDescription>
            <CardAction>
              <Button variant="ghost" size="sm" asChild>
                <Link to={`/matches${filterQs}`}>
                  All matches <ArrowRight />
                </Link>
              </Button>
            </CardAction>
          </CardHeader>
          <CardContent>
            <MatchesPerMonth data={months.data ?? undefined} loading={months.isLoading} />
          </CardContent>
        </Card>
        <Card>
          <CardHeader>
            <CardTitle className="text-base">Recent results</CardTitle>
            <CardDescription>Latest matches with a result</CardDescription>
          </CardHeader>
          <CardContent className="space-y-1 px-2">
            {results.isLoading ? (
              <LoadingBlock rows={4} />
            ) : (results.data ?? []).length === 0 ? (
              <EmptyState title="No results yet" />
            ) : (
              (results.data ?? []).map((r) => (
                <button key={r.match_id} onClick={() => nav(`/matches/${r.match_id}`)} className="flex w-full items-start justify-between gap-3 rounded-md px-2 py-2 text-left hover:bg-muted">
                  <div className="min-w-0">
                    <div className="truncate text-sm font-medium">
                      {r.team_a} vs {r.team_b}
                    </div>
                    <div className="truncate text-xs text-muted-foreground">
                      {r.winner ? `${r.winner} won${r.margin ? ` by ${r.margin}` : ""}` : r.result_type} · {formatDate(r.match_date)}
                    </div>
                  </div>
                  <MatchStatus status={r.status} />
                </button>
              ))
            )}
          </CardContent>
        </Card>
      </div>

      <div className="grid gap-4 lg:grid-cols-2">
        <Card>
          <CardHeader>
            <CardTitle className="text-base">Top run-scorers</CardTitle>
            <CardDescription>Runs in completed and finalized matches</CardDescription>
            <CardAction>
              <Button variant="ghost" size="sm" asChild>
                <Link to={`/reports${qs(bi.values, { tab: "batting" })}`}>
                  Batting report <ArrowRight />
                </Link>
              </Button>
            </CardAction>
          </CardHeader>
          <CardContent>
            {bat.isLoading ? (
              <LoadingBlock rows={4} />
            ) : (bat.data ?? []).length === 0 ? (
              <EmptyState title="No completed matches yet" hint="Statistics count only completed and finalized matches." />
            ) : (
              <>
                <RankBars rows={(bat.data ?? []).map((b) => ({ name: b.player, value: b.runs }))} valueKey="runs" label="Runs" color="var(--chart-1)" />
                <Table className="mt-2 text-xs">
                  <TableHeader>
                    <TableRow>
                      <TableHead>Batter</TableHead>
                      <TableHead className="text-right">Inns</TableHead>
                      <TableHead className="text-right">HS</TableHead>
                      <TableHead className="text-right">Avg</TableHead>
                      <TableHead className="text-right">SR</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {(bat.data ?? []).map((b) => (
                      <TableRow key={b.player_id}>
                        <TableCell className="font-medium">{b.player}</TableCell>
                        <TableCell className="tabular text-right">{b.innings}</TableCell>
                        <TableCell className="tabular text-right">{b.high_score}</TableCell>
                        <TableCell className="tabular text-right">{b.average.display}</TableCell>
                        <TableCell className="tabular text-right">{b.strike_rate.display}</TableCell>
                      </TableRow>
                    ))}
                  </TableBody>
                </Table>
              </>
            )}
          </CardContent>
        </Card>
        <Card>
          <CardHeader>
            <CardTitle className="text-base">Top wicket-takers</CardTitle>
            <CardDescription>Wickets credited to bowlers, completed and finalized matches</CardDescription>
            <CardAction>
              <Button variant="ghost" size="sm" asChild>
                <Link to={`/reports${qs(bi.values, { tab: "bowling" })}`}>
                  Bowling report <ArrowRight />
                </Link>
              </Button>
            </CardAction>
          </CardHeader>
          <CardContent>
            {bowl.isLoading ? (
              <LoadingBlock rows={4} />
            ) : (bowl.data ?? []).length === 0 ? (
              <EmptyState title="No completed matches yet" />
            ) : (
              <>
                <RankBars rows={(bowl.data ?? []).map((b) => ({ name: b.player, value: b.wickets }))} valueKey="wickets" label="Wickets" color="var(--chart-2)" />
                <Table className="mt-2 text-xs">
                  <TableHeader>
                    <TableRow>
                      <TableHead>Bowler</TableHead>
                      <TableHead className="text-right">Overs</TableHead>
                      <TableHead className="text-right">Best</TableHead>
                      <TableHead className="text-right">Avg</TableHead>
                      <TableHead className="text-right">Econ</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {(bowl.data ?? []).map((b) => (
                      <TableRow key={b.player_id}>
                        <TableCell className="font-medium">{b.player}</TableCell>
                        <TableCell className="tabular text-right">{b.overs.overs}</TableCell>
                        <TableCell className="tabular text-right">{b.best}</TableCell>
                        <TableCell className="tabular text-right">{b.average.display}</TableCell>
                        <TableCell className="tabular text-right">{b.economy.display}</TableCell>
                      </TableRow>
                    ))}
                  </TableBody>
                </Table>
              </>
            )}
          </CardContent>
        </Card>
      </div>

      <div className="grid gap-4 lg:grid-cols-3">
        <Card>
          <CardHeader>
            <CardTitle className="text-base">Players by district</CardTitle>
            <CardDescription>{f.team_id ? "On the selected team's roster" : "All registered players"}</CardDescription>
          </CardHeader>
          <CardContent>
            {(byDistrict.data ?? []).length === 0 ? (
              <EmptyState title="No players yet" />
            ) : (
              <RankBars rows={(byDistrict.data ?? []).slice(0, 8).map((c) => ({ name: c.label, value: c.count }))} valueKey="players" label="Players" color="var(--chart-4)" />
            )}
          </CardContent>
        </Card>
        <Card>
          <CardHeader>
            <CardTitle className="text-base">Bowlers by bowling type</CardTitle>
            <CardDescription>A player with two types counts in both</CardDescription>
          </CardHeader>
          <CardContent>
            {(byBowling.data ?? []).length === 0 ? (
              <EmptyState title="No bowlers yet" />
            ) : (
              <RankBars rows={(byBowling.data ?? []).map((c) => ({ name: c.label, value: c.count }))} valueKey="bowlers" label="Bowlers" color="var(--chart-3)" />
            )}
          </CardContent>
        </Card>
        <Card>
          <CardHeader>
            <CardTitle className="text-base">Data quality</CardTitle>
            <CardDescription>Recent matches that need attention</CardDescription>
            <CardAction>
              <Button variant="ghost" size="sm" asChild>
                <Link to={`/reports${qs(bi.values, { tab: "quality" })}`}>
                  All <ArrowRight />
                </Link>
              </Button>
            </CardAction>
          </CardHeader>
          <CardContent className="space-y-1 px-2">
            {quality.isLoading ? (
              <LoadingBlock rows={3} />
            ) : (quality.data ?? []).filter((q) => q.warnings > 0 || (q.incomplete ?? []).length > 0).length === 0 ? (
              <div className="flex items-center gap-2 px-2 text-sm text-success">
                <CheckCircle2 className="size-4" /> Every recent scorecard is complete and adds up.
              </div>
            ) : (
              (quality.data ?? [])
                .filter((q) => q.warnings > 0 || (q.incomplete ?? []).length > 0)
                .slice(0, 6)
                .map((q) => (
                  <button key={q.match_id} onClick={() => nav(`/matches/${q.match_id}`)} className="flex w-full gap-2 rounded-md px-2 py-1.5 text-left hover:bg-muted">
                    <AlertTriangle className="mt-0.5 size-4 shrink-0 text-warning" />
                    <div className="min-w-0">
                      <div className="truncate text-sm font-medium">{q.title}</div>
                      <div className="truncate text-xs text-muted-foreground">
                        {[...(q.incomplete ?? []), ...(q.warning_codes ?? []).map((c) => findingLabel[c] ?? c)].join(" · ")}
                      </div>
                    </div>
                  </button>
                ))
            )}
          </CardContent>
        </Card>
      </div>
    </Page>
  );
}
