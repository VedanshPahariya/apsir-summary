import { useEffect, useMemo, useState, type ReactNode } from "react";
import { ArrowDown, ArrowUp, ChevronDown, ChevronRight, Plus, Save, Trash2, Undo2 } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { Textarea } from "@/components/ui/textarea";
import { Confirm } from "@/components/common/confirm";
import { errorFor, Field } from "@/components/common/field";
import { EmptyState, Spinner } from "@/components/common/page";
import { SimpleSelect } from "@/components/common/select";
import { InningsService, type C, type Q } from "@/lib/api";
import type { AppError } from "@/lib/apperror";
import { useReference } from "@/lib/refdata";
import { cn } from "@/lib/utils";
import { CellInput, CellSelect, cellError, num } from "./grid";
import { useMatchEdit } from "./edit";
import { Findings, Value } from "./ScorecardView";

const s = (v: number | null | undefined) => (v === null || v === undefined ? "" : String(v));
const nz = (v: string) => num(v) ?? 0;
const SUB = "__sub";

function Section({ title, description, actions, children, dirty }: { title: string; description?: string; actions?: ReactNode; children: ReactNode; dirty?: boolean }) {
  return (
    <Card className="gap-3 py-4">
      <CardHeader className="flex flex-row flex-wrap items-start justify-between gap-2 px-4">
        <div>
          <CardTitle className="flex items-center gap-2 text-sm">
            {title}
            {dirty && <Badge variant="outline" className="border-warning/50 text-warning">Unsaved</Badge>}
          </CardTitle>
          {description && <CardDescription className="text-xs">{description}</CardDescription>}
        </div>
        <div className="flex items-center gap-2">{actions}</div>
      </CardHeader>
      <CardContent className="px-4">{children}</CardContent>
    </Card>
  );
}

function SaveBar({ dirty, busy, onSave, onReset }: { dirty: boolean; busy: boolean; onSave: () => void; onReset: () => void }) {
  return (
    <>
      <Button variant="ghost" size="sm" disabled={!dirty || busy} onClick={onReset}>
        <Undo2 /> Discard
      </Button>
      <Button size="sm" disabled={!dirty || busy} onClick={onSave}>
        {busy ? <Spinner /> : <Save />} Save
      </Button>
    </>
  );
}

// ── Innings header and extras ──────────────────────────────────────────

