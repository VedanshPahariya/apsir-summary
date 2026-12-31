// Saving the scoresheet: one button, many Go commands in dependency order.
// Every command is its own transaction in Go, so a failure part-way keeps
// what was already saved and the sheet shows the error on the failing part.
// A value that needs fixing holds back only its own part: the scorer may fill
// the card in any order, and the rest must not wait for one cell.
import { InningsService, MatchService, TeamService, type Q } from "@/lib/api";
import { toAppError, type AppError } from "@/lib/apperror";
import {
  battingInput,
  bowlingInput,
  type Dirt,
  extrasInput,
  fowGaps,
  fowInput,
  type InningsDraft,
  inningsHasContent,
  inningsMetaInput,
  keeperConflicts,
  playersNeeded,
  sideConflicts,
  type SheetDraft,
  teamMilestonesInput,
} from "./draft";

/** Where an error belongs on the sheet: "header", "squads", "officials",
 *  "result", or "inn<0|1>.<part>". */
export type ErrorKey = string;

export interface SaveFailure {
  key: ErrorKey;
  error: AppError;
  /** Maps Go's entries.<i> index back to sheet rows, for row errors. */
  rows?: number[];
}

/** Run executes one Go call; it resolves to an AppError instead of throwing
 *  (MatchEditProvider's run, which also handles review mode). */
export type Run = (fn: () => Promise<unknown>) => Promise<AppError | null>;

class Stop extends Error {
  constructor(public failure: SaveFailure) {
    super(failure.error.message);
  }
}

async function step(run: Run, key: ErrorKey, fn: () => Promise<unknown>, rows?: number[]) {
  const e = await run(fn);
  if (e) throw new Stop({ key, error: e, rows });
}

/** fowGapFailure keeps the sheet open on OG Bat numbers that have no batter
 *  yet: they cannot be stored, and must not vanish. */
function fowGapFailure(key: string, inn: InningsDraft, rows: number[], wicketTypes?: ReadonlySet<string>): SaveFailure | null {
  const gaps = fowGaps(inn, wicketTypes);
  if (!gaps.length) return null;
  const text = (g: (typeof gaps)[number]) => `Wicket ${g.wicket}: ${g.why === "missing" ? `there is no batter on line ${g.ogBat} yet` : `the batter on line ${g.ogBat} is not marked out yet`}.`;
  const message = `The score and over are saved, but not every OG Bat. ${gaps.map(text).join(" ")} Complete the batting card and save again.`;
  const details: Record<string, string[]> = { sheet: [message] };
  for (const g of gaps) details[`entries.${g.entry}.outgoing_batting_entry_id`] = [text(g)];
  return { key, rows, error: { code: "LOCAL_VALIDATION", message, details, retryable: false, needs_connection: false } };
}

/** ensureSquads adds every player named on the sheet to the team roster (if
 *  missing) and to the match squad, keeping the existing squad order. */
async function ensureSquads(run: Run, matchId: string, d: SheetDraft, squads: Q.SquadView[], motm: { teamId: string; playerId: string } | null) {
  const extra = motm ? [{ teamId: motm.teamId, player: { id: motm.playerId, name: "" } }] : [];
  for (const [teamId, players] of playersNeeded(d, extra)) {
    let roster: string[] = [];
    await step(run, "squads", async () => {
      roster = ((await TeamService.Roster(teamId)) ?? []).map((r) => r.player.id);
    });
    const missing = players.filter((p) => !roster.includes(p.id)).map((p) => p.id);
    if (missing.length) await step(run, "squads", () => TeamService.AddPlayers(teamId, missing));
    const current = (squads.find((s) => s.team.id === teamId)?.players ?? []).map((p) => p.player.id);
    const next = [...current, ...players.map((p) => p.id).filter((id) => !current.includes(id))];
    if (next.length !== current.length) await step(run, "squads", () => MatchService.SetSquad(matchId, teamId, next));
  }
}

/** checkSides stops the save, before anything is written, when the sheet puts
 *  a player on the wrong side. */
