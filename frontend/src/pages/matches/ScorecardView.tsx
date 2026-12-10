import { AlertTriangle, CheckCircle2, Info } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Table, TableBody, TableCell, TableFooter, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { EmptyState } from "@/components/common/page";
import type { F, Q } from "@/lib/api";
import { cn } from "@/lib/utils";

const d = (v: number | string | null | undefined) => (v === null || v === undefined || v === "" ? "—" : v);

/** Value shows a computed figure; local/provisional values are marked. */
export function Value({ c, className, bare }: { c: F.Computed; className?: string; bare?: boolean }) {
  const local = c.source === "local" && !bare;
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <span className={cn("tabular", className)}>
          {c.display}
          {local && <span className="ml-0.5 align-super text-[9px] text-muted-foreground">L</span>}
        </span>
      </TooltipTrigger>
      <TooltipContent>
        {local ? "Calculated on this computer" : "Confirmed by the server"} · formula set {c.formula_set}
        {c.provisional ? " (provisional)" : ""}
      </TooltipContent>
    </Tooltip>
  );
}

function Stat({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="min-w-0">
      <div className="text-[11px] font-medium uppercase tracking-wide text-muted-foreground">{label}</div>
      <div className="truncate text-sm font-medium">{children}</div>
    </div>
  );
}

