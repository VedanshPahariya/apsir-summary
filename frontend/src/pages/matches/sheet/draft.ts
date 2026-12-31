// The scoresheet draft: everything on the UPCA paper card as editable text,
// built from Go's scorecard and turned back into binding inputs on save.
// Pure functions only, so the conversions are unit-tested.
import type { C, Q } from "@/lib/api";
import { num } from "../grid";

/** A player chosen in a cell. */
export interface PickedPlayer {
  id: string;
  name: string;
}

/** Minutes and balls for one milestone cell pair. */
export interface MB {
  minutes: string;
  balls: string;
}

export interface BatRow {
  id: string; // batting entry id, "" for a new row
  player: PickedPlayer | null;
  how: string; // dismissal type id, "" = did not bat
  fielder: PickedPlayer | null;
  fielderName: string; // substitute fielder typed by name
  bowler: PickedPlayer | null;
  runs: string;
  minutes: string;
  balls: string;
  fours: string;
  sixes: string;
  /** Minutes and balls to each milestone, keyed by runs: 50, 100, 150, 200… */
  milestones: Record<number, MB>;
}

export interface BowlRow {
  id: string;
  player: PickedPlayer | null;
  type: string; // bowling type id
  overs: string;
  maidens: string;
  runs: string;
  wickets: string;
  wides: string;
  noBalls: string;
}

export interface FowCell {
  score: string;
  ogBat: string; // batting position of the outgoing batter
  over: string;
}

export const TEAM_MILESTONES = [50, 100, 150, 200, 250, 300] as const;

export interface InningsDraft {
  id: string; // "" until the innings is created
  number: number;
  battingTeamId: string;
  meta: {
    startedAt: string;
    finishedAt: string;
    captain: PickedPlayer | null;
    keeper: PickedPlayer | null;
    overs: string;
    wickets: string;
    duration: string;
    status: string;
    closure: string;
    comments: string;
  };
  extras: { byes: string; legByes: string; wides: string; noBalls: string; penalty: string };
  batting: BatRow[];
  bowling: BowlRow[];
  fow: FowCell[];
  teamMilestones: MB[]; // one per TEAM_MILESTONES entry
}

export interface SheetDraft {
  header: C.MatchHeaderInput;
  innings: [InningsDraft, InningsDraft];
  officials: C.OfficialsInput;
  result: C.ResultInput;
}

export const BAT_ROWS = 12;
export const BOWL_ROWS = 10;
export const FOW_COLS = 10;

const str = (v: number | null | undefined) => (v === null || v === undefined ? "" : String(v));
const ref = (r: Q.Ref | null | undefined): PickedPlayer | null => (r ? { id: r.id, name: r.name } : null);
const blankMB = (): MB => ({ minutes: "", balls: "" });

export const blankBat = (): BatRow => ({
  id: "", player: null, how: "", fielder: null, fielderName: "", bowler: null, runs: "", minutes: "", balls: "", fours: "", sixes: "",
  milestones: {},
});

export const blankBowl = (): BowlRow => ({ id: "", player: null, type: "", overs: "", maidens: "", runs: "", wickets: "", wides: "", noBalls: "" });

const blankFow = (): FowCell => ({ score: "", ogBat: "", over: "" });

/** pad grows a list with blanks to at least n entries. */
export function pad<T>(list: T[], n: number, blank: () => T): T[] {
  const out = [...list];
  while (out.length < n) out.push(blank());
  return out;
}

export const today = () => new Date().toISOString().slice(0, 10);

export const blankHeader = (): C.MatchHeaderInput => ({
  tournament_id: "", zone_id: null, match_number: null, team_a_id: "", team_b_id: "", overs_per_innings: 20,
  toss_winner_team_id: null, toss_decision: null, match_date: today(), match_time: null, ground_id: null,
});

export function blankInnings(number: number, battingTeamId: string): InningsDraft {
  return {
    id: "", number, battingTeamId,
    meta: { startedAt: "", finishedAt: "", captain: null, keeper: null, overs: "", wickets: "", duration: "", status: "not_started", closure: "", comments: "" },
    extras: { byes: "", legByes: "", wides: "", noBalls: "", penalty: "" },
    batting: pad([], BAT_ROWS, blankBat),
    bowling: pad([], BOWL_ROWS, blankBowl),
    fow: pad([], FOW_COLS, blankFow),
    teamMilestones: TEAM_MILESTONES.map(blankMB),
  };
}

