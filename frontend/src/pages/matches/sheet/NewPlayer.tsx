import { createContext, useCallback, useContext, useEffect, useRef, useState, type FormEvent, type ReactNode } from "react";
import { UserPlus } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { DistrictSelect } from "@/components/common/district-select";
import { errorFor, Field, FormError } from "@/components/common/field";
import { Spinner } from "@/components/common/page";
import { SimpleSelect } from "@/components/common/select";
import { TeamService, type C } from "@/lib/api";
import { toAppError, type AppError } from "@/lib/apperror";
import { displayName, toOptions, useReference, zoneForDistrict } from "@/lib/refdata";
import { uuidv7 } from "@/lib/uuid";
import type { PickedPlayer } from "./draft";

type Open = (teamId: string, name: string) => Promise<PickedPlayer | null>;

const Ctx = createContext<Open>(async () => null);

/** useNewPlayer opens the new-player pop-up and resolves with the created
 *  player, or null when the scorer cancels. */
export const useNewPlayer = () => useContext(Ctx);

interface Req {
  teamId: string;
  name: string;
  resolve: (p: PickedPlayer | null) => void;
}

const blank = (name: string): C.PlayerInput => ({
  name, district_id: "", zone_id: null, player_type_id: "", batting_style_id: null, bowling_type_ids: [], age: 0, date_of_birth: null,
});

/**
 * NewPlayerProvider holds the one pop-up the scoresheet uses to add a
 * player typed into a cell. It asks only what Go requires (district, player
 * type, age, and a batting style or bowling type when the type needs one),
 * fills the district and zone from the team, and creates the player on the
 * team's roster in one Go transaction.
 */
export function NewPlayerProvider({ children }: { children: ReactNode }) {
  const [req, setReq] = useState<Req | null>(null);
  const open = useCallback<Open>((teamId, name) => new Promise((resolve) => setReq({ teamId, name: displayName(name), resolve })), []);
  const close = (p: PickedPlayer | null) => {
    req?.resolve(p);
    setReq(null);
  };
  return (
    <Ctx.Provider value={open}>
      {children}
      <NewPlayerDialog req={req} onDone={close} />
    </Ctx.Provider>
  );
}

