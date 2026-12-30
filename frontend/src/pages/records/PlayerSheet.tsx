import { useEffect, useState } from "react";
import { Trash2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Sheet, SheetContent, SheetDescription, SheetFooter, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import { DistrictSelect } from "@/components/common/district-select";
import { Confirm } from "@/components/common/confirm";
import { errorFor, Field, FormError } from "@/components/common/field";
import { Spinner } from "@/components/common/page";
import { SimpleSelect } from "@/components/common/select";
import { PlayerService, type C } from "@/lib/api";
import type { AppError } from "@/lib/apperror";
import { useAction, useApi } from "@/lib/query";
import { toOptions, useReference, zoneForDistrict } from "@/lib/refdata";

const empty: C.PlayerInput = {
  name: "", district_id: "", zone_id: null, player_type_id: "", batting_style_id: null, bowling_type_ids: [], age: 18, date_of_birth: null,
};

/** PlayerSheet creates or edits a player; rules are checked in Go. */
export function PlayerSheet({ id, open, onOpenChange }: { id: string | null; open: boolean; onOpenChange: (o: boolean) => void }) {
  const ref = useReference();
  const existing = useApi(["player", id], () => PlayerService.Get(id!), { enabled: !!id && open });
  const [f, setF] = useState<C.PlayerInput>(empty);
  const [err, setErr] = useState<AppError | null>(null);

  useEffect(() => {
    setErr(null);
    if (!id) return setF(empty);
    const p = existing.data;
    if (p)
      setF({
        name: p.name, district_id: p.district?.id ?? "", zone_id: p.zone?.id ?? null, player_type_id: p.player_type?.id ?? "",
        batting_style_id: p.batting_style?.id ?? null, bowling_type_ids: (p.bowling_types ?? []).map((b) => b.id), age: p.age ?? 18,
        date_of_birth: p.date_of_birth ?? null,
      });
  }, [id, existing.data, open]);

  const type = ref.data?.player_types?.find((t) => t.id === f.player_type_id);
  const needsStyle = type?.flags?.requires_batting_style === true;
  const needsBowling = type?.flags?.requires_bowling_type === true;
  const save = useAction(async (v: C.PlayerInput) => (id ? PlayerService.Update(id, v) : PlayerService.Create(v)), {
    success: id ? "Player updated" : "Player created",
    onSuccess: () => onOpenChange(false),
    onError: setErr,
  });
  const del = useAction(() => PlayerService.Delete(id!), { success: "Player deleted", onSuccess: () => onOpenChange(false) });
  const set = <K extends keyof C.PlayerInput>(k: K, v: C.PlayerInput[K]) => setF((x) => ({ ...x, [k]: v }));
  const bt = f.bowling_type_ids ?? [];
  const btOptions = toOptions(ref.data?.bowling_types);

  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SheetContent className="w-full overflow-y-auto sm:max-w-md">
        <SheetHeader>
          <SheetTitle>{id ? "Edit player" : "New player"}</SheetTitle>
          <SheetDescription>Players with the same name, district, type and age get a number, e.g. "Ravi Kumar -2", from the server.</SheetDescription>
        </SheetHeader>
        <form
          className="space-y-4 px-4"
          onSubmit={(e) => {
            e.preventDefault();
            setErr(null);
            save.mutate({ ...f, age: Number(f.age), bowling_type_ids: needsBowling ? bt.filter(Boolean) : [] });
          }}
        >
          <FormError err={err} shown={["name", "district_id", "zone_id", "player_type_id", "batting_style_id", "bowling_type_ids", "age", "date_of_birth"]} />
          <Field label="Full name" htmlFor="p-name" error={errorFor(err, "name")} required>
            <Input id="p-name" value={f.name} onChange={(e) => set("name", e.target.value)} autoFocus />
          </Field>
          <div className="grid grid-cols-2 gap-3">
            <Field label="District" error={errorFor(err, "district_id")} required>
              <DistrictSelect options={toOptions(ref.data?.districts)} value={f.district_id} onChange={(v) => setF((x) => ({ ...x, district_id: v ?? "", zone_id: zoneForDistrict(ref.data, x.district_id, v ?? "", x.zone_id) }))} invalid={!!errorFor(err, "district_id")} />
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
          <div className="grid grid-cols-2 gap-3">
            <Field label="Age" htmlFor="p-age" error={errorFor(err, "age")} required hint="5 to 80">
              <Input id="p-age" type="number" min={5} max={80} value={f.age} onChange={(e) => set("age", Number(e.target.value))} />
            </Field>
            <Field label="Date of birth" htmlFor="p-dob" error={errorFor(err, "date_of_birth")}>
              <Input id="p-dob" type="date" value={f.date_of_birth ?? ""} onChange={(e) => set("date_of_birth", e.target.value || null)} />
            </Field>
          </div>
          <SheetFooter className="flex-row justify-between px-0">
            {id ? (
              <Confirm
                trigger={
                  <Button type="button" variant="ghost" className="text-destructive">
                    <Trash2 /> Delete
                  </Button>
                }
                title="Delete this player?"
                description="Players who appear in a match cannot be deleted."
                action="Delete player"
                onConfirm={() => del.mutate(undefined)}
              />
            ) : (
              <span />
            )}
            <Button type="submit" disabled={save.isPending}>
              {save.isPending && <Spinner />} {id ? "Save changes" : "Create player"}
            </Button>
          </SheetFooter>
        </form>
      </SheetContent>
    </Sheet>
  );
}