/** firstBattingTeam follows the toss: the winner bats first unless it chose to bowl. */
export function firstBattingTeam(h: C.MatchHeaderInput): string {
  const other = (id: string) => (id === h.team_a_id ? h.team_b_id : h.team_a_id);
  if (!h.toss_winner_team_id) return h.team_a_id;
  return h.toss_decision === "bowl" ? other(h.toss_winner_team_id) : h.toss_winner_team_id;
}

export function otherTeam(h: C.MatchHeaderInput, teamId: string): string {
  return teamId === h.team_a_id ? h.team_b_id : teamId === h.team_b_id ? h.team_a_id : "";
}

export function blankSheet(): SheetDraft {
  return {
    header: blankHeader(),
    innings: [blankInnings(1, ""), blankInnings(2, "")],
    officials: { umpire_1_id: null, umpire_2_id: null, referee_id: null, scorer_id: null },
    result: { result_type_id: null, winner_team_id: null, win_margin: null, win_margin_type: null, result_text: null, player_of_match_id: null },
  };
}

// ── Batter milestones ──────────────────────────────────────────────────

const hasMB = (m: MB | undefined) => !!m && !!(m.minutes.trim() || m.balls.trim());
const milestoneKeys = (r: BatRow) => Object.keys(r.milestones).map(Number).filter((k) => hasMB(r.milestones[k])).sort((a, b) => a - b);

/** Highest column opened from typed runs, so a slip like 1500 does not open
 *  thirty columns. Milestones already entered are always shown. */
const MAX_MILESTONE = 500;

/** milestoneOpen is true when the batter reached this many runs, or when
 *  something is already written there (so it can be corrected or cleared). */
export const milestoneOpen = (r: BatRow, runs: number) => (num(r.runs) ?? 0) >= runs || hasMB(r.milestones[runs]);

/** milestoneColumns always has 50 and 100, as on the paper card, and adds
 *  150, 200… once a batter reaches them. */
export function milestoneColumns(rows: BatRow[]): number[] {
  const out = new Set([50, 100]);
  for (const r of rows) {
    if (!r.player) continue;
    for (let m = 150; m <= Math.min(num(r.runs) ?? 0, MAX_MILESTONE); m += 50) out.add(m);
    for (const k of milestoneKeys(r)) out.add(k);
  }
  return [...out].sort((a, b) => a - b);
}

function inningsFrom(iv: Q.InningsView): InningsDraft {
  const batRow = (b: Q.BattingView): BatRow => ({
    id: b.id, player: ref(b.player), how: b.how_out?.id ?? "", fielder: ref(b.fielder), fielderName: b.fielder ? "" : (b.fielder_name ?? ""),
    bowler: ref(b.bowler), runs: b.did_not_bat ? "" : str(b.runs), minutes: str(b.minutes), balls: str(b.balls),
    fours: b.did_not_bat || !b.fours ? "" : str(b.fours), sixes: b.did_not_bat || !b.sixes ? "" : str(b.sixes),
    milestones: Object.fromEntries((b.milestones ?? []).map((m) => [m.milestone_runs, { minutes: str(m.minutes), balls: str(m.balls) }])),
  });
  const bowlRow = (b: Q.BowlingView): BowlRow => ({
    id: b.id, player: ref(b.player), type: b.bowling_type?.id ?? "", overs: b.overs.overs, maidens: str(b.maidens), runs: str(b.runs_conceded),
    wickets: str(b.wickets), wides: str(b.wides), noBalls: str(b.no_balls),
  });
  const fowCount = Math.max(FOW_COLS, ...(iv.fall_of_wickets ?? []).map((f) => f.wicket_number));
  const fow = Array.from({ length: fowCount }, blankFow);
  for (const f of iv.fall_of_wickets ?? []) {
    fow[f.wicket_number - 1] = { score: str(f.score), ogBat: str(f.og_bat), over: f.over?.overs ?? "" };
  }
  const ex = iv.extras;
  const zeroBlank = (n: number) => (n ? String(n) : "");
  return {
    id: iv.id, number: iv.innings_number, battingTeamId: iv.batting_team.id,
    meta: {
      startedAt: iv.started_at ?? "", finishedAt: iv.finished_at ?? "", captain: ref(iv.captain), keeper: ref(iv.wicketkeeper),
      overs: iv.entered_overs?.overs ?? "", wickets: str(iv.entered_wickets), duration: str(iv.duration_minutes), status: iv.status,
      closure: iv.closure ?? "", comments: iv.comments ?? "",
    },
    extras: { byes: zeroBlank(ex.byes), legByes: zeroBlank(ex.leg_byes), wides: zeroBlank(ex.wides), noBalls: zeroBlank(ex.no_balls), penalty: zeroBlank(ex.penalty_runs) },
    batting: place(iv.batting ?? [], (b) => b.batting_position, batRow, BAT_ROWS, blankBat),
    bowling: place(iv.bowling ?? [], (b) => b.bowling_order, bowlRow, BOWL_ROWS, blankBowl),
    fow,
    teamMilestones: TEAM_MILESTONES.map((r) => {
      const m = (iv.team_milestones ?? []).find((x) => x.milestone_runs === r);
      return m ? { minutes: str(m.minutes), balls: str(m.balls) } : blankMB();
    }),
  };
}

