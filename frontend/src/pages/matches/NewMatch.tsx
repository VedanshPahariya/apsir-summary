import { useEffect, useRef, useState } from "react";
import { useNavigate } from "react-router";
import { Plus } from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { CreatableCombobox } from "@/components/common/combobox";
import { errorFor, Field, FormError } from "@/components/common/field";
import { Spinner } from "@/components/common/page";
import { SimpleSelect } from "@/components/common/select";
import { MasterService, MatchService, TeamService, type C } from "@/lib/api";
import { toAppError, type AppError } from "@/lib/apperror";
import { useAction } from "@/lib/query";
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

const today = () => new Date().toISOString().slice(0, 10);

export interface MissingField {
  key: keyof C.MatchHeaderInput;
  label: string;
}

/** missingHeaderFields lists every required header field without a valid
 *  value, in form order. Go validates the same rules again on commit. */
export function missingHeaderFields(f: C.MatchHeaderInput): MissingField[] {
  const miss: MissingField[] = [];
  if (!f.tournament_id) miss.push({ key: "tournament_id", label: "Tournament" });
  if (!f.team_a_id) miss.push({ key: "team_a_id", label: "Team A" });
  if (!f.team_b_id) miss.push({ key: "team_b_id", label: "Team B" });
  if (!f.match_date) miss.push({ key: "match_date", label: "Date" });
  if (f.overs_per_innings == null || f.overs_per_innings < 1 || f.overs_per_innings > 999) miss.push({ key: "overs_per_innings", label: "Overs per side" });
  if (!f.ground_id) miss.push({ key: "ground_id", label: "Ground" });
  if (!f.toss_winner_team_id) miss.push({ key: "toss_winner_team_id", label: "Toss won by" });
  if (!f.toss_decision) miss.push({ key: "toss_decision", label: "Decided to" });
  return miss;
}

/** missingError builds the LOCAL_VALIDATION error shown when an incomplete
 *  header is submitted via Enter (the button is disabled in that state). */
export function missingError(missing: MissingField[]): AppError {
  return {
    code: "LOCAL_VALIDATION",
    message: `Complete: ${missing.map((m) => m.label).join(", ")}.`,
    details: Object.fromEntries(missing.map((m) => [m.key, [`${m.label} is required.`]])),
    retryable: false,
    needs_connection: false,
  };
}

function focusById(id: string) {
  requestAnimationFrame(() => document.getElementById(id)?.focus());
}

/** MatchHeaderForm is shared by "New match summary" and "Edit header".
 *  Tournament, teams and ground are type-to-create fields: typing filters
 *  (debounced Db search), Enter/blur creates a missing record immediately,
 *  and an exact normalized name reuses the existing record. */
