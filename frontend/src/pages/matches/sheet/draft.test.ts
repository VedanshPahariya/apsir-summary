import { describe, expect, it } from "vitest";
import {
  battingInput,
  blankSheet,
  bowlingInput,
  diff,
  firstBattingTeam,
  fowInput,
  inningsMetaInput,
  isDirty,
  playersNeeded,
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

  it("sends only rows with a player, numbered in card order", () => {
    const d = sheet();
    const inn = d.innings[0];
    inn.batting[0] = { ...inn.batting[0], player: p("p1"), runs: "64", balls: "51", fours: "7", m50: { minutes: "70", balls: "41" } };
    inn.batting[2] = { ...inn.batting[2], player: p("p3"), runs: "" };
    const out = battingInput(inn);
    expect(out.rows).toEqual([0, 2]);
    expect(out.entries.map((e) => e.batting_position)).toEqual([1, 2]);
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
    const out = fowInput(inn, new Map([[1, "e1"], [2, "e3"]]));
    expect(out.rows).toEqual([0, 1]);
    expect(out.entries[0]).toEqual({ wicket_number: 1, score: 12, over: "2.4", outgoing_batting_entry_id: "e3" });
    expect(out.entries[1].outgoing_batting_entry_id).toBeNull();
  });

  it("sends bowlers in order and blank overs as 0", () => {
    const inn = sheet().innings[0];
    inn.bowling[1] = { ...inn.bowling[1], player: p("b2"), overs: "3.2", runs: "21", wickets: "2" };
    const out = bowlingInput(inn);
    expect(out.rows).toEqual([1]);
    expect(out.entries[0]).toMatchObject({ bowling_order: 1, player_id: "b2", overs: "3.2", runs_conceded: 21, wickets: 2, maidens: 0 });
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
});
