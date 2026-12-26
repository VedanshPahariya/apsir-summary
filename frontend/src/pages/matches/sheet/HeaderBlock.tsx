import { useEffect, useRef, useState } from "react";
import { Plus } from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { CreatableCombobox } from "@/components/common/combobox";
import { errorFor } from "@/components/common/field";
import { Spinner } from "@/components/common/page";
import { SimpleSelect } from "@/components/common/select";
import { MasterService, TeamService, type C } from "@/lib/api";
import { toAppError, type AppError } from "@/lib/apperror";
import {
  mergeOptions,
  normalizeExactName,
  toOptions,
  useMasterOptions,
  useMasterSearch,
  useReference,
  useTeamOptions,
  useTeamSearch,
  useTournamentOptions,
  useTournamentSearch,
} from "@/lib/refdata";
import { uuidv7 } from "@/lib/uuid";
import { LineField, LineInput, lineControl } from "./ui";

export interface MissingField {
  key: keyof C.MatchHeaderInput;
  label: string;
}

/** missingHeaderFields lists every required header field without a valid
 *  value, in sheet order. Go validates the same rules again on save. */
export function missingHeaderFields(f: C.MatchHeaderInput): MissingField[] {
  const miss: MissingField[] = [];
  if (!f.tournament_id) miss.push({ key: "tournament_id", label: "Tournament" });
  if (!f.team_a_id) miss.push({ key: "team_a_id", label: "Team A" });
  if (!f.team_b_id) miss.push({ key: "team_b_id", label: "Team B" });
  if (f.overs_per_innings == null || f.overs_per_innings < 1 || f.overs_per_innings > 999) miss.push({ key: "overs_per_innings", label: "Overs match" });
  if (!f.toss_winner_team_id) miss.push({ key: "toss_winner_team_id", label: "Toss won by" });
  if (!f.toss_decision) miss.push({ key: "toss_decision", label: "Decided to" });
  if (!f.match_date) miss.push({ key: "match_date", label: "Date" });
  if (!f.ground_id) miss.push({ key: "ground_id", label: "Ground" });
  return miss;
}

/** missingError is the LOCAL_VALIDATION error for an incomplete header. */
export function missingError(missing: MissingField[]): AppError {
  return {
    code: "LOCAL_VALIDATION",
    message: `Fill in the match details first: ${missing.map((m) => m.label).join(", ")}.`,
    details: Object.fromEntries(missing.map((m) => [m.key, [`${m.label} is required.`]])),
    retryable: false,
    needs_connection: false,
  };
}

function focusById(id: string) {
  requestAnimationFrame(() => document.getElementById(id)?.focus());
}

/**
 * HeaderBlock is the top of the paper card: tournament, the two teams,
 * overs, toss, date, time and ground. Tournament, teams and ground are
 * type-to-create: Enter on a new name creates it (an exact match is reused).
 * A new tournament also needs its category (and zone when required).
 */