function InningsBlock({ iv }: { iv: Q.InningsView }) {
  const s = iv.summary;
  const batting = iv.batting ?? [];
  const milestones = batting.flatMap((b) => (b.milestones ?? []).map((m) => ({ b, m })));
  return (
    <Card className="gap-0 overflow-hidden py-0">
      <CardHeader className="flex flex-row flex-wrap items-baseline justify-between gap-x-6 gap-y-1 border-b bg-muted/40 py-3">
        <CardTitle className="text-base">
          Innings {iv.innings_number} · {iv.batting_team.name}
        </CardTitle>
        <div className="flex items-baseline gap-2">
          <span className="text-2xl font-semibold tabular-nums">
            <Value c={s.grand_total} bare />/<Value c={s.computed_wickets} bare />
          </span>
          <span className="text-sm text-muted-foreground">({s.overs_for_rate.overs} ov)</span>
        </div>
      </CardHeader>
      <CardContent className="space-y-5 p-0">
        <div className="grid grid-cols-2 gap-3 px-4 pt-4 sm:grid-cols-5">
          <Stat label="Started">{d(iv.started_at)}</Stat>
          <Stat label="Finished">{d(iv.finished_at)}</Stat>
          <Stat label="Captain">{iv.captain?.name ?? "—"}</Stat>
          <Stat label="Wicket keeper">{iv.wicketkeeper?.name ?? "—"}</Stat>
          <Stat label="Innings time">{iv.duration_minutes != null ? `${iv.duration_minutes} min` : "—"}</Stat>
        </div>

        {batting.length === 0 ? (
          <p className="px-4 text-sm text-muted-foreground">No batting entered yet.</p>
        ) : (
          <Table>
            <TableHeader>
              <TableRow className="bg-muted/30 text-xs">
                <TableHead className="w-8 text-right">#</TableHead>
                <TableHead>Batter</TableHead>
                <TableHead>How out</TableHead>
                <TableHead>Fielder</TableHead>
                <TableHead>Bowler</TableHead>
                <TableHead className="text-right">R</TableHead>
                <TableHead className="text-right">Min</TableHead>
                <TableHead className="text-right">Balls</TableHead>
                <TableHead className="text-right">4s</TableHead>
                <TableHead className="text-right">6s</TableHead>
                <TableHead className="text-right">SR</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {batting.map((b) => (
                <TableRow key={b.id} className={cn(b.did_not_bat && "text-muted-foreground")}>
                  <TableCell className="tabular text-right">{b.batting_position}</TableCell>
                  <TableCell className="font-medium">{b.player.name}</TableCell>
                  <TableCell>{b.did_not_bat ? <span className="italic">did not bat</span> : (b.how_out?.name ?? "—")}</TableCell>
                  <TableCell>{b.fielder?.name ?? (b.fielder_name ? `${b.fielder_name} (sub)` : "—")}</TableCell>
                  <TableCell>{b.bowler?.name ?? "—"}</TableCell>
                  <TableCell className="tabular text-right font-semibold">{b.did_not_bat ? "" : b.runs}</TableCell>
                  <TableCell className="tabular text-right">{d(b.minutes)}</TableCell>
                  <TableCell className="tabular text-right">{d(b.balls)}</TableCell>
                  <TableCell className="tabular text-right">{b.did_not_bat ? "" : b.fours}</TableCell>
                  <TableCell className="tabular text-right">{b.did_not_bat ? "" : b.sixes}</TableCell>
                  <TableCell className="tabular text-right text-muted-foreground">{b.did_not_bat ? "" : b.strike_rate.display}</TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        )}

        <div className="grid gap-4 px-4 lg:grid-cols-2">
          <div className="rounded-md border p-3 text-sm">
            <div className="mb-2 text-[11px] font-semibold uppercase tracking-wide text-muted-foreground">Extras and totals</div>
            <div className="grid grid-cols-5 gap-2 text-center">
              {[
                ["Byes", iv.extras.byes],
                ["Leg byes", iv.extras.leg_byes],
                ["Wides", iv.extras.wides],
                ["No balls", iv.extras.no_balls],
                ["Penalty", iv.extras.penalty_runs],
              ].map(([l, v]) => (
                <div key={l}>
                  <div className="text-[11px] text-muted-foreground">{l}</div>
                  <div className="tabular font-medium">{v}</div>
                </div>
              ))}
            </div>
            <div className="mt-3 grid grid-cols-3 gap-2 border-t pt-2">
              <Stat label="By bat"><Value c={s.runs_by_bat} /></Stat>
              <Stat label="Extra total"><Value c={s.extras_total} /></Stat>
              <Stat label="Grand total"><Value c={s.grand_total} /></Stat>
              <Stat label="Run rate"><Value c={s.run_rate} /></Stat>
              <Stat label="Runs / wicket"><Value c={s.runs_per_wicket} /></Stat>
              <Stat label="Overs"><span className="tabular">{s.overs_for_rate.overs}</span></Stat>
            </div>
          </div>
          <div className="rounded-md border p-3 text-sm">
            <div className="mb-2 text-[11px] font-semibold uppercase tracking-wide text-muted-foreground">Milestones</div>
            {milestones.length === 0 && (iv.team_milestones ?? []).length === 0 ? (
              <p className="text-muted-foreground">None recorded.</p>
            ) : (
              <div className="space-y-1">
                {(iv.team_milestones ?? []).map((m) => (
                  <div key={"t" + m.milestone_runs} className="flex justify-between">
                    <span>Team {m.milestone_runs}</span>
                    <span className="tabular text-muted-foreground">
                      {d(m.minutes)} min · {d(m.balls)} balls
                    </span>
                  </div>
                ))}
                {milestones.map(({ b, m }) => (
                  <div key={b.id + m.milestone_runs} className="flex justify-between">
                    <span>
                      {b.player.name} {m.milestone_runs}
                    </span>
                    <span className="tabular text-muted-foreground">
                      {d(m.minutes)} min · {d(m.balls)} balls
                    </span>
                  </div>
                ))}
              </div>
            )}
          </div>
        </div>

        {(iv.fall_of_wickets ?? []).length > 0 && (
          <div className="px-4">
            <div className="mb-2 text-[11px] font-semibold uppercase tracking-wide text-muted-foreground">Fall of wickets</div>
            <div className="overflow-x-auto">
              <table className="w-full min-w-[640px] border-collapse text-center text-sm">
                <tbody>
                  {[
                    ["Wicket", (f: Q.FOWView) => f.wicket_number],
                    ["Score", (f: Q.FOWView) => f.score],
                    ["OG Bat", (f: Q.FOWView) => d(f.og_bat)],
                    ["Over", (f: Q.FOWView) => f.over?.overs ?? "—"],
                  ].map(([label, fn], ri) => (
                    <tr key={label as string} className={cn(ri === 0 && "bg-muted/50 font-semibold")}>
                      <th className="w-20 border px-2 py-1 text-left text-xs font-semibold text-muted-foreground">{label as string}</th>
                      {(iv.fall_of_wickets ?? []).map((f) => (
                        <td key={f.id} className="tabular border px-2 py-1" title={ri === 2 ? f.outgoing_player?.name : undefined}>
                          {(fn as (f: Q.FOWView) => React.ReactNode)(f)}
                        </td>
                      ))}
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </div>
        )}

        <Table>
          <TableHeader>
            <TableRow className="bg-muted/30 text-xs">
              <TableHead>Bowler</TableHead>
              <TableHead className="text-right">O</TableHead>
              <TableHead className="text-right">M</TableHead>
              <TableHead className="text-right">R</TableHead>
              <TableHead className="text-right">W</TableHead>
              <TableHead className="text-right">WD</TableHead>
              <TableHead className="text-right">NO</TableHead>
              <TableHead className="text-right">Econ</TableHead>
              <TableHead>Bowler type</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {(iv.bowling ?? []).map((b) => (
              <TableRow key={b.id}>
                <TableCell className="font-medium">{b.player.name}</TableCell>
                <TableCell className="tabular text-right">{b.overs.overs}</TableCell>
                <TableCell className="tabular text-right">{b.maidens}</TableCell>
                <TableCell className="tabular text-right">{b.runs_conceded}</TableCell>
                <TableCell className="tabular text-right font-semibold">{b.wickets}</TableCell>
                <TableCell className="tabular text-right">{b.wides}</TableCell>
                <TableCell className="tabular text-right">{b.no_balls}</TableCell>
                <TableCell className="tabular text-right text-muted-foreground">{b.economy.display}</TableCell>
                <TableCell className="text-muted-foreground">{b.bowling_type?.name ?? "—"}</TableCell>
              </TableRow>
            ))}
            <TableRow className="text-muted-foreground">
              <TableCell className="italic">Bowling extras &amp; other dismissals</TableCell>
              <TableCell />
              <TableCell />
              <TableCell className="text-right"><Value c={iv.bowling_extras.runs} /></TableCell>
              <TableCell className="text-right"><Value c={iv.bowling_extras.wickets} /></TableCell>
              <TableCell colSpan={4} />
            </TableRow>
          </TableBody>
          <TableFooter>
            <TableRow className="font-semibold">
              <TableCell>Totals</TableCell>
              <TableCell className="tabular text-right">{iv.bowling_totals.overs?.overs}</TableCell>
              <TableCell />
              <TableCell className="text-right"><Value c={iv.bowling_totals.runs} /></TableCell>
              <TableCell className="text-right"><Value c={iv.bowling_totals.wickets} /></TableCell>
              <TableCell className="tabular text-right">{iv.extras.wides}</TableCell>
              <TableCell className="tabular text-right">{iv.extras.no_balls}</TableCell>
              <TableCell colSpan={2} />
            </TableRow>
          </TableFooter>
        </Table>
        {iv.comments && <p className="px-4 pb-4 text-sm text-muted-foreground">{iv.comments}</p>}
        <div className="pb-1" />
      </CardContent>
    </Card>
  );
}

export const findingLabel: Record<string, string> = {
  BOWLING_RUNS_MISMATCH: "Bowling runs do not equal the total",
  BOWLING_WICKETS_MISMATCH: "Bowling wickets do not equal wickets fallen",
  WIDES_MISMATCH: "Bowlers' wides do not equal innings wides",
  NO_BALLS_MISMATCH: "Bowlers' no-balls do not equal innings no-balls",
  BALLS_MISMATCH: "Entered overs differ from bowlers' overs",
  WICKETS_MISMATCH: "Entered wickets differ from dismissals",
  FOW_COUNT_MISMATCH: "Fall-of-wicket rows do not match wickets",
  FOW_ORDER: "Fall of wickets out of order",
  OVERS_LIMIT: "More overs than allowed",
  DURATION_MISMATCH: "Innings time differs from start/finish",
  TEAM_MILESTONE_ORDER: "Team milestones out of order",
  RESULT_MISSING: "No result entered",
};

/** Findings lists consistency warnings (they block finalizing, not saving). */
export function Findings({ findings }: { findings: F.Finding[] }) {
  if (findings.length === 0)
    return (
      <div className="flex items-center gap-2 rounded-md border border-success/30 bg-success/5 p-3 text-sm text-success">
        <CheckCircle2 className="size-4" /> The scorecard adds up. No warnings.
      </div>
    );
  return (
    <div className="space-y-2">
      {findings.map((f, i) => (
        <div key={i} className="flex gap-2 rounded-md border border-warning/40 bg-warning/5 p-2.5 text-sm">
          <AlertTriangle className="mt-0.5 size-4 shrink-0 text-warning" />
          <div>
            <div className="font-medium">{findingLabel[f.code] ?? f.code}</div>
            <div className="text-xs text-muted-foreground">{f.message}</div>
          </div>
        </div>
      ))}
    </div>
  );
}

export function ScorecardView({ sc }: { sc: Q.Scorecard }) {
  const innings = sc.innings ?? [];
  return (
    <div className="grid gap-5 xl:grid-cols-[1fr_320px]">
      <div className="min-w-0 space-y-5">
        {(sc.findings ?? []).length > 0 && (
          <div className="xl:hidden">
            <Findings findings={sc.findings ?? []} />
          </div>
        )}
        {innings.length === 0 ? (
          <Card>
            <EmptyState title="No innings yet" hint="Open the Scoring tab to add the first innings." />
          </Card>
        ) : (
          innings.map((iv) => <InningsBlock key={iv.id} iv={iv} />)
        )}
      </div>
      <aside className="space-y-4">
        <Card className="gap-3 py-4">
          <CardHeader className="px-4">
            <CardTitle className="text-sm">Checks</CardTitle>
          </CardHeader>
          <CardContent className="px-4">
            <Findings findings={sc.findings ?? []} />
          </CardContent>
        </Card>
        <div className="flex gap-2 rounded-md border bg-muted/30 p-3 text-xs text-muted-foreground">
          <Info className="size-4 shrink-0" />
          <span>
            Figures marked <Badge variant="outline" className="px-1 py-0 text-[9px]">L</Badge> are calculated on this computer with formula set{" "}
            {sc.formula_set}
            {sc.provisional ? " (provisional)" : ""}; the server's values replace them after sync.
          </span>
        </div>
      </aside>
    </div>
  );
}
