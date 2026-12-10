import { useEffect, useState } from "react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Sheet, SheetContent, SheetDescription, SheetFooter, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import { Combobox } from "@/components/common/combobox";
import { errorFor, Field, FormError } from "@/components/common/field";
import { Spinner } from "@/components/common/page";
import { SimpleSelect } from "@/components/common/select";
import { TeamService, type C } from "@/lib/api";
import type { AppError } from "@/lib/apperror";
import { useAction } from "@/lib/query";
import { toOptions, useReference } from "@/lib/refdata";

export function TeamSheet({ team, open, onOpenChange, onCreated }: {
  team: { id: string; input: C.TeamInput } | null;
  open: boolean;
  onOpenChange: (o: boolean) => void;
  onCreated?: (id: string) => void;
}) {
  const ref = useReference();
  const [f, setF] = useState<C.TeamInput>({ team_name: "", short_name: null, zone_id: null, district_id: null });
  const [err, setErr] = useState<AppError | null>(null);
  useEffect(() => {
    setErr(null);
    setF(team?.input ?? { team_name: "", short_name: null, zone_id: null, district_id: null });
  }, [team, open]);
  const save = useAction(async (v: C.TeamInput) => (team ? TeamService.Update(team.id, v).then(() => team.id) : TeamService.Create(v)), {
    success: team ? "Team updated" : "Team created",
    onSuccess: (id) => {
      onOpenChange(false);
      if (!team) onCreated?.(id);
    },
    onError: setErr,
  });
  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SheetContent className="sm:max-w-md">
        <SheetHeader>
          <SheetTitle>{team ? "Edit team" : "New team"}</SheetTitle>
          <SheetDescription>A team can have up to 20 players on its roster.</SheetDescription>
        </SheetHeader>
        <form className="space-y-4 px-4" onSubmit={(e) => (e.preventDefault(), setErr(null), save.mutate(f))}>
          <FormError err={err} shown={["team_name", "short_name", "zone_id", "district_id"]} />
          <Field label="Team name" htmlFor="t-name" error={errorFor(err, "team_name")} required>
            <Input id="t-name" autoFocus value={f.team_name} onChange={(e) => setF({ ...f, team_name: e.target.value })} />
          </Field>
          <Field label="Short name" htmlFor="t-short" error={errorFor(err, "short_name")} hint="Used on narrow tables and PDFs, up to 20 characters">
            <Input id="t-short" value={f.short_name ?? ""} onChange={(e) => setF({ ...f, short_name: e.target.value || null })} />
          </Field>
          <div className="grid grid-cols-2 gap-3">
            <Field label="Zone" error={errorFor(err, "zone_id")}>
              <SimpleSelect options={toOptions(ref.data?.zones)} value={f.zone_id} onChange={(v) => setF({ ...f, zone_id: v })} placeholder="No zone" noneLabel="No zone" />
            </Field>
            <Field label="District" error={errorFor(err, "district_id")}>
              <Combobox options={toOptions(ref.data?.districts)} value={f.district_id} onChange={(v) => setF({ ...f, district_id: v })} placeholder="No district" allLabel="No district" />
            </Field>
          </div>
          <SheetFooter className="px-0">
            <Button type="submit" disabled={save.isPending}>
              {save.isPending && <Spinner />} {team ? "Save changes" : "Create team"}
            </Button>
          </SheetFooter>
        </form>
      </SheetContent>
    </Sheet>
  );
}