/** MAX_ROWS is the most rows a card can have. */
export const MAX_ROWS = 20;

/** place puts each saved row back on the line it was written on, leaving
 *  blank lines where the scorer left them. Numbers that do not fit the card
 *  (entered elsewhere) fall back to plain order. */
function place<S, T>(rows: S[], line: (s: S) => number, make: (s: S) => T, n: number, blank: () => T): T[] {
  if (rows.some((r) => line(r) < 1 || line(r) > MAX_ROWS)) return pad(rows.map(make), n, blank);
  const out = pad<T>([], Math.max(n, ...rows.map(line)), blank);
  for (const r of rows) out[line(r) - 1] = make(r);
  return out;
}

/** fromScorecard builds the sheet from Go's read model. The paper card holds
 *  two innings; innings 3 and 4 (rare) are not shown on the sheet. */
export function fromScorecard(sc: Q.Scorecard): SheetDraft {
  const m = sc.match;
  const header: C.MatchHeaderInput = {
    tournament_id: m.tournament.id, zone_id: m.zone?.id ?? null, match_number: m.match_number ?? null, team_a_id: m.team_a.id, team_b_id: m.team_b.id,
    overs_per_innings: m.overs_per_innings ?? null, toss_winner_team_id: m.toss_winner?.id ?? null, toss_decision: m.toss_decision ?? null,
    match_date: m.match_date, match_time: m.match_time ?? null, ground_id: m.ground?.id ?? null,
  };
  const byNum = (n: number) => (sc.innings ?? []).find((i) => i.innings_number === n);
  const i1 = byNum(1);
  const i2 = byNum(2);
  const first = i1?.batting_team.id ?? firstBattingTeam(header);
  return {
    header,
    innings: [
      i1 ? inningsFrom(i1) : withStart(blankInnings(1, first), header.match_time ?? ""),
      i2 ? inningsFrom(i2) : blankInnings(2, otherTeam(header, first)),
    ],
    officials: { umpire_1_id: m.umpire_1?.id ?? null, umpire_2_id: m.umpire_2?.id ?? null, referee_id: m.referee?.id ?? null, scorer_id: m.scorer?.id ?? null },
    result: {
      result_type_id: m.result_type?.id ?? null, winner_team_id: m.winner?.id ?? null, win_margin: m.win_margin ?? null, win_margin_type: m.win_margin_type ?? null,
      result_text: m.result_text ?? null, player_of_match_id: m.player_of_match?.id ?? null,
    },
  };
}

// ── Back to binding inputs ─────────────────────────────────────────────

const nz = (s: string) => num(s) ?? 0;
const mbInput = (runs: number, mb: MB): C.MilestoneInput | null =>
  mb.minutes.trim() || mb.balls.trim() ? { milestone_runs: runs, minutes: num(mb.minutes), balls: num(mb.balls) } : null;