async function checkSides(run: Run, d: SheetDraft, squads: Q.SquadView[], teamName: (id: string) => string) {
  const rosters = new Map<string, string[]>();
  for (const id of [d.header.team_a_id, d.header.team_b_id]) {
    await step(run, "squads", async () => rosters.set(id, ((await TeamService.Roster(id)) ?? []).map((r) => r.player.id)));
  }
  const bad = sideConflicts(d, new Map(squads.map((s) => [s.team.id, (s.players ?? []).map((p) => p.player.id)])), rosters);
  if (!bad.length) return;
  const message = `Nothing was saved. ${bad.map((c) => `${c.player.name} plays for ${teamName(c.otherId)} and cannot also play for ${teamName(c.teamId)}.`).join(" ")} Correct the player or the batting side. If a player has changed teams, update both team lists on the Teams page first.`;
  throw new Stop({ key: "squads", error: { code: "LOCAL_VALIDATION", message, retryable: false, needs_connection: false } });
}

/** checkKeepers stops the save, before anything is written, when a stumping is
 *  credited to someone other than the keeper on the sheet: the server refuses
 *  that batting card. Go checks each innings as it is saved, but cannot see a
 *  keeper that is filled in later on the other innings. */
function checkKeepers(d: SheetDraft, keeperOnly: ReadonlySet<string>, teamName: (id: string) => string) {
  const all = keeperConflicts(d, keeperOnly);
  if (!all.length) return;
  const i = all[0].innings;
  const bad = all.filter((c) => c.innings === i);
  const text = (c: (typeof bad)[number]) =>
    `${c.fielder.name} is credited with a stumping, but the wicket keeper for ${teamName(d.innings[c.keeperInnings].battingTeamId)} is ${c.keeper.name}. Correct the fielder here or the wicket keeper in the ${c.keeperInnings === 0 ? "1st" : "2nd"} innings.`;
  const message = `Nothing was saved. ${bad.map(text).join(" ")}`;
  // "sheet" is shown above the card, the entry keys mark the cells.
  const details: Record<string, string[]> = { sheet: [message] };
  for (const c of bad) details[`entries.${c.entry}.fielder_player_id`] = [text(c)];
  throw new Stop({ key: `inn${i}.batting`, rows: battingInput(d.innings[i]).rows, error: { code: "LOCAL_VALIDATION", message, details, retryable: false, needs_connection: false } });
}

export interface SaveArgs {
  run: Run;
  matchId: string | null;
  draft: SheetDraft;
  dirt: Dirt;
  squads: Q.SquadView[];
  teamName: (id: string) => string;
  /** Dismissal types only the wicket keeper can make (stumped). */
  keeperOnly: ReadonlySet<string>;
  /** Dismissals that count as a wicket; undefined while loading. */
  wicketTypes?: ReadonlySet<string>;
  /** Called as soon as a new match exists, before the rest is saved. */
  onCreated?: (id: string) => void;
}

/** saveSheet returns the match id, the first failure, and every failure by
 *  part. Parts not listed were saved. */