function InningsHeader({ iv, sc }: { iv: Q.InningsView; sc: Q.Scorecard }) {
  const run = useMatchEdit();
  const init = () => ({
    started_at: iv.started_at ?? "", finished_at: iv.finished_at ?? "", duration_minutes: s(iv.duration_minutes),
    captain_player_id: iv.captain?.id ?? "", wicketkeeper_player_id: iv.wicketkeeper?.id ?? "", overs: iv.entered_overs?.overs ?? "",
    wickets: s(iv.entered_wickets), status: iv.status, closure: iv.closure ?? "", comments: iv.comments ?? "",
    byes: s(iv.extras.byes), leg_byes: s(iv.extras.leg_byes), wides: s(iv.extras.wides), no_balls: s(iv.extras.no_balls), penalty_runs: s(iv.extras.penalty_runs),
  });
  const [f, setF] = useState(init);
  const [err, setErr] = useState<AppError | null>(null);
  const [busy, setBusy] = useState(false);
  const base = useMemo(init, [iv]);
  useEffect(() => setF(base), [base]);
  const dirty = JSON.stringify(f) !== JSON.stringify(base);
  const squad = (sc.squads ?? []).find((x) => x.team.id === iv.batting_team.id)?.players ?? [];
  const opts = squad.map((p) => ({ value: p.player.id, label: p.player.name }));
  const set = (k: keyof typeof f, v: string) => setF((x) => ({ ...x, [k]: v }));

  async function save() {
    setBusy(true);
    setErr(null);
    const input: C.InningsInput = {
      innings_number: iv.innings_number, batting_team_id: iv.batting_team.id, started_at: f.started_at || null, finished_at: f.finished_at || null,
      duration_minutes: num(f.duration_minutes), captain_player_id: f.captain_player_id || null, wicketkeeper_player_id: f.wicketkeeper_player_id || null,
      overs: f.overs || null, wickets: num(f.wickets), status: f.status, closure: f.closure || null, comments: f.comments || null,
    };
    let e = await run(() => InningsService.Update(iv.id, input));
    if (!e)
      e = await run(
        () => InningsService.SetExtras(iv.id, { byes: nz(f.byes), leg_byes: nz(f.leg_byes), wides: nz(f.wides), no_balls: nz(f.no_balls), penalty_runs: nz(f.penalty_runs) }),
        "Innings saved",
      );
    setErr(e);
    setBusy(false);
  }

  const time = (k: "started_at" | "finished_at", label: string) => (
    <Field label={label} error={errorFor(err, k)}>
      <Input type="time" value={f[k]} onChange={(e) => set(k, e.target.value)} className="h-8" />
    </Field>
  );
  const smallNum = (k: keyof typeof f, label: string) => (
    <Field label={label} error={errorFor(err, k as string)}>
      <Input inputMode="numeric" value={f[k]} onChange={(e) => set(k, e.target.value.replace(/[^\d]/g, ""))} className="tabular h-8" />
    </Field>
  );
  return (
    <Section
      title="Innings details and extras"
      description={`Batting: ${iv.batting_team.name} · Bowling: ${iv.bowling_team.name}`}
      dirty={dirty}
      actions={<SaveBar dirty={dirty} busy={busy} onSave={save} onReset={() => setF(base)} />}
    >
      <div className="grid gap-3 sm:grid-cols-3 lg:grid-cols-6">
        {time("started_at", "Started at")}
        {time("finished_at", "Finished at")}
        {smallNum("duration_minutes", "Innings time (min)")}
        <Field label="Overs (as entered)" error={errorFor(err, "overs")} hint="e.g. 19.4">
          <Input value={f.overs} onChange={(e) => set("overs", e.target.value)} className="tabular h-8" placeholder="20" />
        </Field>
        {smallNum("wickets", "Wickets (as entered)")}
        <Field label="Status" error={errorFor(err, "status")}>
          <SimpleSelect
            className="h-8"
            options={[{ value: "not_started", label: "Not started" }, { value: "in_progress", label: "In progress" }, { value: "closed", label: "Closed" }]}
            value={f.status}
            onChange={(v) => set("status", v ?? "not_started")}
            placeholder="Status"
          />
        </Field>
        <Field label="Captain" error={errorFor(err, "captain_player_id")} className="sm:col-span-2">
          <SimpleSelect className="h-8" options={opts} value={f.captain_player_id} onChange={(v) => set("captain_player_id", v ?? "")} placeholder="Choose" noneLabel="Not set" />
        </Field>
        <Field label="Wicket keeper" error={errorFor(err, "wicketkeeper_player_id")} className="sm:col-span-2">
          <SimpleSelect className="h-8" options={opts} value={f.wicketkeeper_player_id} onChange={(v) => set("wicketkeeper_player_id", v ?? "")} placeholder="Choose" noneLabel="Not set" />
        </Field>
        <Field label="Innings closed by" error={errorFor(err, "closure")} className="sm:col-span-2">
          <SimpleSelect
            className="h-8"
            options={[
              { value: "all_out", label: "All out" }, { value: "overs_complete", label: "Overs complete" }, { value: "declared", label: "Declared" },
              { value: "target_reached", label: "Target reached" }, { value: "abandoned", label: "Abandoned" }, { value: "other", label: "Other" },
            ]}
            value={f.closure}
            onChange={(v) => set("closure", v ?? "")}
            placeholder="Not closed"
            noneLabel="Not closed"
          />
        </Field>
        {smallNum("byes", "Byes")}
        {smallNum("leg_byes", "Leg byes")}
        {smallNum("wides", "Wides")}
        {smallNum("no_balls", "No balls")}
        {smallNum("penalty_runs", "Penalty runs")}
        <div />
        <Field label="Comments" error={errorFor(err, "comments")} className="sm:col-span-3 lg:col-span-6">
          <Textarea rows={2} value={f.comments} onChange={(e) => set("comments", e.target.value)} />
        </Field>
      </div>
    </Section>
  );
}

// ── Batting ────────────────────────────────────────────────────────────

interface BatRow {
  id: string;
  player_id: string;
  dismissal_type_id: string;
  fielder: string; // player id, SUB, or ""
  fielder_name: string;
  bowler_player_id: string;
  runs: string;
  minutes: string;
  balls: string;
  fours: string;
  sixes: string;
  milestones: { milestone_runs: string; minutes: string; balls: string }[];
  open: boolean;
}

function batRows(iv: Q.InningsView): BatRow[] {
  return (iv.batting ?? []).map((b) => ({
    id: b.id, player_id: b.player.id, dismissal_type_id: b.how_out?.id ?? "", fielder: b.fielder?.id ?? (b.fielder_name ? SUB : ""),
    fielder_name: b.fielder_name ?? "", bowler_player_id: b.bowler?.id ?? "", runs: b.did_not_bat ? "" : s(b.runs), minutes: s(b.minutes), balls: s(b.balls),
    fours: b.did_not_bat ? "" : s(b.fours), sixes: b.did_not_bat ? "" : s(b.sixes),
    milestones: (b.milestones ?? []).map((m) => ({ milestone_runs: s(m.milestone_runs), minutes: s(m.minutes), balls: s(m.balls) })), open: false,
  }));
}

const blankBat = (): BatRow => ({
  id: "", player_id: "", dismissal_type_id: "", fielder: "", fielder_name: "", bowler_player_id: "", runs: "", minutes: "", balls: "", fours: "", sixes: "", milestones: [], open: false,
});