export const batRowUsed = (r: BatRow) => !!r.player;
export const bowlRowUsed = (r: BowlRow) => !!r.player;
export const fowUsed = (f: FowCell) => f.score.trim() !== "" || f.ogBat.trim() !== "" || f.over.trim() !== "";

/** Each list keeps the sheet row index of every sent entry, so Go's
 *  entries.<i>.<field> errors land on the right row. */
export interface Indexed<T> {
  entries: T[];
  rows: number[];
}

/** The position sent is the line on the card, so a batter written on line 10
 *  stays on line 10 whatever is filled in before or after. */
export function battingInput(inn: InningsDraft): Indexed<C.BattingEntryInput> {
  const rows: number[] = [];
  const entries: C.BattingEntryInput[] = [];
  inn.batting.forEach((r, i) => {
    if (!batRowUsed(r) || !r.player) return;
    rows.push(i);
    const milestones = milestoneKeys(r).map((k) => mbInput(k, r.milestones[k])).filter((m): m is C.MilestoneInput => m !== null);
    entries.push({
      id: r.id || undefined, batting_position: i + 1, player_id: r.player.id, dismissal_type_id: r.how || null,
      fielder_player_id: r.fielder?.id ?? null, fielder_name: r.fielder ? null : r.fielderName.trim() || null, bowler_player_id: r.bowler?.id ?? null,
      runs: nz(r.runs), minutes: num(r.minutes), balls: num(r.balls), fours: nz(r.fours), sixes: nz(r.sixes), milestones,
    });
  });
  return { entries, rows };
}

export function bowlingInput(inn: InningsDraft): Indexed<C.BowlingEntryInput> {
  const rows: number[] = [];
  const entries: C.BowlingEntryInput[] = [];
  inn.bowling.forEach((r, i) => {
    if (!bowlRowUsed(r) || !r.player) return;
    rows.push(i);
    entries.push({
      id: r.id || undefined, bowling_order: i + 1, player_id: r.player.id, bowling_type_id: r.type || null, overs: r.overs.trim() || "0",
      maidens: nz(r.maidens), runs_conceded: nz(r.runs), wickets: nz(r.wickets), wides: nz(r.wides), no_balls: nz(r.noBalls),
    });
  });
  return { entries, rows };
}

export interface FowGap {
  /** Index of the column in fowInput(...).entries. */
  entry: number;
  wicket: number;
  ogBat: number;
  why: "missing" | "not-out";
}

/** fowGaps finds OG Bat numbers that cannot be saved yet: that line has no
 *  batter, or the batter is not marked out. wicketTypes holds the dismissals
 *  that count as a wicket; undefined while they are still loading. */
export function fowGaps(inn: InningsDraft, wicketTypes?: ReadonlySet<string>): FowGap[] {
  const out: FowGap[] = [];
  inn.fow.filter(fowUsed).forEach((f, entry) => {
    const og = num(f.ogBat);
    if (og === null) return;
    const r = inn.batting[og - 1];
    const why = !r?.player ? "missing" : wicketTypes && !wicketTypes.has(r.how) ? "not-out" : null;
    if (why) out.push({ entry, wicket: inn.fow.indexOf(f) + 1, ogBat: og, why });
  });
  return out;
}

/** fowInput turns the FOW grid into entries. ogBat on the sheet is the row
 *  number on the card; entryIdByPosition comes from the saved batting card.
 *  A wicket whose batter cannot be named yet is sent without one. */
export function fowInput(inn: InningsDraft, entryIdByPosition: Map<number, string>, wicketTypes?: ReadonlySet<string>): Indexed<C.FOWInput> {
  const rows: number[] = [];
  const entries: C.FOWInput[] = [];
  const gaps = new Set(fowGaps(inn, wicketTypes).map((g) => g.entry));
  inn.fow.forEach((f, i) => {
    if (!fowUsed(f)) return;
    rows.push(i);
    const og = num(f.ogBat);
    entries.push({
      wicket_number: i + 1, score: nz(f.score), over: f.over.trim() || null,
      outgoing_batting_entry_id: og === null || gaps.has(entries.length) ? null : (entryIdByPosition.get(og) ?? null),
    });
  });
  return { entries, rows };
}