export function MatchHeaderForm({ value, onChange, err }: { value: C.MatchHeaderInput; onChange: (v: C.MatchHeaderInput) => void; err: AppError | null }) {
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

  // New-tournament extras: shown while a typed tournament name is unresolved.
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
    return MasterService.ResolveOrCreateTournament({
      id: intentId,
      name,
      season: null,
      competition_category_id: newCategory,
      zone_id: newZone,
      start_date: null,
      end_date: null,
    });
  }

  /** Creates the pending tournament with explicit category/zone values (the
   *  auto-create-on-selection path passes fresh values, not stale state).
   *  On success focus moves to Team A; on error the extras stay for fixing. */
  async function createTournamentIntent(name: string, categoryId: string, zoneId: string | null) {
    if (creatingTournamentRef.current) return;
    const key = normalizeExactName(name);
    if (tournamentIntentRef.current?.key !== key) tournamentIntentRef.current = { key, id: uuidv7() };
    creatingTournamentRef.current = true;
    setCreatingTournament(true);
    setTournamentErr(null);
    try {
      const r = await MasterService.ResolveOrCreateTournament({
        id: tournamentIntentRef.current.id,
        name,
        season: null,
        competition_category_id: categoryId,
        zone_id: zoneId,
        start_date: null,
        end_date: null,
      });
      if (r.created) toast.success(`Created “${name}”`);
      set("tournament_id", r.id);
      setPendingTournament(null);
      focusById("team-a");
    } catch (e) {
      setTournamentErr(toAppError(e).message);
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
    if (item?.flags?.requires_zone === true) {
      focusById("tt-zone");
    } else {
      // Last required field chosen: create straight away.
      void createTournamentIntent(pendingTournament, categoryId, null);
    }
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
    <div className="space-y-4">
      <FormError err={err} shown={["tournament_id", "team_a_id", "team_b_id", "match_date", "match_time", "ground_id", "overs_per_innings", "toss_winner_team_id", "toss_decision", "match_number", "zone_id"]} />
      <Field label="Tournament" error={errorFor(err, "tournament_id")} required hint={pendingTournament ? "New tournament — press Enter, then pick a category to create it." : undefined}>
        <CreatableCombobox
          options={tournamentOptions}
          value={f.tournament_id}
          onChange={(v) => set("tournament_id", v ?? "")}
          placeholder="Choose or type a tournament"
          invalid={!!errorFor(err, "tournament_id")}
          onSearch={setTournamentQ}
          onPendingText={setPendingTournament}
          onEnterWhilePending={() => focusById("tt-category")}
          canCreate={canCreateTournament}
          createLabel="Create tournament"
          onCreate={resolveTournament}
        />
      </Field>
      {pendingTournament && (
        <div className="grid grid-cols-2 gap-3 rounded-md border p-3">
          <Field label="Category for the new tournament" required>
            <SimpleSelect id="tt-category" options={toOptions(ref.data?.competition_categories)} value={newCategory} onChange={onNewCategoryChange} placeholder="Choose category" disabled={creatingTournament} />
          </Field>
          {zoneRequired && (
            <Field label="Zone" required>
              <SimpleSelect id="tt-zone" options={toOptions(ref.data?.zones)} value={newZone} onChange={onNewZoneChange} placeholder="Choose zone" disabled={creatingTournament} />
            </Field>
          )}
          <div className="col-span-full flex flex-wrap items-center gap-2">
            <Button type="button" size="sm" onClick={() => void createTournamentIntent(pendingTournament, newCategory, newZone)} disabled={!canCreateTournament || creatingTournament}>
              {creatingTournament ? <Spinner /> : <Plus />} Create “{pendingTournament}”
            </Button>
            <span className="text-xs text-muted-foreground">Picking the category (and zone, if needed) creates the tournament straight away; the match itself is created when you submit.</span>
          </div>
          {tournamentErr && (
            <p role="alert" className="col-span-full text-xs text-destructive">
              {tournamentErr}
            </p>
          )}
        </div>
      )}
      <div className="grid grid-cols-2 gap-3">
        <Field label="Team A" error={errorFor(err, "team_a_id")} required>
          <CreatableCombobox
            id="team-a"
            options={teamOptionsAll}
            value={f.team_a_id}
            onChange={(v) => set("team_a_id", v ?? "")}
            placeholder="Choose or type a team"
            invalid={!!errorFor(err, "team_a_id")}
            onSearch={setTeamQ}
            createLabel="Create team"
            onCreate={(name, intentId) => resolveTeam(name, intentId, f.team_b_id, "Team A")}
          />
        </Field>
        <Field label="Team B" error={errorFor(err, "team_b_id")} required>
          <CreatableCombobox
            options={teamOptionsAll.filter((t) => t.value !== f.team_a_id)}
            value={f.team_b_id}
            onChange={(v) => set("team_b_id", v ?? "")}
            placeholder="Choose or type a team"
            invalid={!!errorFor(err, "team_b_id")}
            onSearch={setTeamQ}
            createLabel="Create team"
            onCreate={(name, intentId) => resolveTeam(name, intentId, f.team_a_id, "Team B")}
          />
        </Field>
      </div>
      <div className="grid grid-cols-3 gap-3">
        <Field label="Date" htmlFor="md" error={errorFor(err, "match_date")} required>
          <Input id="md" type="date" value={f.match_date} onChange={(e) => set("match_date", e.target.value)} />
        </Field>
        <Field label="Start time" htmlFor="mt" error={errorFor(err, "match_time")}>
          <Input id="mt" type="time" value={f.match_time ?? ""} onChange={(e) => set("match_time", e.target.value || null)} />
        </Field>
        <Field label="Overs per side" htmlFor="mo" error={errorFor(err, "overs_per_innings")} required hint="1 to 999">
          <Input id="mo" type="number" min={1} max={999} value={f.overs_per_innings ?? ""} aria-invalid={f.overs_per_innings == null || f.overs_per_innings < 1 || f.overs_per_innings > 999 || undefined} onChange={(e) => set("overs_per_innings", e.target.value ? Number(e.target.value) : null)} />
        </Field>
      </div>
      <div className="grid grid-cols-2 gap-3">
        <Field label="Ground" error={errorFor(err, "ground_id")} required>
          <CreatableCombobox
            options={groundOptions}
            value={f.ground_id}
            onChange={(v) => set("ground_id", v)}
            placeholder="Choose or type a ground"
            allLabel="Clear ground"
            onSearch={setGroundQ}
            createLabel="Create ground"
            onCreate={(name, intentId) => MasterService.ResolveOrCreate("ground", { id: intentId, name })}
          />
        </Field>
        <Field label="Match number" htmlFor="mn" error={errorFor(err, "match_number")}>
          <Input id="mn" value={f.match_number ?? ""} onChange={(e) => set("match_number", e.target.value || null)} />
        </Field>
      </div>
      <div className="grid grid-cols-2 gap-3">
        <Field label="Toss won by" error={errorFor(err, "toss_winner_team_id")} required>
          <SimpleSelect options={tossOpts} value={f.toss_winner_team_id} onChange={(v) => set("toss_winner_team_id", v)} placeholder="Choose toss winner" disabled={!f.team_a_id || !f.team_b_id} />
        </Field>
        <Field label="Decided to" error={errorFor(err, "toss_decision")} required>
          <SimpleSelect
            options={[{ value: "bat", label: "Bat" }, { value: "bowl", label: "Bowl" }]}
            value={f.toss_decision}
            onChange={(v) => set("toss_decision", v)}
            placeholder="Choose"
          />
        </Field>
      </div>
    </div>
  );
}