function BattingCard({ iv, sc }: { iv: Q.InningsView; sc: Q.Scorecard }) {
  const run = useMatchEdit();
  const ref = useReference(true);
  const base = useMemo(() => batRows(iv), [iv]);
  const [rows, setRows] = useState<BatRow[]>(base);
  const [err, setErr] = useState<AppError | null>(null);
  const [busy, setBusy] = useState(false);
  useEffect(() => setRows(base), [base]);
  const strip = (r: BatRow[]) => JSON.stringify(r.map(({ open, ...x }) => x));
  const dirty = strip(rows) !== strip(base);
  const batSquad = (sc.squads ?? []).find((x) => x.team.id === iv.batting_team.id)?.players ?? [];
  const bowlSquad = (sc.squads ?? []).find((x) => x.team.id === iv.bowling_team.id)?.players ?? [];
  const dismissals = ref.data?.dismissal_types ?? [];
  const flags = (id: string) => dismissals.find((d) => d.id === id)?.flags as Record<string, unknown> | undefined;
  const upd = (i: number, p: Partial<BatRow>) => setRows((rs) => rs.map((r, j) => (j === i ? { ...r, ...p } : r)));
  const move = (i: number, d: number) =>
    setRows((rs) => {
      const n = [...rs];
      const [x] = n.splice(i, 1);
      n.splice(i + d, 0, x);
      return n;
    });
  const used = new Set(rows.map((r) => r.player_id));

  async function save() {
    setBusy(true);
    setErr(null);
    const entries: C.BattingEntryInput[] = rows
      .filter((r) => r.player_id)
      .map((r, i) => ({
        id: r.id || undefined, batting_position: i + 1, player_id: r.player_id, dismissal_type_id: r.dismissal_type_id || null,
        fielder_player_id: r.fielder && r.fielder !== SUB ? r.fielder : null, fielder_name: r.fielder === SUB ? r.fielder_name || null : null,
        bowler_player_id: r.bowler_player_id || null, runs: nz(r.runs), minutes: num(r.minutes), balls: num(r.balls), fours: nz(r.fours), sixes: nz(r.sixes),
        milestones: r.milestones.filter((m) => m.milestone_runs).map((m) => ({ milestone_runs: nz(m.milestone_runs), minutes: num(m.minutes), balls: num(m.balls) })),
      }));
    setErr(await run(() => InningsService.ReplaceBatting(iv.id, entries), "Batting saved"));
    setBusy(false);
  }

  const d = err?.details;
  return (
    <Section
      title="Batting"
      description="Up to 20 batters in batting order. Leave “How out” empty for a batter who did not bat. Enter moves down a column."
      dirty={dirty}
      actions={<SaveBar dirty={dirty} busy={busy} onSave={save} onReset={() => (setRows(base), setErr(null))} />}
    >
      {err && !err.details && <p className="mb-2 text-sm text-destructive">{err.message}</p>}
      <div className="overflow-x-auto" data-grid>
        <table className="w-full min-w-[920px] table-fixed text-sm">
          <thead className="text-left text-[11px] font-semibold uppercase tracking-wide text-muted-foreground">
            <tr className="border-b">
              <th className="w-8 py-1.5 text-right">#</th>
              <th className="w-7" />
              <th className="w-[19%] py-1.5">Batter</th>
              <th className="w-[13%]">How out</th>
              <th className="w-[17%]">Fielder</th>
              <th className="w-[16%]">Bowler</th>
              <th className="w-14 text-right">R</th>
              <th className="w-14 text-right">Min</th>
              <th className="w-14 text-right">Balls</th>
              <th className="w-12 text-right">4s</th>
              <th className="w-12 text-right">6s</th>
              <th className="w-20" />
            </tr>
          </thead>
          <tbody>
            {rows.map((r, i) => {
              const fl = flags(r.dismissal_type_id);
              const noBowler = !r.dismissal_type_id || fl?.bowler_rule === "forbidden";
              const noFielder = !r.dismissal_type_id || fl?.fielder_rule === "forbidden";
              const e = (...f: string[]) => cellError(d, "entries", i, ...f);
              return [
                <tr key={i} className="border-b border-border/60 hover:bg-muted/30">
                  <td className="tabular pr-1 text-right text-muted-foreground">{i + 1}</td>
                  <td>
                    <button
                      className="flex size-6 items-center justify-center rounded text-muted-foreground hover:bg-muted"
                      onClick={() => upd(i, { open: !r.open })}
                      aria-label="Milestones"
                      title="Milestones (50, 100…)"
                    >
                      {r.open ? <ChevronDown className="size-3.5" /> : <ChevronRight className="size-3.5" />}
                    </button>
                  </td>
                  <td>
                    <CellSelect r={i} c="player" value={r.player_id} invalid={!!e("player_id", "batting_position")} title={e("player_id", "batting_position")} onChange={(ev) => upd(i, { player_id: ev.target.value })}>
                      <option value="">Choose batter…</option>
                      {batSquad.map((p) => (
                        <option key={p.player.id} value={p.player.id} disabled={used.has(p.player.id) && p.player.id !== r.player_id}>
                          {p.player.name}
                        </option>
                      ))}
                    </CellSelect>
                  </td>
                  <td>
                    <CellSelect r={i} c="how" value={r.dismissal_type_id} invalid={!!e("dismissal_type_id")} title={e("dismissal_type_id")} onChange={(ev) => upd(i, { dismissal_type_id: ev.target.value })}>
                      <option value="">Did not bat</option>
                      {dismissals.map((x) => (
                        <option key={x.id} value={x.id} disabled={!x.is_active && x.id !== r.dismissal_type_id}>
                          {x.name}
                        </option>
                      ))}
                    </CellSelect>
                  </td>
                  <td>
                    <div className="flex gap-1">
                      <CellSelect r={i} c="fielder" value={r.fielder} disabled={noFielder} invalid={!!e("fielder_player_id", "fielder_name")} title={e("fielder_player_id", "fielder_name")} onChange={(ev) => upd(i, { fielder: ev.target.value })}>
                        <option value="">—</option>
                        {bowlSquad.map((p) => (
                          <option key={p.player.id} value={p.player.id}>
                            {p.player.name}
                          </option>
                        ))}
                        <option value={SUB}>Substitute (type name)…</option>
                      </CellSelect>
                      {r.fielder === SUB && <CellInput r={i} c="subname" placeholder="Sub's name" value={r.fielder_name} onChange={(ev) => upd(i, { fielder_name: ev.target.value })} className="w-28" />}
                    </div>
                  </td>
                  <td>
                    <CellSelect r={i} c="bowler" value={r.bowler_player_id} disabled={noBowler} invalid={!!e("bowler_player_id")} title={e("bowler_player_id")} onChange={(ev) => upd(i, { bowler_player_id: ev.target.value })}>
                      <option value="">—</option>
                      {bowlSquad.map((p) => (
                        <option key={p.player.id} value={p.player.id}>
                          {p.player.name}
                        </option>
                      ))}
                    </CellSelect>
                  </td>
                  {(["runs", "minutes", "balls", "fours", "sixes"] as const).map((k) => (
                    <td key={k}>
                      <CellInput r={i} c={k} inputMode="numeric" className="text-right" value={r[k]} invalid={!!e(k)} title={e(k)} onChange={(ev) => upd(i, { [k]: ev.target.value.replace(/[^\d]/g, "") })} />
                    </td>
                  ))}
                  <td>
                    <div className="flex justify-end">
                      <Button variant="ghost" size="icon" className="size-7" disabled={i === 0} onClick={() => move(i, -1)} aria-label="Move up">
                        <ArrowUp className="size-3.5" />
                      </Button>
                      <Button variant="ghost" size="icon" className="size-7" disabled={i === rows.length - 1} onClick={() => move(i, 1)} aria-label="Move down">
                        <ArrowDown className="size-3.5" />
                      </Button>
                      <Button variant="ghost" size="icon" className="size-7 text-muted-foreground" onClick={() => setRows((rs) => rs.filter((_, j) => j !== i))} aria-label="Remove row">
                        <Trash2 className="size-3.5" />
                      </Button>
                    </div>
                  </td>
                </tr>,
                r.open && (
                  <tr key={i + "m"} className="bg-muted/30">
                    <td colSpan={2} />
                    <td colSpan={10} className="py-2">
                      <div className="flex flex-wrap items-center gap-2 text-xs">
                        <span className="font-medium text-muted-foreground">Milestones</span>
                        {r.milestones.map((m, mi) => (
                          <span key={mi} className="flex items-center gap-1 rounded-md border bg-background px-1.5 py-0.5">
                            <select
                              className="bg-transparent text-xs dark:[color-scheme:dark]"
                              value={m.milestone_runs}
                              onChange={(ev) => upd(i, { milestones: r.milestones.map((x, xi) => (xi === mi ? { ...x, milestone_runs: ev.target.value } : x)) })}
                            >
                              {[50, 100, 150, 200, 250, 300].map((v) => (
                                <option key={v} value={v}>
                                  {v}
                                </option>
                              ))}
                            </select>
                            <input className="tabular w-10 bg-transparent text-right" placeholder="min" value={m.minutes} onChange={(ev) => upd(i, { milestones: r.milestones.map((x, xi) => (xi === mi ? { ...x, minutes: ev.target.value } : x)) })} />
                            <span className="text-muted-foreground">min</span>
                            <input className="tabular w-10 bg-transparent text-right" placeholder="balls" value={m.balls} onChange={(ev) => upd(i, { milestones: r.milestones.map((x, xi) => (xi === mi ? { ...x, balls: ev.target.value } : x)) })} />
                            <span className="text-muted-foreground">balls</span>
                            <button onClick={() => upd(i, { milestones: r.milestones.filter((_, xi) => xi !== mi) })} aria-label="Remove milestone" className="text-muted-foreground hover:text-destructive">
                              <Trash2 className="size-3" />
                            </button>
                          </span>
                        ))}
                        <Button
                          variant="outline"
                          size="sm"
                          className="h-6 text-xs"
                          onClick={() => upd(i, { milestones: [...r.milestones, { milestone_runs: String(50 * (r.milestones.length + 1)), minutes: "", balls: "" }] })}
                        >
                          <Plus className="size-3" /> Add milestone
                        </Button>
                        {cellError(d, "entries", i, "milestones.0.milestone_runs", "milestones.0.balls", "milestones.0.minutes", "milestones.1.balls") && (
                          <span className="text-destructive">{cellError(d, "entries", i, "milestones.0.milestone_runs", "milestones.0.balls", "milestones.0.minutes", "milestones.1.balls")}</span>
                        )}
                      </div>
                    </td>
                  </tr>
                ),
              ];
            })}
          </tbody>
        </table>
      </div>
      <div className="mt-2 flex items-center justify-between">
        <Button variant="outline" size="sm" disabled={rows.length >= 20} onClick={() => setRows((rs) => [...rs, blankBat()])}>
          <Plus /> Add batter
        </Button>
        {batSquad.length === 0 && <span className="text-xs text-warning">Choose the {iv.batting_team.name} squad first (Squads tab).</span>}
        {d && Object.keys(d).filter((k) => !k.startsWith("entries.")).map((k) => <span key={k} className="text-xs text-destructive">{d[k].join(" ")}</span>)}
      </div>
    </Section>
  );
}