export function HeaderBlock({ value, onChange, err, locked, teamsLocked }: {
  value: C.MatchHeaderInput;
  onChange: (v: C.MatchHeaderInput) => void;
  err: AppError | null;
  locked?: boolean;
  /** Teams cannot change once innings exist. */
  teamsLocked?: boolean;
}) {
  const ref = useReference();
  const tournaments = useTournamentOptions();
  const teams = useTeamOptions();
  const grounds = useMasterOptions("ground");
  const [tournamentQ, setTournamentQ] = useState("");
  const [teamQ, setTeamQ] = useState("");
  const [groundQ, setGroundQ] = useState("");
  const tournamentSearch = useTournamentSearch(tournamentQ);
  const teamSearch = useTeamSearch(teamQ);
  const groundSearch = useMasterSearch("ground", groundQ);

  const f = value;
  const set = <K extends keyof C.MatchHeaderInput>(k: K, v: C.MatchHeaderInput[K]) => onChange({ ...f, [k]: v });
  const tournamentOptions = mergeOptions(tournamentSearch.data, tournaments.data);
  const teamOptionsAll = mergeOptions(teamSearch.data, teams.data);
  const groundOptions = mergeOptions(groundSearch.data, grounds.data);
  const tossOpts = teamOptionsAll.filter((t) => t.value === f.team_a_id || t.value === f.team_b_id);
  const e = (k: keyof C.MatchHeaderInput) => errorFor(err, k);

  // A typed tournament name that does not exist yet needs a category first.
  const [pendingTournament, setPendingTournament] = useState<string | null>(null);
  const [newCategory, setNewCategory] = useState("");
  const [newZone, setNewZone] = useState<string | null>(null);
  const [tournamentErr, setTournamentErr] = useState<string | null>(null);
  const tournamentIntentRef = useRef<{ key: string; id: string } | null>(null);
  useEffect(() => {
    setNewCategory("");
    setNewZone(null);
    setTournamentErr(null);
    tournamentIntentRef.current = null;
  }, [pendingTournament]);
  const newCategoryItem = ref.data?.competition_categories?.find((c) => c.id === newCategory);
  const zoneRequired = newCategoryItem?.flags?.requires_zone === true;
  const canCreateTournament = !!newCategory && (!zoneRequired || !!newZone);
  const [creatingTournament, setCreatingTournament] = useState(false);
  const creatingTournamentRef = useRef(false);

  async function resolveTournament(name: string, intentId: string) {
    if (!newCategory || (zoneRequired && !newZone)) return null;
    return MasterService.ResolveOrCreateTournament({ id: intentId, name, season: null, competition_category_id: newCategory, zone_id: newZone, start_date: null, end_date: null });
  }

  async function createTournamentIntent(name: string, categoryId: string, zoneId: string | null) {
    if (creatingTournamentRef.current) return;
    const key = normalizeExactName(name);
    if (tournamentIntentRef.current?.key !== key) tournamentIntentRef.current = { key, id: uuidv7() };
    creatingTournamentRef.current = true;
    setCreatingTournament(true);
    setTournamentErr(null);
    try {
      const r = await MasterService.ResolveOrCreateTournament({
        id: tournamentIntentRef.current.id, name, season: null, competition_category_id: categoryId, zone_id: zoneId, start_date: null, end_date: null,
      });
      if (r.created) toast.success(`Added tournament “${name}”`);
      set("tournament_id", r.id);
      setPendingTournament(null);
      focusById("team-a");
    } catch (e2) {
      setTournamentErr(toAppError(e2).message);
    } finally {
      creatingTournamentRef.current = false;
      setCreatingTournament(false);
    }
  }

  function onNewCategoryChange(v: string | null) {
    const categoryId = v ?? "";
    setNewCategory(categoryId);
    setTournamentErr(null);
    if (!pendingTournament || !categoryId || creatingTournamentRef.current) return;
    const item = ref.data?.competition_categories?.find((c) => c.id === categoryId);
    if (item?.flags?.requires_zone === true) focusById("tt-zone");
    else void createTournamentIntent(pendingTournament, categoryId, null);
  }

  function onNewZoneChange(v: string | null) {
    setNewZone(v);
    setTournamentErr(null);
    if (!v || !pendingTournament || !newCategory || creatingTournamentRef.current) return;
    void createTournamentIntent(pendingTournament, newCategory, v);
  }

  async function resolveTeam(name: string, intentId: string, otherTeamId: string, label: string) {
    const r = await TeamService.ResolveOrCreate({ id: intentId, team_name: name, short_name: null, zone_id: null, district_id: null });
    if (otherTeamId && r.id === otherTeamId) {
      throw { code: "LOCAL_VALIDATION", message: `${label} must be different from the other team.`, retryable: false, needs_connection: false } satisfies AppError;
    }
    return r;
  }

  return (
    <div className="@container space-y-3 px-4 py-3">
      <div className="grid gap-x-6 gap-y-3 @[50rem]:[grid-template-columns:minmax(0,1.15fr)_minmax(0,1.6fr)_9rem]">
        <LineField label="Tournament" error={e("tournament_id")} required>
          <CreatableCombobox
            className={lineControl}
            options={tournamentOptions}
            value={f.tournament_id}
            onChange={(v) => set("tournament_id", v ?? "")}
            placeholder="Choose or type"
            invalid={!!e("tournament_id")}
            disabled={locked}
            onSearch={setTournamentQ}
            onPendingText={setPendingTournament}
            onEnterWhilePending={() => focusById("tt-category")}
            canCreate={canCreateTournament}
            createLabel="Add tournament"
            onCreate={resolveTournament}
          />
        </LineField>
        <LineField label="Match" error={e("team_a_id") ?? e("team_b_id")} required>
          <div className="grid grid-cols-[minmax(0,1fr)_auto_minmax(0,1fr)] items-end gap-2">
            <CreatableCombobox
              id="team-a"
              className={lineControl}
              options={teamOptionsAll}
              value={f.team_a_id}
              onChange={(v) => set("team_a_id", v ?? "")}
              placeholder="Team A"
              invalid={!!e("team_a_id")}
              disabled={locked || teamsLocked}
              onSearch={setTeamQ}
              createLabel="Add team"
              onCreate={(name, intentId) => resolveTeam(name, intentId, f.team_b_id, "Team A")}
            />
            <span className="pb-1.5 font-display text-sm font-semibold text-muted-foreground">vs</span>
            <CreatableCombobox
              className={lineControl}
              options={teamOptionsAll.filter((t) => t.value !== f.team_a_id)}
              value={f.team_b_id}
              onChange={(v) => set("team_b_id", v ?? "")}
              placeholder="Team B"
              invalid={!!e("team_b_id")}
              disabled={locked || teamsLocked}
              onSearch={setTeamQ}
              createLabel="Add team"
              onCreate={(name, intentId) => resolveTeam(name, intentId, f.team_a_id, "Team B")}
            />
          </div>
        </LineField>
        <LineField label="Overs match" htmlFor="h-overs" error={e("overs_per_innings")} required>
          <LineInput
            id="h-overs"
            inputMode="numeric"
            className="text-right tabular"
            disabled={locked}
            value={f.overs_per_innings ?? ""}
            aria-invalid={!!e("overs_per_innings") || undefined}
            onChange={(ev) => set("overs_per_innings", ev.target.value ? Number(ev.target.value.replace(/\D/g, "")) : null)}
          />
        </LineField>
      </div>

      {pendingTournament && (
        <div className="flex flex-wrap items-end gap-3 rounded-md border border-dashed border-ring/60 bg-primary/5 p-3">
          <p className="w-full text-sm">
            “{pendingTournament}” is a new tournament. Choose its category{zoneRequired ? " and zone" : ""} to add it.
          </p>
          <div className="w-56">
            <SimpleSelect id="tt-category" options={toOptions(ref.data?.competition_categories)} value={newCategory} onChange={onNewCategoryChange} placeholder="Category" disabled={creatingTournament} />
          </div>
          {zoneRequired && (
            <div className="w-48">
              <SimpleSelect id="tt-zone" options={toOptions(ref.data?.zones)} value={newZone} onChange={onNewZoneChange} placeholder="Zone" disabled={creatingTournament} />
            </div>
          )}
          <Button type="button" size="sm" onClick={() => void createTournamentIntent(pendingTournament, newCategory, newZone)} disabled={!canCreateTournament || creatingTournament}>
            {creatingTournament ? <Spinner /> : <Plus />} Add tournament
          </Button>
          {tournamentErr && (
            <p role="alert" className="w-full text-sm text-destructive">
              {tournamentErr}
            </p>
          )}
        </div>
      )}

      <div className="grid grid-cols-2 gap-x-6 gap-y-3 @[50rem]:grid-cols-3 @[88rem]:[grid-template-columns:minmax(0,1.1fr)_minmax(0,0.8fr)_minmax(0,0.9fr)_minmax(0,0.6fr)_minmax(0,1.4fr)_minmax(0,0.6fr)]">
        <LineField label="Toss won by" error={e("toss_winner_team_id")} required>
          <SimpleSelect className={lineControl} options={tossOpts} value={f.toss_winner_team_id} onChange={(v) => set("toss_winner_team_id", v)} placeholder="Team" disabled={locked || !f.team_a_id || !f.team_b_id} invalid={!!e("toss_winner_team_id")} />
        </LineField>
        <LineField label="Decided to" error={e("toss_decision")} required>
          <SimpleSelect className={lineControl} options={[{ value: "bat", label: "Bat" }, { value: "bowl", label: "Bowl" }]} value={f.toss_decision} onChange={(v) => set("toss_decision", v)} placeholder="Choose" disabled={locked} invalid={!!e("toss_decision")} />
        </LineField>
        <LineField label="On date" htmlFor="h-date" error={e("match_date")} required>
          <LineInput id="h-date" type="date" value={f.match_date} disabled={locked} aria-invalid={!!e("match_date") || undefined} onChange={(ev) => set("match_date", ev.target.value)} />
        </LineField>
        <LineField label="at" htmlFor="h-time" error={e("match_time")}>
          <LineInput id="h-time" type="time" value={f.match_time ?? ""} disabled={locked} onChange={(ev) => set("match_time", ev.target.value || null)} />
        </LineField>
        <LineField label="Ground" error={e("ground_id")} required>
          <CreatableCombobox
            className={lineControl}
            options={groundOptions}
            value={f.ground_id}
            onChange={(v) => set("ground_id", v)}
            placeholder="Choose or type"
            disabled={locked}
            invalid={!!e("ground_id")}
            onSearch={setGroundQ}
            createLabel="Add ground"
            onCreate={(name, intentId) => MasterService.ResolveOrCreate("ground", { id: intentId, name })}
          />
        </LineField>
        <LineField label="Match no." htmlFor="h-no" error={e("match_number")}>
          <LineInput id="h-no" value={f.match_number ?? ""} disabled={locked} onChange={(ev) => set("match_number", ev.target.value || null)} />
        </LineField>
      </div>
    </div>
  );
}
