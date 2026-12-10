import { useEffect, useMemo, useState } from "react";
import { Check, Save } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Combobox } from "@/components/common/combobox";
import { errorFor, Field, FormError } from "@/components/common/field";
import { EmptyState, LoadingBlock, Spinner } from "@/components/common/page";
import { SimpleSelect } from "@/components/common/select";
import { MatchService, TeamService, type C, type Q } from "@/lib/api";
import type { AppError } from "@/lib/apperror";
import { formatDateTime } from "@/lib/format";
import { useApi } from "@/lib/query";
import { toOptions, useMasterOptions, useReference } from "@/lib/refdata";
import { useKeysetList } from "@/lib/list";
import { useMatchEdit } from "./edit";

// ── Squads ─────────────────────────────────────────────────────────────

function SquadPicker({ sc, team }: { sc: Q.Scorecard; team: Q.Ref }) {
  const run = useMatchEdit();
  const roster = useApi(["roster", team.id], () => TeamService.Roster(team.id));
  const current = useMemo(() => ((sc.squads ?? []).find((s) => s.team.id === team.id)?.players ?? []).map((p) => p.player.id), [sc, team.id]);
  const [sel, setSel] = useState<string[]>(current);
  const [err, setErr] = useState<AppError | null>(null);
  const [busy, setBusy] = useState(false);
  useEffect(() => setSel(current), [current]);
  const dirty = JSON.stringify(sel) !== JSON.stringify(current);
  const toggle = (id: string) => setSel((s) => (s.includes(id) ? s.filter((x) => x !== id) : [...s, id]));
  const rows = roster.data ?? [];
  return (
    <Card className="gap-3 py-4">
      <CardHeader className="flex flex-row items-start justify-between px-4">
        <div>
          <CardTitle className="text-sm">{team.name}</CardTitle>
          <CardDescription className="text-xs">{sel.length} of up to 20 selected, in roster order</CardDescription>
        </div>
        <div className="flex gap-2">
          <Button variant="ghost" size="sm" onClick={() => setSel(rows.map((r) => r.player.id))} disabled={!rows.length}>
            Select all
          </Button>
          <Button
            size="sm"
            disabled={!dirty || busy}
            onClick={async () => {
              setBusy(true);
              const order = rows.map((r) => r.player.id).filter((id) => sel.includes(id));
              setErr(await run(() => MatchService.SetSquad(sc.match.id, team.id, order), `${team.name} squad saved`));
              setBusy(false);
            }}
          >
            {busy ? <Spinner /> : <Save />} Save squad
          </Button>
        </div>
      </CardHeader>
      <CardContent className="px-4">
        {err && <p className="mb-2 text-sm text-destructive">{err.details ? Object.values(err.details).flat().join(" ") : err.message}</p>}
        {roster.isLoading ? (
          <LoadingBlock rows={4} />
        ) : rows.length === 0 ? (
          <EmptyState title="Roster is empty" hint={`Add players to ${team.name} on the Teams page first.`} />
        ) : (
          <div className="grid gap-1 sm:grid-cols-2">
            {rows.map((r) => (
              <label key={r.id} className="flex cursor-pointer items-center gap-2 rounded-md px-2 py-1.5 text-sm hover:bg-muted">
                <Checkbox checked={sel.includes(r.player.id)} onCheckedChange={() => toggle(r.player.id)} />
                <span className="truncate">{r.player.name}</span>
                {r.is_default_captain && <Badge variant="secondary" className="ml-auto text-[10px]">C</Badge>}
                {r.is_default_wicketkeeper && <Badge variant="secondary" className="text-[10px]">WK</Badge>}
              </label>
            ))}
          </div>
        )}
      </CardContent>
    </Card>
  );
}

export function Squads({ sc }: { sc: Q.Scorecard }) {
  return (
    <div className="grid gap-4 lg:grid-cols-2">
      <SquadPicker sc={sc} team={sc.match.team_a} />
      <SquadPicker sc={sc} team={sc.match.team_b} />
    </div>
  );
}

// ── Officials and result ───────────────────────────────────────────────

