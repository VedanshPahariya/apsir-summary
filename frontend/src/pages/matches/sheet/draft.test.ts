import type { Q } from "@/lib/api";
import { describe, expect, it } from "vitest";
import {
  adoptSaved,
  battingInput,
  blankSheet,
  bowlingInput,
  chooseHow,
  creditKeeper,
  diff,
  firstBattingTeam,
  followMatchTime,
  fowGaps,
  fowInput,
  fromScorecard,
  inningsHasContent,
  inningsMetaInput,
  isDirty,
  milestoneColumns,
  milestoneOpen,
  playersNeeded,
  sideConflicts,
  teamConflict,
  teamMilestonesInput,
  type SheetDraft,
} from "./draft";

const A = "team-a";
const B = "team-b";
const p = (id: string) => ({ id, name: id.toUpperCase() });

function sheet(): SheetDraft {
  const d = blankSheet();
  d.header = { ...d.header, team_a_id: A, team_b_id: B, toss_winner_team_id: B, toss_decision: "bowl" };
  d.innings[0].battingTeamId = A;
  d.innings[1].battingTeamId = B;
  return d;
}

describe("scoresheet draft", () => {
  it("follows the toss for the first batting side", () => {
    const h = sheet().header;
    expect(firstBattingTeam(h)).toBe(A);
    expect(firstBattingTeam({ ...h, toss_decision: "bat" })).toBe(B);
    expect(firstBattingTeam({ ...h, toss_winner_team_id: null })).toBe(A);
  });

  it("sends only rows with a player, numbered by their line on the card", () => {
    const d = sheet();
    const inn = d.innings[0];
    inn.batting[0] = { ...inn.batting[0], player: p("p1"), runs: "64", balls: "51", fours: "7", milestones: { 50: { minutes: "70", balls: "41" } } };
    inn.batting[2] = { ...inn.batting[2], player: p("p3"), runs: "" };
    const out = battingInput(inn);
    expect(out.rows).toEqual([0, 2]);
    expect(out.entries.map((e) => e.batting_position)).toEqual([1, 3]);
    expect(out.entries[0]).toMatchObject({ player_id: "p1", runs: 64, balls: 51, fours: 7, sixes: 0, minutes: null });
    expect(out.entries[0].milestones).toEqual([{ milestone_runs: 50, minutes: 70, balls: 41 }]);
    expect(out.entries[1]).toMatchObject({ player_id: "p3", runs: 0, dismissal_type_id: null });
  });

  it("keeps a substitute fielder's name only when no player is chosen", () => {
    const inn = sheet().innings[0];
    inn.batting[0] = { ...inn.batting[0], player: p("p1"), how: "caught", fielderName: "R Sub" };
    expect(battingInput(inn).entries[0]).toMatchObject({ fielder_player_id: null, fielder_name: "R Sub" });
    inn.batting[0] = { ...inn.batting[0], fielder: p("f1") };
    expect(battingInput(inn).entries[0]).toMatchObject({ fielder_player_id: "f1", fielder_name: null });
  });

  it("maps OG Bat (the card's row number) to the saved batting entry", () => {
    const inn = sheet().innings[0];
    inn.batting[0] = { ...inn.batting[0], player: p("p1") };
    inn.batting[2] = { ...inn.batting[2], player: p("p3") }; // row 2 left blank
    inn.fow[0] = { score: "12", ogBat: "3", over: "2.4" };
    inn.fow[1] = { score: "30", ogBat: "9", over: "" }; // no batter 9
    const out = fowInput(inn, new Map([[1, "e1"], [3, "e3"]]));
    expect(out.rows).toEqual([0, 1]);
    expect(out.entries[0]).toEqual({ wicket_number: 1, score: 12, over: "2.4", outgoing_batting_entry_id: "e3" });
    expect(out.entries[1].outgoing_batting_entry_id).toBeNull();
  });

  it("sends bowlers by line and blank overs as 0", () => {
    const inn = sheet().innings[0];
    inn.bowling[1] = { ...inn.bowling[1], player: p("b2"), overs: "3.2", runs: "21", wickets: "2" };
    const out = bowlingInput(inn);
    expect(out.rows).toEqual([1]);
    expect(out.entries[0]).toMatchObject({ bowling_order: 2, player_id: "b2", overs: "3.2", runs_conceded: 21, wickets: 2, maidens: 0 });
  });

  it("keeps a batter on line 10 when nothing above is filled, and after the rest is", () => {
    const view = (rows: [string, number][]) => ({
      match: { tournament: { id: "t" }, team_a: { id: A, name: "A" }, team_b: { id: B, name: "B" }, match_date: "2026-12-30" }, squads: [],
      innings: [{ id: "i1", innings_number: 1, batting_team: { id: A }, bowling_team: { id: B }, status: "in_progress", extras: {},
        batting: rows.map(([id, n]) => ({ id: `e-${id}`, batting_position: n, player: p(id), runs: 5 })),
        bowling: [{ id: "w", bowling_order: 7, player: p("b7"), overs: { overs: "2" }, maidens: 0, runs_conceded: 0, wickets: 0, wides: 0, no_balls: 0 }],
        fall_of_wickets: [{ wicket_number: 1, score: 9, og_bat: 10 }] }],
    }) as unknown as Q.Scorecard;
    const d = fromScorecard(view([["p10", 10]]));
    expect(d.innings[0].batting.findIndex((r) => r.player)).toBe(9);
    expect(d.innings[0].bowling.findIndex((r) => r.player)).toBe(6);
    expect(isDirty(diff(d, structuredClone(d)))).toBe(false);
    d.innings[0].batting[0] = { ...d.innings[0].batting[0], player: p("p1") };
    expect(battingInput(d.innings[0]).entries.map((e) => [e.id, e.player_id, e.batting_position])).toEqual([[undefined, "p1", 1], ["e-p10", "p10", 10]]);
    // Lines beyond the card (entered elsewhere) fall back to plain order.
    expect(fromScorecard(view([["x", 3], ["y", 40]])).innings[0].batting.slice(0, 2).map((r) => r.player?.id)).toEqual(["x", "y"]);
  });

  it("knows an OG Bat whose batter is missing or not out yet", () => {
    const inn = sheet().innings[0];
    inn.batting[2] = { ...inn.batting[2], player: p("p3") };
    inn.fow[0] = { score: "12", ogBat: "3", over: "" };
    inn.fow[1] = { score: "30", ogBat: "9", over: "" };
    expect(fowGaps(inn, new Set(["bowled"])).map((g) => [g.wicket, g.ogBat, g.why])).toEqual([[1, 3, "not-out"], [2, 9, "missing"]]);
    expect(fowInput(inn, new Map([[3, "e3"]]), new Set(["bowled"])).entries.map((e) => e.outgoing_batting_entry_id)).toEqual([null, null]);
    inn.batting[2].how = "bowled";
    inn.batting[8] = { ...inn.batting[8], player: p("p9"), how: "bowled" };
    expect(fowGaps(inn, new Set(["bowled"]))).toEqual([]);
  });

  it("clears what a changed dismissal does not allow, and credits the keeper", () => {
    const r = { ...sheet().innings[0].batting[0], player: p("p1"), how: "caught", fielder: p("f1"), bowler: p("b1") };
    expect(chooseHow(r, "bowled", { bowler_rule: "required", fielder_rule: "forbidden" }, null)).toMatchObject({ how: "bowled", fielder: null, bowler: p("b1") });
    expect(chooseHow(r, "", undefined, null)).toMatchObject({ fielder: null, bowler: null });
    const st = { bowler_rule: "required", fielder_rule: "required", fielder_must_be_keeper: true };
    expect(chooseHow({ ...r, fielder: null }, "st", st, p("k")).fielder).toEqual(p("k"));
    const inn = sheet().innings[0];
    inn.batting[0] = chooseHow({ ...r, fielder: null }, "st", st, null);
    inn.batting[1] = { ...r, player: p("p2"), how: "st" };
    expect(creditKeeper(inn, p("k"), new Set(["st"])).batting.slice(0, 2).map((x) => x.fielder?.id)).toEqual(["k", "f1"]);
  });

  it("adopts rows a partly failed save already stored", () => {
    const saved = sheet();
    saved.innings[0] = { ...saved.innings[0], id: "i1" };
    saved.innings[0].batting[9] = { ...saved.innings[0].batting[9], id: "e10", player: p("p10") };
    const d = sheet();
    d.innings[0].batting[9] = { ...d.innings[0].batting[9], player: p("p10") };
    const out = adoptSaved(d, saved);
    expect([out.innings[0].id, out.innings[0].batting[9].id, out.innings[1].id]).toEqual(["i1", "e10", ""]);
  });

  it("sends only team milestones with a value", () => {
    const inn = sheet().innings[0];
    inn.teamMilestones[1] = { minutes: "61", balls: "" };
    expect(teamMilestonesInput(inn)).toEqual([{ milestone_runs: 100, minutes: 61, balls: null }]);
  });

  it("starts and closes an innings from what is written", () => {
    const inn = sheet().innings[0];
    expect(inningsMetaInput(inn).status).toBe("not_started");
    inn.batting[0] = { ...inn.batting[0], player: p("p1") };
    expect(inningsMetaInput(inn).status).toBe("in_progress");
    inn.meta.finishedAt = "16:40";
    expect(inningsMetaInput(inn).status).toBe("closed");
  });

  it("puts batters with the batting side and bowlers and fielders with the other", () => {
    const d = sheet();
    const inn = d.innings[0];
    inn.meta.captain = p("p1");
    inn.batting[0] = { ...inn.batting[0], player: p("p1"), how: "caught", fielder: p("f1"), bowler: p("b1") };
    inn.bowling[0] = { ...inn.bowling[0], player: p("b1") };
    inn.bowling[1] = { ...inn.bowling[1], player: p("b2") };
    const need = playersNeeded(d);
    expect(need.get(A)?.map((x) => x.id)).toEqual(["p1"]);
    expect(need.get(B)?.map((x) => x.id)).toEqual(["f1", "b1", "b2"]);
  });

  it("does not count blank rows as changes", () => {
    const base = sheet();
    const d = structuredClone(base);
    d.innings[0].batting.push({ ...d.innings[0].batting[0] });
    expect(isDirty(diff(base, d))).toBe(false);
    d.innings[0].batting[0] = { ...d.innings[0].batting[0], player: p("p1") };
    const x = diff(base, d);
    expect([...x.innings[0]]).toEqual(["batting"]);
    expect(x.header).toBe(false);
  });

  it("fills the first innings start from the match time until it is changed", () => {
    let inn = sheet().innings[0];
    inn = followMatchTime(inn, null, "09:03"); // half-typed time
    inn = followMatchTime(inn, "09:03", "09:30");
    expect(inn.meta.startedAt).toBe("09:30");
    inn = { ...inn, meta: { ...inn.meta, startedAt: "09:45" } };
    expect(followMatchTime(inn, "09:30", "10:00").meta.startedAt).toBe("09:45");
  });

  it("does not start the first innings from the match time alone", () => {
    const d = sheet();
    d.header.match_time = "09:30";
    d.innings[0].meta.startedAt = "09:30";
    expect(inningsHasContent(d.innings[0], "09:30")).toBe(false);
    expect(inningsMetaInput(d.innings[0], "09:30").status).toBe("not_started");
    d.innings[0].meta.startedAt = "09:45";
    expect(inningsHasContent(d.innings[0], "09:30")).toBe(true);
    d.innings[0].meta.startedAt = "09:30";
    d.innings[0].batting[0].player = p("p1");
    expect(inningsMetaInput(d.innings[0], "09:30")).toMatchObject({ status: "in_progress", started_at: "09:30" });
  });

  it("opens 150 and 200 only when a batter reaches them", () => {
    const row = { ...sheet().innings[0].batting[0], player: p("p1") };
    expect(milestoneColumns([{ ...row, runs: "149" }])).toEqual([50, 100]);
    expect(milestoneColumns([{ ...row, runs: "150" }])).toEqual([50, 100, 150]);
    expect(milestoneColumns([{ ...row, runs: "64" }, { ...row, runs: "203" }])).toEqual([50, 100, 150, 200]);
    expect(milestoneOpen({ ...row, runs: "150" }, 200)).toBe(false);
    // Runs corrected down: what was written stays visible so it can be cleared.
    expect(milestoneColumns([{ ...row, runs: "90", milestones: { 150: { minutes: "", balls: "99" } } }])).toEqual([50, 100, 150]);
  });

  it("sends every milestone with a value in order", () => {
    const inn = sheet().innings[0];
    inn.batting[0] = { ...inn.batting[0], player: p("p1"), runs: "210", milestones: { 200: { minutes: "", balls: "120" }, 50: { minutes: "40", balls: "30" }, 150: { minutes: "", balls: "" } } };
    expect(battingInput(inn).entries[0].milestones).toEqual([
      { milestone_runs: 50, minutes: 40, balls: 30 },
      { milestone_runs: 200, minutes: null, balls: 120 },
    ]);
  });

  it("questions a player of the opposing team", () => {
    const x = { own: ["o1"], other: ["x1"], ownRoster: ["o1", "x3"], otherRoster: ["x1", "x2", "x3", "o1"] };
    expect(teamConflict("x1", x)).toBe("other-side");
    expect(teamConflict("x2", x)).toBe("other-roster");
    expect(teamConflict("x3", x)).toBe("both-rosters");
    expect(teamConflict("o1", x)).toBe("none"); // already accepted for this side
    expect(teamConflict("new", x)).toBe("none");
  });

  it("finds wrong-side players on the whole sheet when saving", () => {
    const d = sheet(); // A bats first
    d.innings[0].batting[0] = { ...d.innings[0].batting[0], player: p("a1"), how: "caught", fielder: p("b2"), bowler: p("b1") };
    d.innings[0].bowling[0] = { ...d.innings[0].bowling[0], player: p("b1") };
    const rosters = new Map([[A, ["a1", "both"]], [B, ["b1", "b2", "both"]]]);
    const ids = (squads = new Map<string, string[]>()) => sideConflicts(d, squads, rosters).map((c) => `${c.player.id}>${c.teamId}`).sort();
    expect(ids()).toEqual([]);
    d.innings[0].bowling[1] = { ...d.innings[0].bowling[1], player: p("both") };
    expect(ids()).toEqual([]); // accepted when picked
    // The batting side is switched after the players were entered.
    d.innings[0].battingTeamId = B;
    d.innings[1].battingTeamId = A;
    expect(ids()).toEqual([`a1>${B}`, `b1>${A}`, `b2>${A}`]);
    // One player on both sides of the match, on no team list.
    d.innings[0].battingTeamId = A;
    d.innings[1].battingTeamId = B;
    d.innings[0].bowling[2] = { ...d.innings[0].bowling[2], player: p("a1") };
    expect(ids()).toEqual([`a1>${A}`]);
    // Already playing for the other side in the saved match.
    d.innings[0].bowling[2] = { ...d.innings[0].bowling[2], player: null };
    expect(ids(new Map([[A, ["b2"]]]))).toEqual([`b2>${B}`]);
  });
});
