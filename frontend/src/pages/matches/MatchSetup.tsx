import { useEffect, useMemo, useRef, useState } from "react";
import { Check, Plus, Save } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Combobox, CreatableCombobox } from "@/components/common/combobox";
import { errorFor, Field, FormError } from "@/components/common/field";
import { EmptyState, LoadingBlock, Spinner } from "@/components/common/page";
import { SimpleSelect } from "@/components/common/select";
import { MasterService, MatchService, PlayerService, TeamService, type C, type Q } from "@/lib/api";
import { toAppError, type AppError } from "@/lib/apperror";
import { formatDateTime } from "@/lib/format";
import { useApi } from "@/lib/query";
import { displayName, mergeOptions, toOptions, useDebouncedValue, useMasterOptions, useMasterSearch, useReference } from "@/lib/refdata";
import { uuidv7 } from "@/lib/uuid";
import { useKeysetList } from "@/lib/list";
import { useMatchEdit } from "./edit";

// ── Squads ─────────────────────────────────────────────────────────────

const blankPlayer = (): C.PlayerInput => ({
  name: "", district_id: "", zone_id: null, player_type_id: "", batting_style_id: null, bowling_type_ids: [], age: 21, date_of_birth: null,
});

/** AddPlayerToSquad searches players (debounced) to add to this team's
 *  roster, or creates a new player with the required district/type/age form
 *  and adds them in the same Go transaction. A same-name player is a distinct
 *  person unless the user picks the existing one (BE §9.6). */
