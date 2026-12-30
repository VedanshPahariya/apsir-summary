import { createContext, useCallback, useContext, useRef, useState, type ReactNode } from "react";
import { TriangleAlert } from "lucide-react";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog";
import { TeamService, type Q } from "@/lib/api";
import { type PickedPlayer, teamConflict } from "./draft";

/** "ok": name the player; "substitute": write their name as a substitute
 *  fielder; "cancel": leave the cell as it was. */
export type TeamAnswer = "ok" | "substitute" | "cancel";

type Check = (teamId: string, player: PickedPlayer, canSubstitute: boolean) => Promise<TeamAnswer>;

const Ctx = createContext<Check>(async () => "ok");

/** useTeamCheck asks before a player of one side is named for the other. */
export const useTeamCheck = () => useContext(Ctx);

interface Req {
  kind: "both-rosters" | "other-roster" | "other-side";
  player: string;
  own: string;
  other: string;
  canSubstitute: boolean;
  resolve: (a: TeamAnswer) => void;
}

/**
 * TeamCheckProvider guards every player cell on the sheet. A player who
 * belongs to the opponents, or already plays for them in this match, cannot be
 * named for this side; they can only field as a named substitute. A player on
 * both team lists needs a clear yes.
 */
export function TeamCheckProvider({ teams, named, squads, children }: {
  teams: { id: string; name: string }[];
  named: Map<string, PickedPlayer[]>;
  squads: Q.SquadView[];
  children: ReactNode;
}) {
  const [req, setReq] = useState<Req | null>(null);
  const latest = useRef({ teams, named, squads });
  latest.current = { teams, named, squads };

  const check = useCallback<Check>(async (teamId, player, canSubstitute) => {
    const other = latest.current.teams.find((t) => t.id !== teamId);
    if (!teamId || !other) return "ok";
    // A failed lookup is no reason to block entry; Go still checks on save.
    const [roster, ownRoster] = await Promise.all([other.id, teamId].map((id) => TeamService.Roster(id).catch(() => null)));
    const now = latest.current;
    const inMatch = (id: string) => [
      ...(now.named.get(id) ?? []).map((p) => p.id),
      ...(now.squads.find((s) => s.team.id === id)?.players ?? []).map((p) => p.player.id),
    ];
    const kind = teamConflict(player.id, { own: inMatch(teamId), other: inMatch(other.id), ownRoster: (ownRoster ?? []).map((r) => r.player.id), otherRoster: (roster ?? []).map((r) => r.player.id) });
    if (kind === "none") return "ok";
    const own = now.teams.find((t) => t.id === teamId)?.name || "this team";
    return new Promise((resolve) => setReq({ kind, player: player.name, own, other: other.name || "the other team", canSubstitute, resolve }));
  }, []);

  const answer = (a: TeamAnswer) => {
    req?.resolve(a);
    setReq(null);
  };
  const blocked = req?.kind !== "both-rosters";

  return (
    <Ctx.Provider value={check}>
      {children}
      <AlertDialog open={!!req} onOpenChange={(o) => !o && answer("cancel")}>
        {req && (
          <AlertDialogContent>
            <AlertDialogHeader>
              <AlertDialogTitle className="flex items-center gap-2 text-destructive">
                <TriangleAlert className="size-5 shrink-0" aria-hidden />
                {req.kind === "other-side" ? `${req.player} is playing for ${req.other}` : blocked ? `${req.player} belongs to ${req.other}` : `${req.player} is on both team lists`}
              </AlertDialogTitle>
              <AlertDialogDescription>
                {!blocked
                  ? `${req.own} and ${req.other} both list this player. Are they playing for ${req.own} in this match?`
                  : req.kind === "other-roster"
                    ? `A ${req.other} player cannot play for ${req.own}. Choose another player${req.canSubstitute ? ", or enter them as a substitute fielder" : ""}. If they have moved to ${req.own}, update both team lists on the Teams page first.`
                  : req.canSubstitute
                    ? `They are already in this match for ${req.other}, so they cannot also play for ${req.own}. If they fielded for ${req.own}, enter them as a substitute fielder.`
                    : `They are already in this match for ${req.other}, so they cannot also play for ${req.own}. Choose another player. If ${req.other} is the mistake, correct it there first.`}
              </AlertDialogDescription>
            </AlertDialogHeader>
            <AlertDialogFooter>
              <AlertDialogCancel>{blocked && !req.canSubstitute ? "Choose another player" : "Cancel"}</AlertDialogCancel>
              {!blocked && (
                <AlertDialogAction variant="destructive" onClick={() => answer("ok")}>
                  Yes, playing for {req.own}
                </AlertDialogAction>
              )}
              {blocked && req.canSubstitute && <AlertDialogAction onClick={() => answer("substitute")}>Enter as substitute</AlertDialogAction>}
            </AlertDialogFooter>
          </AlertDialogContent>
        )}
      </AlertDialog>
    </Ctx.Provider>
  );
}