export const blankHeader = (): C.MatchHeaderInput => ({
  tournament_id: "", zone_id: null, match_number: null, team_a_id: "", team_b_id: "", overs_per_innings: 20,
  toss_winner_team_id: null, toss_decision: null, match_date: today(), match_time: null, ground_id: null,
});

export function NewMatchDialog({ open, onOpenChange }: { open: boolean; onOpenChange: (o: boolean) => void }) {
  const nav = useNavigate();
  const [f, setF] = useState<C.MatchHeaderInput>(blankHeader());
  const [err, setErr] = useState<AppError | null>(null);
  useEffect(() => {
    if (open) {
      setF(blankHeader());
      setErr(null);
    }
  }, [open]);
  const create = useAction((v: C.MatchHeaderInput) => MatchService.Create(v), {
    success: "Match summary created. Pick the squads next.",
    onSuccess: (id) => {
      onOpenChange(false);
      nav(`/matches/${id}?tab=squads`);
    },
    onError: setErr,
  });
  const missing = missingHeaderFields(f);
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="flex max-h-[calc(100dvh-2rem)] flex-col overflow-hidden sm:max-w-xl">
        <DialogHeader>
          <DialogTitle>New match summary</DialogTitle>
          <DialogDescription>Type a tournament, team or ground name and press Enter to add it if it is new. This computer holds the scoring lock for matches it creates.</DialogDescription>
        </DialogHeader>
        <form
          className="flex min-h-0 flex-1 flex-col"
          onSubmit={(e) => {
            e.preventDefault();
            if (missing.length > 0) {
              setErr(missingError(missing));
              return;
            }
            setErr(null);
            create.mutate(f);
          }}
        >
          <div className="min-h-0 flex-1 overflow-y-auto pr-1">
            <MatchHeaderForm value={f} onChange={setF} err={err} />
          </div>
          {missing.length > 0 && <p className="shrink-0 pt-3 text-right text-xs text-muted-foreground">Complete: {missing.map((m) => m.label).join(", ")}</p>}
          <DialogFooter className="mt-4">
            <Button type="button" variant="ghost" onClick={() => onOpenChange(false)}>
              Cancel
            </Button>
            <Button type="submit" disabled={create.isPending || missing.length > 0}>
              {create.isPending && <Spinner />} Create match summary
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