export function OfficialsResult({ sc }: { sc: Q.Scorecard }) {
  const run = useMatchEdit();
  const ref = useReference(true);
  const umpires = useMasterOptions("umpire");
  const referees = useMasterOptions("referee");
  const scorers = useMasterOptions("scorer");
  const m = sc.match;
  const baseO = useMemo<C.OfficialsInput>(() => ({ umpire_1_id: m.umpire_1?.id ?? null, umpire_2_id: m.umpire_2?.id ?? null, referee_id: m.referee?.id ?? null, scorer_id: m.scorer?.id ?? null }), [m]);
  const baseR = useMemo<C.ResultInput>(
    () => ({
      result_type_id: m.result_type?.id ?? null, winner_team_id: m.winner?.id ?? null, win_margin: m.win_margin ?? null, win_margin_type: m.win_margin_type ?? null,
      result_text: m.result_text ?? null, player_of_match_id: m.player_of_match?.id ?? null,
    }),
    [m],
  );
  const [o, setO] = useState(baseO);
  const [r, setR] = useState(baseR);
  const [oErr, setOErr] = useState<AppError | null>(null);
  const [rErr, setRErr] = useState<AppError | null>(null);
  const [busy, setBusy] = useState<"o" | "r" | null>(null);
  useEffect(() => setO(baseO), [baseO]);
  useEffect(() => setR(baseR), [baseR]);
  const rt = ref.data?.result_types?.find((x) => x.id === r.result_type_id);
  const needsWinner = rt?.flags?.requires_winner === true;
  const allowsMargin = rt?.flags?.allows_margin === true;
  const squadPlayers = (sc.squads ?? []).flatMap((s) => (s.players ?? []).map((p) => ({ value: p.player.id, label: p.player.name, hint: s.team.name })));
  const teams = [{ value: m.team_a.id, label: m.team_a.name }, { value: m.team_b.id, label: m.team_b.name }];

  return (
    <div className="grid gap-4 lg:grid-cols-2">
      <Card className="gap-3 py-4">
        <CardHeader className="px-4">
          <CardTitle className="text-sm">Result</CardTitle>
          <CardDescription className="text-xs">Saving a result marks the match completed.</CardDescription>
        </CardHeader>
        <CardContent className="space-y-3 px-4">
          <FormError err={rErr} shown={["result_type_id", "winner_team_id", "win_margin", "win_margin_type", "result_text", "player_of_match_id"]} />
          <Field label="Result" error={errorFor(rErr, "result_type_id")}>
            <SimpleSelect
              options={toOptions(ref.data?.result_types?.filter((x) => x.is_active || x.id === r.result_type_id))}
              value={r.result_type_id}
              onChange={(v) => setR({ ...r, result_type_id: v, ...(v ? {} : { winner_team_id: null, win_margin: null, win_margin_type: null }) })}
              placeholder="No result yet"
              noneLabel="No result yet"
            />
          </Field>
          {needsWinner && (
            <Field label="Winner" error={errorFor(rErr, "winner_team_id")} required>
              <SimpleSelect options={teams} value={r.winner_team_id} onChange={(v) => setR({ ...r, winner_team_id: v })} placeholder="Choose winner" />
            </Field>
          )}
          {allowsMargin && (
            <div className="grid grid-cols-2 gap-3">
              <Field label="Won by" error={errorFor(rErr, "win_margin")} required>
                <Input type="number" min={0} value={r.win_margin ?? ""} onChange={(e) => setR({ ...r, win_margin: e.target.value ? Number(e.target.value) : null })} />
              </Field>
              <Field label="Margin in" error={errorFor(rErr, "win_margin_type")} required>
                <SimpleSelect options={[{ value: "runs", label: "Runs" }, { value: "wickets", label: "Wickets" }]} value={r.win_margin_type} onChange={(v) => setR({ ...r, win_margin_type: v })} placeholder="Choose" />
              </Field>
            </div>
          )}
          <Field label="Man of the match" error={errorFor(rErr, "player_of_match_id")}>
            <Combobox options={squadPlayers} value={r.player_of_match_id} onChange={(v) => setR({ ...r, player_of_match_id: v })} placeholder="Choose player" allLabel="Not chosen" />
          </Field>
          <Field label="Result note" error={errorFor(rErr, "result_text")} hint="Shown on the scorecard, e.g. “Lucknow won by 4 wickets”">
            <Input value={r.result_text ?? ""} onChange={(e) => setR({ ...r, result_text: e.target.value || null })} />
          </Field>
          <Button
            disabled={busy !== null || JSON.stringify(r) === JSON.stringify(baseR)}
            onClick={async () => {
              setBusy("r");
              setRErr(await run(() => MatchService.SetResult(m.id, r), "Result saved"));
              setBusy(null);
            }}
          >
            {busy === "r" ? <Spinner /> : <Check />} Save result
          </Button>
        </CardContent>
      </Card>
      <Card className="gap-3 py-4">
        <CardHeader className="px-4">
          <CardTitle className="text-sm">Officials</CardTitle>
          <CardDescription className="text-xs">Add names under Grounds &amp; officials first.</CardDescription>
        </CardHeader>
        <CardContent className="space-y-3 px-4">
          <FormError err={oErr} shown={["umpire_1_id", "umpire_2_id", "referee_id", "scorer_id"]} />
          <div className="grid grid-cols-2 gap-3">
            <Field label="Umpire 1" error={errorFor(oErr, "umpire_1_id")}>
              <Combobox options={umpires.data ?? []} value={o.umpire_1_id} onChange={(v) => setO({ ...o, umpire_1_id: v })} placeholder="Choose" allLabel="Not set" />
            </Field>
            <Field label="Umpire 2" error={errorFor(oErr, "umpire_2_id")}>
              <Combobox options={(umpires.data ?? []).filter((u) => u.value !== o.umpire_1_id)} value={o.umpire_2_id} onChange={(v) => setO({ ...o, umpire_2_id: v })} placeholder="Choose" allLabel="Not set" />
            </Field>
          </div>
          <Field label="Match referee / observer" error={errorFor(oErr, "referee_id")}>
            <Combobox options={referees.data ?? []} value={o.referee_id} onChange={(v) => setO({ ...o, referee_id: v })} placeholder="Choose" allLabel="Not set" />
          </Field>
          <Field label="Scorer" error={errorFor(oErr, "scorer_id")}>
            <Combobox options={scorers.data ?? []} value={o.scorer_id} onChange={(v) => setO({ ...o, scorer_id: v })} placeholder="Choose" allLabel="Not set" />
          </Field>
          <Button
            disabled={busy !== null || JSON.stringify(o) === JSON.stringify(baseO)}
            onClick={async () => {
              setBusy("o");
              setOErr(await run(() => MatchService.SetOfficials(m.id, o), "Officials saved"));
              setBusy(null);
            }}
          >
            {busy === "o" ? <Spinner /> : <Check />} Save officials
          </Button>
        </CardContent>
      </Card>
    </div>
  );
}