export function teamMilestonesInput(inn: InningsDraft): C.MilestoneInput[] {
  return TEAM_MILESTONES.map((r, i) => mbInput(r, inn.teamMilestones[i])).filter((m): m is C.MilestoneInput => m !== null);
}

export function extrasInput(inn: InningsDraft): C.ExtrasInput {
  const e = inn.extras;
  return { byes: nz(e.byes), leg_byes: nz(e.legByes), wides: nz(e.wides), no_balls: nz(e.noBalls), penalty_runs: nz(e.penalty) };
}

const withStart = (inn: InningsDraft, startedAt: string): InningsDraft => ({ ...inn, meta: { ...inn.meta, startedAt } });

/** followMatchTime copies a new match time into the first innings' start
 *  while that is blank or still the old match time. Once the scorer gives
 *  the innings its own start it is left alone, and the innings never
 *  changes the match time. */
export function followMatchTime(first: InningsDraft, before: string | null | undefined, after: string | null | undefined): InningsDraft {
  const was = before ?? "";
  const now = after ?? "";
  if (was === now || (first.meta.startedAt && first.meta.startedAt !== was)) return first;
  return withStart(first, now);
}

/** inningsHasContent is true once anything is written in the innings. The
 *  first innings' start does not count while it only repeats the match time:
 *  filling in the match details must not start the innings. */
export function inningsHasContent(inn: InningsDraft, matchTime?: string | null): boolean {
  const m = inn.meta;
  const ownStart = m.startedAt && !(inn.number === 1 && m.startedAt === matchTime);
  return (
    inn.batting.some(batRowUsed) || inn.bowling.some(bowlRowUsed) || inn.fow.some(fowUsed) ||
    !!(ownStart || m.finishedAt || m.captain || m.keeper || m.overs || m.wickets || m.duration || m.comments) ||
    Object.values(inn.extras).some((v) => v.trim() !== "") || inn.teamMilestones.some((t) => t.minutes || t.balls)
  );
}

/** inningsMetaInput fills in a sensible status: a finish time closes the
 *  innings, any entry starts it. The scorer can still choose one. */
export function inningsMetaInput(inn: InningsDraft, matchTime?: string | null): C.InningsInput {
  const m = inn.meta;
  let status = m.status || "not_started";
  if (status === "not_started" && inningsHasContent(inn, matchTime)) status = "in_progress";
  if (status === "in_progress" && m.finishedAt) status = "closed";
  return {
    innings_number: inn.number, batting_team_id: inn.battingTeamId, started_at: m.startedAt || null, finished_at: m.finishedAt || null,
    duration_minutes: num(m.duration), captain_player_id: m.captain?.id ?? null, wicketkeeper_player_id: m.keeper?.id ?? null,
    overs: m.overs.trim() || null, wickets: num(m.wickets), status, closure: m.closure || null, comments: m.comments.trim() || null,
  };
}

// ── Entry in any order ─────────────────────────────────────────────────

/** adoptSaved gives the draft the ids of rows a partly failed save already
 *  stored, so saving again updates them instead of adding them twice. */
export function adoptSaved(d: SheetDraft, saved: SheetDraft): SheetDraft {
  const rows = <R extends { id: string; player: PickedPlayer | null }>(own: R[], stored: R[]): R[] =>
    own.map((r) => {
      const id = r.player ? stored.find((s) => s.player?.id === r.player!.id)?.id : undefined;
      return id && id !== r.id ? { ...r, id } : r;
    });
  const one = (x: InningsDraft, b: InningsDraft): InningsDraft =>
    b.id && b.number === x.number && (!x.id || x.id === b.id) ? { ...x, id: b.id, batting: rows(x.batting, b.batting), bowling: rows(x.bowling, b.bowling) } : x;
  return { ...d, innings: [one(d.innings[0], saved.innings[0]), one(d.innings[1], saved.innings[1])] };
}

/** chooseHow changes how a batter was out. A bowler or fielder that the new
 *  dismissal does not allow is cleared, because its cell is then disabled and
 *  the row could not be corrected; a stumping takes the known keeper. */