function NewPlayerDialog({ req, onDone }: { req: Req | null; onDone: (p: PickedPlayer | null) => void }) {
  const ref = useReference();
  const [f, setF] = useState<C.PlayerInput>(blank(""));
  const [teamName, setTeamName] = useState("");
  const [err, setErr] = useState<AppError | null>(null);
  const [busy, setBusy] = useState(false);
  const intent = useRef<string | null>(null);
  const set = <K extends keyof C.PlayerInput>(k: K, v: C.PlayerInput[K]) => setF((x) => ({ ...x, [k]: v }));

  useEffect(() => {
    if (!req) return;
    intent.current = null;
    setErr(null);
    setF(blank(req.name));
    setTeamName("");
    TeamService.Get(req.teamId)
      .then((t) => {
        if (!t) return;
        setTeamName(t.team_name);
        setF((x) => ({ ...x, district_id: x.district_id || t.district?.id || "", zone_id: x.zone_id ?? t.zone?.id ?? null }));
      })
      .catch(() => {});
  }, [req]);

  // A team can still point at a district or zone that is no longer offered
  // (a retired placeholder, say): leave the field for the scorer to choose.
  useEffect(() => {
    const d = ref.data;
    if (!d) return;
    setF((x) => {
      const badDistrict = !!x.district_id && !d.districts?.some((o) => o.id === x.district_id);
      const badZone = !!x.zone_id && !d.zones?.some((o) => o.id === x.zone_id);
      return badDistrict || badZone ? { ...x, district_id: badDistrict ? "" : x.district_id, zone_id: badZone ? null : x.zone_id } : x;
    });
  }, [ref.data, f.district_id, f.zone_id]);

  const type = ref.data?.player_types?.find((t) => t.id === f.player_type_id);
  const needsStyle = type?.flags?.requires_batting_style === true;
  const needsBowling = type?.flags?.requires_bowling_type === true;
  const bt = f.bowling_type_ids ?? [];
  const btOptions = toOptions(ref.data?.bowling_types);

  async function submit(e: FormEvent) {
    e.preventDefault();
    if (!req || busy) return;
    setBusy(true);
    setErr(null);
    try {
      intent.current ??= uuidv7();
      const name = displayName(f.name);
      const id = await TeamService.CreatePlayerForTeam(req.teamId, intent.current, { ...f, name, age: Number(f.age), bowling_type_ids: needsBowling ? bt.filter(Boolean) : [] });
      onDone({ id, name });
    } catch (e2) {
      setErr(toAppError(e2));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Dialog open={!!req} onOpenChange={(o) => !o && !busy && onDone(null)}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>New player{teamName ? ` for ${teamName}` : ""}</DialogTitle>
          <DialogDescription>They join the team and this match. You can add more details later on the Players page.</DialogDescription>
        </DialogHeader>
        <form id="new-player" onSubmit={(e) => void submit(e)} className="space-y-3">
          <FormError err={err} shown={["name", "district_id", "zone_id", "player_type_id", "batting_style_id", "bowling_type_ids", "age", "date_of_birth"]} />
          <Field label="Full name" htmlFor="np-name" error={errorFor(err, "name")} required>
            <Input id="np-name" value={f.name} onChange={(e) => set("name", e.target.value)} />
          </Field>
          <div className="grid grid-cols-[1fr_6rem] gap-3">
            <Field label="Player type" error={errorFor(err, "player_type_id")} required>
              <SimpleSelect
                id="np-type"
                options={toOptions(ref.data?.player_types)}
                value={f.player_type_id}
                onChange={(v) => set("player_type_id", v ?? "")}
                placeholder="Choose type"
                invalid={!!errorFor(err, "player_type_id")}
              />
            </Field>
            <Field label="Age" htmlFor="np-age" error={errorFor(err, "age")} required>
              <Input id="np-age" type="number" min={5} max={80} value={f.age || ""} onChange={(e) => set("age", Number(e.target.value))} autoFocus />
            </Field>
          </div>
          {(needsStyle || needsBowling) && (
            <div className="grid grid-cols-2 gap-3">
              {needsStyle && (
                <Field label="Batting style" error={errorFor(err, "batting_style_id")} required>
                  <SimpleSelect options={toOptions(ref.data?.batting_styles)} value={f.batting_style_id} onChange={(v) => set("batting_style_id", v)} placeholder="Choose" />
                </Field>
              )}
              {needsBowling && (
                <Field label="Bowling type" error={errorFor(err, "bowling_type_ids")} required>
                  <SimpleSelect options={btOptions} value={bt[0] ?? null} onChange={(v) => set("bowling_type_ids", [v ?? ""].filter(Boolean))} placeholder="Choose" />
                </Field>
              )}
            </div>
          )}
          <div className="grid grid-cols-2 gap-3">
            <Field label="District" error={errorFor(err, "district_id")} required hint={teamName ? `Filled in from ${teamName} where known` : undefined}>
              <DistrictSelect options={toOptions(ref.data?.districts)} value={f.district_id} onChange={(v) => setF((x) => ({ ...x, district_id: v ?? "", zone_id: zoneForDistrict(ref.data, x.district_id, v ?? "", x.zone_id) }))} invalid={!!errorFor(err, "district_id")} />
            </Field>
            <Field label="Zone" error={errorFor(err, "zone_id")}>
              <SimpleSelect options={toOptions(ref.data?.zones)} value={f.zone_id} onChange={(v) => set("zone_id", v)} placeholder="No zone" noneLabel="No zone" />
            </Field>
          </div>
        </form>
        <DialogFooter>
          <Button type="button" variant="ghost" disabled={busy} onClick={() => onDone(null)}>
            Cancel
          </Button>
          <Button type="submit" form="new-player" disabled={busy}>
            {busy ? <Spinner /> : <UserPlus />} Add player
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