function AddPlayerToSquad({ team, rosterIds, onAdded }: { team: Q.Ref; rosterIds: string[]; onAdded: (playerId: string) => void }) {
  const ref = useReference();
  const [q, setQ] = useState("");
  const debouncedQ = useDebouncedValue(q, 250);
  const search = useApi(["squad-player-search", debouncedQ], () => PlayerService.List({ q: debouncedQ, filters: {}, sort: "name", cursor: "", limit: 20 }), {
    enabled: debouncedQ.trim() !== "",
  });
  const [showForm, setShowForm] = useState(false);
  const [f, setF] = useState<C.PlayerInput>(blankPlayer());
  const [err, setErr] = useState<AppError | null>(null);
  const [busy, setBusy] = useState(false);
  const intentRef = useRef<string | null>(null);
  const type = ref.data?.player_types?.find((t) => t.id === f.player_type_id);
  const needsStyle = type?.flags?.requires_batting_style === true;
  const needsBowling = type?.flags?.requires_bowling_type === true;
  const bt = f.bowling_type_ids ?? [];
  const btOptions = toOptions(ref.data?.bowling_types);
  const set = <K extends keyof C.PlayerInput>(k: K, v: C.PlayerInput[K]) => setF((x) => ({ ...x, [k]: v }));

  async function addExistingPlayer(pid: string) {
    if (busy) return;
    setErr(null);
    setBusy(true);
    try {
      await TeamService.AddPlayers(team.id, [pid]);
      onAdded(pid);
    } catch (e) {
      setErr(toAppError(e));
    } finally {
      setBusy(false);
    }
  }

  function openForm() {
    setErr(null);
    setF({ ...blankPlayer(), name: displayName(q) });
    setShowForm(true);
  }

  async function submitPlayer(e: React.FormEvent) {
    e.preventDefault();
    if (busy) return;
    setErr(null);
    setBusy(true);
    try {
      intentRef.current ??= uuidv7();
      const pid = await TeamService.CreatePlayerForTeam(team.id, intentRef.current, {
        ...f,
        age: Number(f.age),
        bowling_type_ids: needsBowling ? bt.filter(Boolean) : [],
      });
      intentRef.current = null;
      onAdded(pid);
      setQ("");
      setShowForm(false);
      setF(blankPlayer());
    } catch (err2) {
      setErr(toAppError(err2));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="mb-3 space-y-2">
      <div className="flex gap-2">
        <Input
          value={q}
          onChange={(e) => setQ(e.target.value)}
          placeholder={`Search or add a player for ${team.name}…`}
          aria-label="Search or add player"
          disabled={showForm}
        />
        {!showForm && q.trim() && (
          <Button type="button" variant="outline" size="sm" className="shrink-0" onClick={openForm}>
            <Plus /> New player
          </Button>
        )}
      </div>
      {!showForm && debouncedQ.trim() && (
        <div className="space-y-1">
          {search.isLoading && <p className="text-xs text-muted-foreground">Searching…</p>}
          {(search.data?.items ?? []).map((p) => (
            <div key={p.id} className="flex items-center justify-between gap-2 rounded-md border px-2 py-1.5 text-sm">
              <span className="min-w-0 truncate">
                <span className="font-medium">{p.display_name}</span>{" "}
                <span className="text-xs text-muted-foreground">{[p.district?.name, p.player_type?.name, p.age != null ? `${p.age}y` : ""].filter(Boolean).join(" · ")}</span>
              </span>
              {rosterIds.includes(p.id) ? (
                <Button type="button" size="sm" variant="outline" className="shrink-0" onClick={() => onAdded(p.id)}>
                  Select
                </Button>
              ) : (
                <Button type="button" size="sm" variant="outline" className="shrink-0" disabled={busy} onClick={() => void addExistingPlayer(p.id)}>
                  Add to team
                </Button>
              )}
            </div>
          ))}
          <p className="text-xs text-muted-foreground">No-one right? “New player” creates them — same-name players stay distinct by district, type and age.</p>
        </div>
      )}
      {showForm && (
        <form onSubmit={(e) => void submitPlayer(e)} className="space-y-3 rounded-md border p-3">
          <FormError err={err} shown={["name", "district_id", "zone_id", "player_type_id", "batting_style_id", "bowling_type_ids", "age", "date_of_birth"]} />
          <Field label="Full name" htmlFor={`np-${team.id}`} error={errorFor(err, "name")} required>
            <Input id={`np-${team.id}`} value={f.name} onChange={(e) => set("name", e.target.value)} autoFocus />
          </Field>
          <div className="grid grid-cols-2 gap-3">
            <Field label="District" error={errorFor(err, "district_id")} required>
              <Combobox options={toOptions(ref.data?.districts)} value={f.district_id} onChange={(v) => set("district_id", v ?? "")} placeholder="Choose district" invalid={!!errorFor(err, "district_id")} />
            </Field>
            <Field label="Zone" error={errorFor(err, "zone_id")}>
              <SimpleSelect options={toOptions(ref.data?.zones)} value={f.zone_id} onChange={(v) => set("zone_id", v)} placeholder="No zone" noneLabel="No zone" />
            </Field>
          </div>
          <div className="grid grid-cols-2 gap-3">
            <Field label="Player type" error={errorFor(err, "player_type_id")} required>
              <SimpleSelect options={toOptions(ref.data?.player_types)} value={f.player_type_id} onChange={(v) => set("player_type_id", v ?? "")} placeholder="Choose type" invalid={!!errorFor(err, "player_type_id")} />
            </Field>
            <Field label="Batting style" error={errorFor(err, "batting_style_id")} required={needsStyle}>
              <SimpleSelect options={toOptions(ref.data?.batting_styles)} value={f.batting_style_id} onChange={(v) => set("batting_style_id", v)} placeholder="Not set" noneLabel="Not set" invalid={!!errorFor(err, "batting_style_id")} />
            </Field>
          </div>
          {needsBowling && (
            <div className="grid grid-cols-2 gap-3">
              <Field label="Primary bowling type" error={errorFor(err, "bowling_type_ids")} required>
                <SimpleSelect options={btOptions} value={bt[0] ?? null} onChange={(v) => set("bowling_type_ids", [v ?? "", bt[1] ?? ""].filter(Boolean))} placeholder="Choose" />
              </Field>
              <Field label="Secondary (optional)">
                <SimpleSelect options={btOptions.filter((o) => o.value !== bt[0])} value={bt[1] ?? null} onChange={(v) => set("bowling_type_ids", [bt[0] ?? "", v ?? ""].filter(Boolean))} placeholder="None" noneLabel="None" disabled={!bt[0]} />
              </Field>
            </div>
          )}
          <Field label="Age" htmlFor={`npa-${team.id}`} error={errorFor(err, "age")} required hint="5 to 80">
            <Input id={`npa-${team.id}`} type="number" min={5} max={80} value={f.age} onChange={(e) => set("age", Number(e.target.value))} />
          </Field>
          <div className="flex gap-2">
            <Button type="submit" size="sm" disabled={busy}>
              {busy ? <Spinner /> : <Plus />} Create player &amp; add to squad
            </Button>
            <Button type="button" size="sm" variant="ghost" disabled={busy} onClick={() => setShowForm(false)}>
              Cancel
            </Button>
          </div>
        </form>
      )}
      {err && !showForm && (
        <p role="alert" className="text-xs text-destructive">
          {err.message}
        </p>
      )}
    </div>
  );
}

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
        <AddPlayerToSquad team={team} rosterIds={rows.map((r) => r.player.id)} onAdded={(pid) => setSel((s) => (s.includes(pid) ? s : [...s, pid]))} />
        {err && <p className="mb-2 text-sm text-destructive">{err.details ? Object.values(err.details).flat().join(" ") : err.message}</p>}
        {roster.isLoading ? (
          <LoadingBlock rows={4} />
        ) : rows.length === 0 ? (
          <EmptyState title="Roster is empty" hint={`Add a player above, or on the Teams page for ${team.name}.`} />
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
  const [umpireQ, setUmpireQ] = useState("");
  const [refereeQ, setRefereeQ] = useState("");
  const [scorerQ, setScorerQ] = useState("");
  const umpireSearch = useMasterSearch("umpire", umpireQ);
  const refereeSearch = useMasterSearch("referee", refereeQ);
  const scorerSearch = useMasterSearch("scorer", scorerQ);
  const umpireOptions = mergeOptions(umpireSearch.data, umpires.data);
  const refereeOptions = mergeOptions(refereeSearch.data, referees.data);
  const scorerOptions = mergeOptions(scorerSearch.data, scorers.data);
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
  async function resolveOfficial(kind: string, otherId: string | null, label: string, name: string, intentId: string) {
    const r = await MasterService.ResolveOrCreate(kind, { id: intentId, name });
    if (otherId && r.id === otherId) {
      throw { code: "LOCAL_VALIDATION", message: `${label} must be a different official.`, retryable: false, needs_connection: false } satisfies AppError;
    }
    return r;
  }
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
          <CardDescription className="text-xs">Type a name and press Enter to add a new official; an existing official with that name is reused.</CardDescription>
        </CardHeader>
        <CardContent className="space-y-3 px-4">
          <FormError err={oErr} shown={["umpire_1_id", "umpire_2_id", "referee_id", "scorer_id"]} />
          <div className="grid grid-cols-2 gap-3">
            <Field label="Umpire 1" error={errorFor(oErr, "umpire_1_id")}>
              <CreatableCombobox options={umpireOptions} value={o.umpire_1_id} onChange={(v) => setO({ ...o, umpire_1_id: v })} placeholder="Choose or type" allLabel="Not set" onSearch={setUmpireQ} createLabel="Create umpire" onCreate={(n, id) => resolveOfficial("umpire", o.umpire_2_id, "Umpire 1", n, id)} />
            </Field>
            <Field label="Umpire 2" error={errorFor(oErr, "umpire_2_id")}>
              <CreatableCombobox options={umpireOptions.filter((u) => u.value !== o.umpire_1_id)} value={o.umpire_2_id} onChange={(v) => setO({ ...o, umpire_2_id: v })} placeholder="Choose or type" allLabel="Not set" onSearch={setUmpireQ} createLabel="Create umpire" onCreate={(n, id) => resolveOfficial("umpire", o.umpire_1_id, "Umpire 2", n, id)} />
            </Field>
          </div>
          <Field label="Match referee / observer" error={errorFor(oErr, "referee_id")}>
            <CreatableCombobox options={refereeOptions} value={o.referee_id} onChange={(v) => setO({ ...o, referee_id: v })} placeholder="Choose or type" allLabel="Not set" onSearch={setRefereeQ} createLabel="Create referee" onCreate={(n, id) => resolveOfficial("referee", null, "Referee", n, id)} />
          </Field>
          <Field label="Scorer" error={errorFor(oErr, "scorer_id")}>
            <CreatableCombobox options={scorerOptions} value={o.scorer_id} onChange={(v) => setO({ ...o, scorer_id: v })} placeholder="Choose or type" allLabel="Not set" onSearch={setScorerQ} createLabel="Create scorer" onCreate={(n, id) => resolveOfficial("scorer", null, "Scorer", n, id)} />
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