export function chooseHow(r: BatRow, how: string, flags: Record<string, unknown> | undefined, keeper: PickedPlayer | null): BatRow {
  const out = { ...r, how };
  if (!how || flags?.bowler_rule === "forbidden") out.bowler = null;
  if (!how || flags?.fielder_rule === "forbidden") {
    out.fielder = null;
    out.fielderName = "";
  }
  return flags?.fielder_must_be_keeper ? fillKeeper(out, keeper) : out;
}

const fillKeeper = (r: BatRow, keeper: PickedPlayer | null): BatRow => (keeper && !r.fielder && !r.fielderName.trim() ? { ...r, fielder: keeper } : r);

/** creditKeeper fills stumpings that were written before the keeper was
 *  known. A fielder the scorer named is never changed. */
export function creditKeeper(inn: InningsDraft, keeper: PickedPlayer | null, keeperOnly: ReadonlySet<string>): InningsDraft {
  return { ...inn, batting: inn.batting.map((r) => (r.player && keeperOnly.has(r.how) ? fillKeeper(r, keeper) : r)) };
}

// ── Squads built from the sheet ────────────────────────────────────────

/** playersNeeded lists, per team, every player the sheet names: batters,
 *  captain and keeper for the batting side; bowlers, fielders and the
 *  bowler credited with a wicket for the fielding side. Order is first use. */
export function playersNeeded(d: SheetDraft, extra: { teamId: string; player: PickedPlayer }[] = []): Map<string, PickedPlayer[]> {
  const out = new Map<string, PickedPlayer[]>();
  const add = (teamId: string, p: PickedPlayer | null) => {
    if (!teamId || !p) return;
    const list = out.get(teamId) ?? [];
    if (!list.some((x) => x.id === p.id)) list.push(p);
    out.set(teamId, list);
  };
  for (const inn of d.innings) {
    if (!inningsHasContent(inn, d.header.match_time)) continue;
    const bat = inn.battingTeamId;
    const bowl = otherTeam(d.header, bat);
    add(bat, inn.meta.captain);
    add(bat, inn.meta.keeper);
    for (const r of inn.batting) {
      add(bat, r.player);
      add(bowl, r.fielder);
      add(bowl, r.bowler);
    }
    for (const r of inn.bowling) add(bowl, r.player);
  }
  for (const e of extra) add(e.teamId, e.player);
  return out;
}

export type TeamConflict = "none" | "both-rosters" | "other-roster" | "other-side";

/** teamConflict says whether a player may be named for a side. Not allowed:
 *  "other-side" when they already play for the opponents in this match (one
 *  side per match, in the app and on the server) and "other-roster" when only
 *  the opponents have them on their team list. "both-rosters" needs a clear
 *  yes. A player already named for this side was accepted before and is not
 *  questioned again. */
export function teamConflict(playerId: string, named: { own: Iterable<string>; other: Iterable<string>; ownRoster: Iterable<string>; otherRoster: Iterable<string> }): TeamConflict {
  if (new Set(named.other).has(playerId)) return "other-side";
  if (new Set(named.own).has(playerId)) return "none";
  if (!new Set(named.otherRoster).has(playerId)) return "none";
  return new Set(named.ownRoster).has(playerId) ? "both-rosters" : "other-roster";
}

/** sideConflicts finds players the whole sheet puts on the wrong side. Cells
 *  are checked as they are filled, but changing the teams or the batting side
 *  afterwards moves everyone at once, so saving checks again. squads and
 *  rosters map a team to its player ids. */
export function sideConflicts(d: SheetDraft, squads: Map<string, string[]>, rosters: Map<string, string[]>): { player: PickedPlayer; teamId: string; otherId: string }[] {
  const named = playersNeeded(d);
  const out: { player: PickedPlayer; teamId: string; otherId: string }[] = [];
  for (const [teamId, players] of named) {
    const otherId = otherTeam(d.header, teamId);
    const other = [...(squads.get(otherId) ?? []), ...(named.get(otherId) ?? []).map((p) => p.id)];
    for (const player of players) {
      const kind = teamConflict(player.id, { own: squads.get(teamId) ?? [], other, ownRoster: rosters.get(teamId) ?? [], otherRoster: rosters.get(otherId) ?? [] });
      if ((kind === "other-side" || kind === "other-roster") && !out.some((c) => c.player.id === player.id)) out.push({ player, teamId, otherId });
    }
  }
  return out;
}

