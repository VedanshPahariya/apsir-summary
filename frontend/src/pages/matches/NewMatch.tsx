import { useEffect, useState } from "react";
import { useNavigate } from "react-router";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Combobox } from "@/components/common/combobox";
import { errorFor, Field, FormError } from "@/components/common/field";
import { Spinner } from "@/components/common/page";
import { SimpleSelect } from "@/components/common/select";
import { MatchService, type C } from "@/lib/api";
import type { AppError } from "@/lib/apperror";
import { useAction } from "@/lib/query";
import { useMasterOptions, useTeamOptions, useTournamentOptions } from "@/lib/refdata";

const today = () => new Date().toISOString().slice(0, 10);

/** MatchHeaderForm is shared by "New match" and "Edit header". */
export function MatchHeaderForm({ value, onChange, err }: { value: C.MatchHeaderInput; onChange: (v: C.MatchHeaderInput) => void; err: AppError | null }) {
  const tournaments = useTournamentOptions();
  const teams = useTeamOptions();
  const grounds = useMasterOptions("ground");
  const f = value;
  const set = <K extends keyof C.MatchHeaderInput>(k: K, v: C.MatchHeaderInput[K]) => onChange({ ...f, [k]: v });
  const teamOpts = teams.data ?? [];
  const tossOpts = teamOpts.filter((t) => t.value === f.team_a_id || t.value === f.team_b_id);
  return (
    <div className="space-y-4">
      <FormError err={err} shown={["tournament_id", "team_a_id", "team_b_id", "match_date", "match_time", "ground_id", "overs_per_innings", "toss_winner_team_id", "toss_decision", "match_number", "zone_id"]} />
      <Field label="Tournament" error={errorFor(err, "tournament_id")} required>
        <Combobox options={tournaments.data ?? []} value={f.tournament_id} onChange={(v) => set("tournament_id", v ?? "")} placeholder="Choose tournament" invalid={!!errorFor(err, "tournament_id")} />
      </Field>
      <div className="grid grid-cols-2 gap-3">
        <Field label="Team A" error={errorFor(err, "team_a_id")} required>
          <Combobox options={teamOpts} value={f.team_a_id} onChange={(v) => set("team_a_id", v ?? "")} placeholder="Choose team" invalid={!!errorFor(err, "team_a_id")} />
        </Field>
        <Field label="Team B" error={errorFor(err, "team_b_id")} required>
          <Combobox options={teamOpts.filter((t) => t.value !== f.team_a_id)} value={f.team_b_id} onChange={(v) => set("team_b_id", v ?? "")} placeholder="Choose team" invalid={!!errorFor(err, "team_b_id")} />
        </Field>
      </div>
      <div className="grid grid-cols-3 gap-3">
        <Field label="Date" htmlFor="md" error={errorFor(err, "match_date")} required>
          <Input id="md" type="date" value={f.match_date} onChange={(e) => set("match_date", e.target.value)} />
        </Field>
        <Field label="Start time" htmlFor="mt" error={errorFor(err, "match_time")}>
          <Input id="mt" type="time" value={f.match_time ?? ""} onChange={(e) => set("match_time", e.target.value || null)} />
        </Field>
        <Field label="Overs per side" htmlFor="mo" error={errorFor(err, "overs_per_innings")} hint="Empty = unlimited">
          <Input id="mo" type="number" min={1} max={999} value={f.overs_per_innings ?? ""} onChange={(e) => set("overs_per_innings", e.target.value ? Number(e.target.value) : null)} />
        </Field>
      </div>
      <div className="grid grid-cols-2 gap-3">
        <Field label="Ground" error={errorFor(err, "ground_id")}>
          <Combobox options={grounds.data ?? []} value={f.ground_id} onChange={(v) => set("ground_id", v)} placeholder="Choose ground" allLabel="No ground" />
        </Field>
        <Field label="Match number" htmlFor="mn" error={errorFor(err, "match_number")}>
          <Input id="mn" value={f.match_number ?? ""} onChange={(e) => set("match_number", e.target.value || null)} />
        </Field>
      </div>
      <div className="grid grid-cols-2 gap-3">
        <Field label="Toss won by" error={errorFor(err, "toss_winner_team_id")}>
          <SimpleSelect options={tossOpts} value={f.toss_winner_team_id} onChange={(v) => set("toss_winner_team_id", v)} placeholder="Not recorded" noneLabel="Not recorded" disabled={!f.team_a_id || !f.team_b_id} />
        </Field>
        <Field label="Decided to" error={errorFor(err, "toss_decision")}>
          <SimpleSelect
            options={[{ value: "bat", label: "Bat" }, { value: "bowl", label: "Bowl" }]}
            value={f.toss_decision}
            onChange={(v) => set("toss_decision", v)}
            placeholder="Not recorded"
            noneLabel="Not recorded"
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
    success: "Match created. Pick the squads next.",
    onSuccess: (id) => {
      onOpenChange(false);
      nav(`/matches/${id}?tab=squads`);
    },
    onError: setErr,
  });
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-xl">
        <DialogHeader>
          <DialogTitle>New match</DialogTitle>
          <DialogDescription>This computer holds the scoring lock for matches it creates.</DialogDescription>
        </DialogHeader>
        <form onSubmit={(e) => (e.preventDefault(), setErr(null), create.mutate(f))}>
          <MatchHeaderForm value={f} onChange={setF} err={err} />
          <DialogFooter className="mt-6">
            <Button type="button" variant="ghost" onClick={() => onOpenChange(false)}>
              Cancel
            </Button>
            <Button type="submit" disabled={create.isPending}>
              {create.isPending && <Spinner />} Create match
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