// ── History ────────────────────────────────────────────────────────────

const entityLabel: Record<string, string> = {
  matches: "Match", match_squads: "Squad", innings: "Innings", batting_entries: "Batting", batting_milestones: "Batter milestone",
  bowling_entries: "Bowling", fall_of_wickets: "Fall of wicket", innings_milestones: "Team milestone", innings_overs: "Over",
};

export function History({ matchId }: { matchId: string }) {
  const list = useKeysetList(["revisions", matchId], (q) => MatchService.Revisions(matchId, q), { q: "", filters: {}, sort: "" }, 50);
  if (list.isLoading) return <LoadingBlock />;
  const fmt = (v: unknown) => (v === null || v === undefined ? "—" : typeof v === "object" ? JSON.stringify(v) : String(v));
  return (
    <Card className="py-0">
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead className="w-44">When</TableHead>
            <TableHead className="w-36">What</TableHead>
            <TableHead className="w-24">Change</TableHead>
            <TableHead>Details</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {list.items.map((r) => {
            const before = (r.before ?? {}) as Record<string, unknown>;
            const after = (r.after ?? {}) as Record<string, unknown>;
            const fields = ((r.changed_fields as unknown as string[]) ?? []).slice(0, 6);
            return (
              <TableRow key={r.id}>
                <TableCell className="tabular text-xs text-muted-foreground">{formatDateTime(r.created_at)}</TableCell>
                <TableCell>{entityLabel[r.entity_type] ?? r.entity_type}</TableCell>
                <TableCell>
                  <Badge variant="outline" className="capitalize">{r.operation}</Badge>
                </TableCell>
                <TableCell className="text-xs">
                  {r.operation === "update"
                    ? fields.map((f) => (
                        <div key={f}>
                          <span className="text-muted-foreground">{f.replaceAll("_", " ")}:</span> {fmt(before[f])} → <span className="font-medium">{fmt(after[f])}</span>
                        </div>
                      ))
                    : <span className="text-muted-foreground">{r.operation === "create" ? "Added" : "Removed"}</span>}
                </TableCell>
              </TableRow>
            );
          })}
        </TableBody>
      </Table>
      {list.items.length === 0 && <EmptyState title="No changes recorded yet" />}
      {list.hasNextPage && (
        <div className="border-t p-2 text-center">
          <Button variant="ghost" size="sm" onClick={() => list.fetchNextPage()}>
            Load older changes
          </Button>
        </div>
      )}
    </Card>
  );
}