export async function saveSheet({ run, matchId, draft, dirt, squads, teamName, keeperOnly, wicketTypes, onCreated }: SaveArgs): Promise<{ id: string | null; failure: SaveFailure | null; failures: Record<string, SaveFailure> }> {
  let id = matchId;
  const failed: SaveFailure[] = [];
  const done = (last?: SaveFailure) => {
    const all = last ? [...failed, last] : failed;
    return { id, failure: all[0] ?? null, failures: Object.fromEntries(all.map((f) => [f.key, f])) };
  };
  /** part runs one independent save. Values to fix (Go names the fields) are
   *  noted and the save goes on; anything else stops it. */
  const part = async (key: ErrorKey, fn: () => Promise<unknown>, rows?: number[]): Promise<boolean> => {
    const error = await run(fn);
    if (!error) return true;
    const f = { key, error, rows };
    if (!error.details || Object.keys(error.details).length === 0) throw new Stop(f);
    failed.push(f);
    return false;
  };
  try {
    checkKeepers(draft, keeperOnly, teamName);
    await checkSides(run, draft, squads, teamName);
    if (!id) {
      await step(run, "header", async () => {
        id = await MatchService.Create(draft.header);
      });
      onCreated?.(id!);
    } else if (dirt.header) {
      const mid = id;
      await step(run, "header", () => MatchService.UpdateHeader(mid, draft.header));
    }
    const mid = id!;

    const motmTeam = draft.result.player_of_match_id ? findTeamOf(draft, draft.result.player_of_match_id) : null;
    await ensureSquads(run, mid, draft, squads, motmTeam && draft.result.player_of_match_id ? { teamId: motmTeam, playerId: draft.result.player_of_match_id } : null);

    // Both innings' details first: a stumping in one innings is checked
    // against the wicket keeper saved on the other, so a keeper and a fielder
    // corrected together must not be compared with the old keeper.
    const ids = [draft.innings[0].id, draft.innings[1].id];
    for (const i of [0, 1] as const) {
      const inn = draft.innings[i];
      if (!inn.id && (!inn.battingTeamId || !inningsHasContent(inn, draft.header.match_time))) continue;
      if (!inn.id) {
        await part(`inn${i}.meta`, async () => {
          ids[i] = await InningsService.Create(mid, inningsMetaInput(inn, draft.header.match_time));
        });
      } else if (dirt.innings[i].has("meta")) {
        await part(`inn${i}.meta`, () => InningsService.Update(inn.id, inningsMetaInput(inn, draft.header.match_time)));
      }
    }

    for (const i of [0, 1] as const) {
      const inn = draft.innings[i];
      const parts = dirt.innings[i];
      const k = (p: string) => `inn${i}.${p}`;
      const inningsId = ids[i];
      if (!inningsId) continue;
      const created = !inn.id;
      if (parts.has("extras") || (created && Object.values(inn.extras).some((v) => v.trim()))) {
        await part(k("extras"), () => InningsService.SetExtras(inningsId, extrasInput(inn)));
      }
      const bat = battingInput(inn);
      let cardSaved = true;
      if (parts.has("batting") || (created && bat.entries.length)) {
        cardSaved = await part(k("batting"), () => InningsService.ReplaceBatting(inningsId, bat.entries), bat.rows);
      }
      const bowl = bowlingInput(inn);
      if (parts.has("bowling") || (created && bowl.entries.length)) {
        await part(k("bowling"), () => InningsService.ReplaceBowling(inningsId, bowl.entries), bowl.rows);
      }
      // FOW points at batting entries, which may have new ids after a batting
      // save; it waits when that card was not saved.
      if (cardSaved && (parts.has("fow") || parts.has("batting") || created)) {
        let byPos = new Map<number, string>();
        await step(run, k("fow"), async () => {
          const iv = await InningsService.Summary(inningsId);
          byPos = new Map((iv?.batting ?? []).map((b) => [b.batting_position, b.id]));
        });
        const fow = fowInput(inn, byPos, wicketTypes);
        if (parts.has("fow") || fow.entries.length) {
          const ok = await part(k("fow"), () => InningsService.ReplaceFallOfWickets(inningsId, fow.entries), fow.rows);
          const gap = ok ? fowGapFailure(k("fow"), inn, fow.rows, wicketTypes) : null;
          if (gap) failed.push(gap);
        }
      }
      const tm = teamMilestonesInput(inn);
      if (parts.has("teamMilestones") || (created && tm.length)) {
        await part(k("teamMilestones"), () => InningsService.ReplaceTeamMilestones(inningsId, tm));
      }
    }

    if (dirt.officials) await part("officials", () => MatchService.SetOfficials(mid, draft.officials));
    if (dirt.result) await part("result", () => MatchService.SetResult(mid, draft.result));
    return done();
  } catch (e) {
    if (e instanceof Stop) return done(e.failure);
    return done({ key: "header", error: toAppError(e) });
  }
}

/** findTeamOf says which side a player appears for on the sheet. */
function findTeamOf(d: SheetDraft, playerId: string): string | null {
  for (const [teamId, players] of playersNeeded(d)) if (players.some((p) => p.id === playerId)) return teamId;
  return null;
}