// ── Bowling ────────────────────────────────────────────────────────────

interface BowlRow {
  id: string;
  player_id: string;
  bowling_type_id: string;
  overs: string;
  maidens: string;
  runs_conceded: string;
  wickets: string;
  wides: string;
  no_balls: string;
}

function BowlingCard({ iv, sc }: { iv: Q.InningsView; sc: Q.Scorecard }) {
  const run = useMatchEdit();
  const ref = useReference(true);
  const base = useMemo<BowlRow[]>(
    () =>
      (iv.bowling ?? []).map((b) => ({
        id: b.id, player_id: b.player.id, bowling_type_id: b.bowling_type?.id ?? "", overs: b.overs.overs, maidens: s(b.maidens), runs_conceded: s(b.runs_conceded),
        wickets: s(b.wickets), wides: s(b.wides), no_balls: s(b.no_balls),
      })),
    [iv],
  );
  const [rows, setRows] = useState(base);
  const [err, setErr] = useState<AppError | null>(null);
  const [busy, setBusy] = useState(false);
  useEffect(() => setRows(base), [base]);
  const dirty = JSON.stringify(rows) !== JSON.stringify(base);
  const squad = (sc.squads ?? []).find((x) => x.team.id === iv.bowling_team.id)?.players ?? [];
  const upd = (i: number, p: Partial<BowlRow>) => setRows((rs) => rs.map((r, j) => (j === i ? { ...r, ...p } : r)));
  const used = new Set(rows.map((r) => r.player_id));
  async function save() {
    setBusy(true);
    setErr(null);
    const entries: C.BowlingEntryInput[] = rows
      .filter((r) => r.player_id)
      .map((r, i) => ({
        id: r.id || undefined, bowling_order: i + 1, player_id: r.player_id, bowling_type_id: r.bowling_type_id || null, overs: r.overs || "0",
        maidens: nz(r.maidens), runs_conceded: nz(r.runs_conceded), wickets: nz(r.wickets), wides: nz(r.wides), no_balls: nz(r.no_balls),
      }));
    setErr(await run(() => InningsService.ReplaceBowling(iv.id, entries), "Bowling saved"));
    setBusy(false);
  }
  const d = err?.details;
  const blank: BowlRow = { id: "", player_id: "", bowling_type_id: "", overs: "", maidens: "", runs_conceded: "", wickets: "", wides: "", no_balls: "" };
  return (
    <Section
      title="Bowling"
      description="Overs as 4 or 3.2 (balls 0–5). Bowlers' wides and no-balls should add up to the innings extras."
      dirty={dirty}
      actions={<SaveBar dirty={dirty} busy={busy} onSave={save} onReset={() => (setRows(base), setErr(null))} />}
    >
      <div className="overflow-x-auto" data-grid>
        <table className="w-full min-w-[760px] text-sm">
          <thead className="text-left text-[11px] font-semibold uppercase tracking-wide text-muted-foreground">
            <tr className="border-b">
              <th className="w-8 py-1.5 text-right">#</th>
              <th className="py-1.5">Bowler</th>
              <th>Bowler type</th>
              {["O", "M", "R", "W", "WD", "NO"].map((h) => (
                <th key={h} className="w-14 text-right">
                  {h}
                </th>
              ))}
              <th className="w-10" />
            </tr>
          </thead>
          <tbody>
            {rows.map((r, i) => {
              const e = (...f: string[]) => cellError(d, "entries", i, ...f);
              return (
                <tr key={i} className="border-b border-border/60 hover:bg-muted/30">
                  <td className="tabular pr-1 text-right text-muted-foreground">{i + 1}</td>
                  <td>
                    <CellSelect r={i} c="bowler" value={r.player_id} invalid={!!e("player_id")} title={e("player_id")} onChange={(ev) => upd(i, { player_id: ev.target.value })}>
                      <option value="">Choose bowler…</option>
                      {squad.map((p) => (
                        <option key={p.player.id} value={p.player.id} disabled={used.has(p.player.id) && p.player.id !== r.player_id}>
                          {p.player.name}
                        </option>
                      ))}
                    </CellSelect>
                  </td>
                  <td>
                    <CellSelect r={i} c="type" value={r.bowling_type_id} invalid={!!e("bowling_type_id")} onChange={(ev) => upd(i, { bowling_type_id: ev.target.value })}>
                      <option value="">—</option>
                      {(ref.data?.bowling_types ?? []).map((t) => (
                        <option key={t.id} value={t.id} disabled={!t.is_active && t.id !== r.bowling_type_id}>
                          {t.name}
                        </option>
                      ))}
                    </CellSelect>
                  </td>
                  <td>
                    <CellInput r={i} c="overs" className="text-right" value={r.overs} invalid={!!e("overs")} title={e("overs")} onChange={(ev) => upd(i, { overs: ev.target.value.replace(/[^\d.]/g, "") })} />
                  </td>
                  {(["maidens", "runs_conceded", "wickets", "wides", "no_balls"] as const).map((k) => (
                    <td key={k}>
                      <CellInput r={i} c={k} inputMode="numeric" className="text-right" value={r[k]} invalid={!!e(k)} title={e(k)} onChange={(ev) => upd(i, { [k]: ev.target.value.replace(/[^\d]/g, "") })} />
                    </td>
                  ))}
                  <td>
                    <Button variant="ghost" size="icon" className="size-7 text-muted-foreground" onClick={() => setRows((rs) => rs.filter((_, j) => j !== i))} aria-label="Remove row">
                      <Trash2 className="size-3.5" />
                    </Button>
                  </td>
                </tr>
              );
            })}
          </tbody>
          <tfoot className="text-sm text-muted-foreground">
            <tr className="border-b">
              <td />
              <td className="py-1.5 italic" colSpan={4}>
                Bowling extras &amp; other dismissals
              </td>
              <td />
              <td className="text-right"><Value c={iv.bowling_extras.runs} /></td>
              <td className="text-right"><Value c={iv.bowling_extras.wickets} /></td>
              <td colSpan={3} />
            </tr>
            <tr className="font-semibold text-foreground">
              <td />
              <td className="py-1.5" colSpan={2}>
                Totals (last saved)
              </td>
              <td className="tabular text-right">{iv.bowling_totals.overs?.overs}</td>
              <td />
              <td className="text-right"><Value c={iv.bowling_totals.runs} /></td>
              <td className="text-right"><Value c={iv.bowling_totals.wickets} /></td>
              <td colSpan={3} />
            </tr>
          </tfoot>
        </table>
      </div>
      <Button variant="outline" size="sm" className="mt-2" onClick={() => setRows((rs) => [...rs, blank])}>
        <Plus /> Add bowler
      </Button>
    </Section>
  );
}