export interface KeeperConflict {
  innings: 0 | 1;
  /** Index of the row in battingInput(...).entries. */
  entry: number;
  fielder: PickedPlayer;
  keeper: PickedPlayer;
  /** The innings whose "Wicket keeper" line names the keeper. */
  keeperInnings: 0 | 1;
}

/** keeperConflicts finds stumpings credited to someone other than the
 *  fielding side's wicket keeper. That keeper is written on the innings the
 *  side bats in, so it is often filled in after the stumping. While it is
 *  blank there is nothing to compare. keeperOnly holds the dismissal types
 *  only a keeper can make. */
export function keeperConflicts(d: SheetDraft, keeperOnly: ReadonlySet<string>): KeeperConflict[] {
  const out: KeeperConflict[] = [];
  for (const i of [0, 1] as const) {
    const o = i === 0 ? 1 : 0;
    const inn = d.innings[i];
    const keeper = d.innings[o].meta.keeper;
    if (!keeper || d.innings[o].battingTeamId !== otherTeam(d.header, inn.battingTeamId)) continue;
    battingInput(inn).rows.forEach((row, entry) => {
      const r = inn.batting[row];
      if (keeperOnly.has(r.how) && r.fielder && r.fielder.id !== keeper.id) out.push({ innings: i, entry, fielder: r.fielder, keeper, keeperInnings: o });
    });
  }
  return out;
}

// ── Dirty tracking ─────────────────────────────────────────────────────

export type Part = "header" | "meta" | "extras" | "batting" | "bowling" | "fow" | "teamMilestones" | "officials" | "result";

const j = (v: unknown) => JSON.stringify(v);

export interface Dirt {
  header: boolean;
  innings: [Set<Part>, Set<Part>];
  officials: boolean;
  result: boolean;
}

export function diff(base: SheetDraft, d: SheetDraft): Dirt {
  const inn = (i: 0 | 1) => {
    const s = new Set<Part>();
    const a = base.innings[i];
    const b = d.innings[i];
    if (a.battingTeamId !== b.battingTeamId || j(a.meta) !== j(b.meta)) s.add("meta");
    if (j(a.extras) !== j(b.extras)) s.add("extras");
    // Compared as binding inputs, so blank rows added or cleared do not count.
    if (j(battingInput(a).entries) !== j(battingInput(b).entries)) s.add("batting");
    if (j(bowlingInput(a).entries) !== j(bowlingInput(b).entries)) s.add("bowling");
    if (j(a.fow.filter(fowUsed)) !== j(b.fow.filter(fowUsed)) || j(a.fow.map(fowUsed)) !== j(b.fow.map(fowUsed))) s.add("fow");
    if (j(a.teamMilestones) !== j(b.teamMilestones)) s.add("teamMilestones");
    return s;
  };
  return {
    header: j(base.header) !== j(d.header),
    innings: [inn(0), inn(1)],
    officials: j(base.officials) !== j(d.officials),
    result: j(base.result) !== j(d.result),
  };
}

export const isDirty = (x: Dirt) => x.header || x.officials || x.result || x.innings[0].size > 0 || x.innings[1].size > 0;

const partLabel: Record<Part, string> = {
  header: "match details", meta: "innings details", extras: "extras", batting: "batting", bowling: "bowling", fow: "fall of wickets",
  teamMilestones: "team milestones", officials: "officials", result: "result",
};

/** describeDirt names the unsaved parts in plain words for the save bar. */
export function describeDirt(x: Dirt): string[] {
  const out: string[] = [];
  if (x.header) out.push("Match details");
  x.innings.forEach((s, i) => {
    if (s.size) out.push(`${i === 0 ? "1st" : "2nd"} innings ${[...s].map((p) => partLabel[p]).join(", ")}`);
  });
  if (x.result) out.push("Result");
  if (x.officials) out.push("Officials");
  return out;
}