// ── Fall of wickets and team milestones ────────────────────────────────

function FOWCard({ iv }: { iv: Q.InningsView }) {
  const run = useMatchEdit();
  const base = useMemo(
    () => (iv.fall_of_wickets ?? []).map((f) => ({ id: f.id, score: s(f.score), over: f.over?.overs ?? "", out: f.outgoing_batting_entry_id ?? "" })),
    [iv],
  );
  const [rows, setRows] = useState(base);
  const [err, setErr] = useState<AppError | null>(null);
  const [busy, setBusy] = useState(false);
  useEffect(() => setRows(base), [base]);
  const dirty = JSON.stringify(rows) !== JSON.stringify(base);
  const batters = (iv.batting ?? []).filter((b) => !b.did_not_bat);
  const upd = (i: number, p: Partial<(typeof rows)[number]>) => setRows((rs) => rs.map((r, j) => (j === i ? { ...r, ...p } : r)));
  async function save() {
    setBusy(true);
    setErr(null);
    const entries: C.FOWInput[] = rows.map((r, i) => ({ id: r.id || undefined, wicket_number: i + 1, score: nz(r.score), over: r.over || null, outgoing_batting_entry_id: r.out || null }));
    setErr(await run(() => InningsService.ReplaceFallOfWickets(iv.id, entries), "Fall of wickets saved"));
    setBusy(false);
  }
  const d = err?.details;
  return (
    <Section title="Fall of wickets" description="Score, over and the outgoing batter for each wicket." dirty={dirty} actions={<SaveBar dirty={dirty} busy={busy} onSave={save} onReset={() => setRows(base)} />}>
      <div className="overflow-x-auto" data-grid>
        <table className="w-full min-w-[560px] text-sm">
          <thead className="text-left text-[11px] font-semibold uppercase tracking-wide text-muted-foreground">
            <tr className="border-b">
              <th className="w-16 py-1.5">Wicket</th>
              <th className="w-24 text-right">Score</th>
              <th className="w-24 text-right">Over</th>
              <th className="pl-3">Outgoing batter (OG Bat)</th>
              <th className="w-10" />
            </tr>
          </thead>
          <tbody>
            {rows.map((r, i) => {
              const e = (...f: string[]) => cellError(d, "entries", i, ...f);
              return (
                <tr key={i} className="border-b border-border/60">
                  <td className="tabular font-medium">{i + 1}</td>
                  <td>
                    <CellInput r={i} c="score" inputMode="numeric" className="text-right" value={r.score} invalid={!!e("score")} title={e("score")} onChange={(ev) => upd(i, { score: ev.target.value.replace(/[^\d]/g, "") })} />
                  </td>
                  <td>
                    <CellInput r={i} c="over" className="text-right" value={r.over} placeholder="6.4" invalid={!!e("over")} title={e("over")} onChange={(ev) => upd(i, { over: ev.target.value.replace(/[^\d.]/g, "") })} />
                  </td>
                  <td className="pl-3">
                    <CellSelect r={i} c="out" value={r.out} invalid={!!e("outgoing_batting_entry_id", "wicket_number")} title={e("outgoing_batting_entry_id", "wicket_number")} onChange={(ev) => upd(i, { out: ev.target.value })}>
                      <option value="">—</option>
                      {batters.map((b) => (
                        <option key={b.id} value={b.id}>
                          {b.batting_position}. {b.player.name} {b.how_out ? `(${b.how_out.name})` : ""}
                        </option>
                      ))}
                    </CellSelect>
                  </td>
                  <td>
                    <Button variant="ghost" size="icon" className="size-7 text-muted-foreground" onClick={() => setRows((rs) => rs.filter((_, j) => j !== i))} aria-label="Remove wicket">
                      <Trash2 className="size-3.5" />
                    </Button>
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
      <Button variant="outline" size="sm" className="mt-2" disabled={rows.length >= 20} onClick={() => setRows((rs) => [...rs, { id: "", score: "", over: "", out: "" }])}>
        <Plus /> Add wicket
      </Button>
    </Section>
  );
}

function TeamMilestonesCard({ iv }: { iv: Q.InningsView }) {
  const run = useMatchEdit();
  const base = useMemo(() => (iv.team_milestones ?? []).map((m) => ({ runs: s(m.milestone_runs), minutes: s(m.minutes), balls: s(m.balls) })), [iv]);
  const [rows, setRows] = useState(base);
  const [err, setErr] = useState<AppError | null>(null);
  const [busy, setBusy] = useState(false);
  useEffect(() => setRows(base), [base]);
  const dirty = JSON.stringify(rows) !== JSON.stringify(base);
  async function save() {
    setBusy(true);
    setErr(null);
    setErr(await run(() => InningsService.ReplaceTeamMilestones(iv.id, rows.map((r) => ({ milestone_runs: nz(r.runs), minutes: num(r.minutes), balls: num(r.balls) }))), "Team milestones saved"));
    setBusy(false);
  }
  const upd = (i: number, p: Partial<(typeof rows)[number]>) => setRows((rs) => rs.map((r, j) => (j === i ? { ...r, ...p } : r)));
  return (
    <Section title="Team milestones" description="Minutes and balls taken to reach 50, 100, 150…" dirty={dirty} actions={<SaveBar dirty={dirty} busy={busy} onSave={save} onReset={() => setRows(base)} />}>
      <div className="grid gap-2 sm:grid-cols-2 xl:grid-cols-3" data-grid>
        {rows.map((r, i) => {
          const e = cellError(err?.details, "entries", i, "milestone_runs", "minutes", "balls");
          return (
            <div key={i} className={cn("flex items-center gap-1 rounded-md border px-2 py-1", e && "border-destructive")} title={e}>
              <span className="text-xs text-muted-foreground">Runs</span>
              <CellInput r={i} c="runs" className="w-14 text-right" value={r.runs} onChange={(ev) => upd(i, { runs: ev.target.value.replace(/[^\d]/g, "") })} />
              <CellInput r={i} c="min" className="w-14 text-right" placeholder="min" value={r.minutes} onChange={(ev) => upd(i, { minutes: ev.target.value.replace(/[^\d]/g, "") })} />
              <span className="text-xs text-muted-foreground">min</span>
              <CellInput r={i} c="balls" className="w-14 text-right" placeholder="balls" value={r.balls} onChange={(ev) => upd(i, { balls: ev.target.value.replace(/[^\d]/g, "") })} />
              <span className="text-xs text-muted-foreground">balls</span>
              <Button variant="ghost" size="icon" className="ml-auto size-7 text-muted-foreground" onClick={() => setRows((rs) => rs.filter((_, j) => j !== i))} aria-label="Remove">
                <Trash2 className="size-3.5" />
              </Button>
            </div>
          );
        })}
      </div>
      <Button variant="outline" size="sm" className="mt-2" onClick={() => setRows((rs) => [...rs, { runs: String(50 * (rs.length + 1)), minutes: "", balls: "" }])}>
        <Plus /> Add milestone
      </Button>
    </Section>
  );
}

// ── Scoring tab ────────────────────────────────────────────────────────

function AddInnings({ sc, open, onOpenChange, onCreated }: { sc: Q.Scorecard; open: boolean; onOpenChange: (o: boolean) => void; onCreated: (id: string) => void }) {
  const run = useMatchEdit();
  const m = sc.match;
  const used = new Set((sc.innings ?? []).map((i) => i.innings_number));
  const next = [1, 2, 3, 4].find((n) => !used.has(n)) ?? 1;
  const last = (sc.innings ?? []).at(-1);
  const defaultTeam = last ? (last.batting_team.id === m.team_a.id ? m.team_b.id : m.team_a.id) : m.toss_decision === "bowl" && m.toss_winner ? (m.toss_winner.id === m.team_a.id ? m.team_b.id : m.team_a.id) : (m.toss_winner?.id ?? m.team_a.id);
  const [team, setTeam] = useState(defaultTeam);
  const [start, setStart] = useState("");
  const [busy, setBusy] = useState(false);
  useEffect(() => setTeam(defaultTeam), [open]);
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-sm">
        <DialogHeader>
          <DialogTitle>Add innings {next}</DialogTitle>
          <DialogDescription>The bowling side is set automatically.</DialogDescription>
        </DialogHeader>
        <div className="space-y-3">
          <Field label="Batting team">
            <SimpleSelect options={[{ value: m.team_a.id, label: m.team_a.name }, { value: m.team_b.id, label: m.team_b.name }]} value={team} onChange={(v) => setTeam(v ?? m.team_a.id)} placeholder="Team" />
          </Field>
          <Field label="Started at">
            <Input type="time" value={start} onChange={(e) => setStart(e.target.value)} />
          </Field>
        </div>
        <DialogFooter>
          <Button
            disabled={busy}
            onClick={async () => {
              setBusy(true);
              let id = "";
              const e = await run(async () => {
                id = await InningsService.Create(m.id, {
                  innings_number: next, batting_team_id: team, started_at: start || null, finished_at: null, duration_minutes: null, captain_player_id: null,
                  wicketkeeper_player_id: null, overs: null, wickets: null, status: start ? "in_progress" : "not_started", closure: null, comments: null,
                });
              }, `Innings ${next} added`);
              setBusy(false);
              if (!e) {
                onOpenChange(false);
                onCreated(id);
              }
            }}
          >
            {busy && <Spinner />} Add innings
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

export function Scoring({ sc }: { sc: Q.Scorecard }) {
  const run = useMatchEdit();
  const innings = sc.innings ?? [];
  const [sel, setSel] = useState<string>(innings[0]?.id ?? "");
  const [adding, setAdding] = useState(false);
  useEffect(() => {
    if (!innings.find((i) => i.id === sel) && innings[0]) setSel(innings[0].id);
  }, [innings, sel]);
  const iv = innings.find((i) => i.id === sel);
  const squadsReady = (sc.squads ?? []).length === 2;

  if (innings.length === 0)
    return (
      <Card>
        <EmptyState
          title="No innings yet"
          hint={squadsReady ? "Add the first innings to start scoring." : "Choose both squads first, then add the first innings."}
          action={<Button onClick={() => setAdding(true)}><Plus /> Add innings 1</Button>}
        />
        <AddInnings sc={sc} open={adding} onOpenChange={setAdding} onCreated={setSel} />
      </Card>
    );

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center gap-2">
        <Tabs value={sel} onValueChange={setSel}>
          <TabsList>
            {innings.map((i) => (
              <TabsTrigger key={i.id} value={i.id}>
                Innings {i.innings_number} · {i.batting_team.name}
              </TabsTrigger>
            ))}
          </TabsList>
        </Tabs>
        {innings.length < 4 && (
          <Button variant="outline" size="sm" onClick={() => setAdding(true)}>
            <Plus /> Add innings
          </Button>
        )}
        {iv && (
          <Confirm
            trigger={
              <Button variant="ghost" size="sm" className="ml-auto text-destructive">
                <Trash2 /> Delete innings
              </Button>
            }
            title={`Delete innings ${iv.innings_number}?`}
            description="Its batting, bowling, fall of wickets and milestones go with it."
            action="Delete innings"
            onConfirm={() => run(() => InningsService.Delete(iv.id), "Innings deleted")}
          />
        )}
      </div>
      {iv && (
        <div className="grid gap-4 2xl:grid-cols-[1fr_300px]">
          <div className="min-w-0 space-y-4">
            <InningsHeader iv={iv} sc={sc} />
            <BattingCard iv={iv} sc={sc} />
            <BowlingCard iv={iv} sc={sc} />
            <FOWCard iv={iv} />
            <TeamMilestonesCard iv={iv} />
          </div>
          <aside className="space-y-3 2xl:sticky 2xl:top-16 2xl:self-start">
            <Card className="gap-2 py-4">
              <CardHeader className="px-4">
                <CardTitle className="text-sm">Innings total (last saved)</CardTitle>
              </CardHeader>
              <CardContent className="space-y-1 px-4 text-sm">
                <div className="text-3xl font-semibold tabular-nums">
                  <Value c={iv.summary.grand_total} bare />/<Value c={iv.summary.computed_wickets} bare />
                </div>
                <div className="text-muted-foreground">
                  {iv.summary.overs_for_rate.overs} overs · RR <Value c={iv.summary.run_rate} />
                </div>
                <div className="grid grid-cols-2 gap-1 pt-2 text-xs">
                  <span className="text-muted-foreground">By bat</span><Value c={iv.summary.runs_by_bat} className="text-right" />
                  <span className="text-muted-foreground">Extras</span><Value c={iv.summary.extras_total} className="text-right" />
                  <span className="text-muted-foreground">Penalty</span><span className="tabular text-right">{iv.summary.penalty_runs}</span>
                  <span className="text-muted-foreground">Runs / wicket</span><Value c={iv.summary.runs_per_wicket} className="text-right" />
                </div>
              </CardContent>
            </Card>
            <Findings findings={(sc.findings ?? []).filter((f) => !f.innings_id || f.innings_id === iv.id)} />
          </aside>
        </div>
      )}
      <AddInnings sc={sc} open={adding} onOpenChange={setAdding} onCreated={setSel} />
    </div>
  );
}
