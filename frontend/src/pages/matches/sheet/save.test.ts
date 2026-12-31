import { beforeEach, expect, it, vi } from "vitest";

const m = vi.hoisted(() => ({ roster: vi.fn(), create: vi.fn(), add: vi.fn(), setSquad: vi.fn(), innings: vi.fn(), update: vi.fn(), batting: vi.fn(), summary: vi.fn(), bowling: vi.fn(), fow: vi.fn() }));
vi.mock("@/lib/api", () => ({ TeamService: { Roster: m.roster, AddPlayers: m.add }, MatchService: { Create: m.create, SetSquad: m.setSquad }, InningsService: { Create: m.innings, Update: m.update, ReplaceBatting: m.batting, Summary: m.summary, ReplaceBowling: m.bowling, ReplaceFallOfWickets: m.fow } }));

import { blankSheet, diff, type SheetDraft } from "./draft";
import { saveSheet } from "./save";

beforeEach(() => vi.clearAllMocks());

const keeperOnly = new Set(["stumped"]);
const teamName = (id: string) => ({ a: "bhide", b: "mehta" })[id] ?? id;
const player = (name: string) => ({ id: name, name });

/** bhide bat first; a mehta player stumps batter 1 (sheet row 2, after a blank row). */
function stumping(fielder: string, mehtaKeeper: string | null): SheetDraft {
  const d = blankSheet();
  d.header = { ...d.header, team_a_id: "a", team_b_id: "b" };
  d.innings[0].battingTeamId = "a";
  d.innings[1].battingTeamId = "b";
  d.innings[0].batting[1] = { ...d.innings[0].batting[1], player: player("smit"), how: "stumped", fielder: player(fielder), bowler: player("b1") };
  d.innings[1].meta.keeper = mehtaKeeper ? player(mehtaKeeper) : null;
  return d;
}

it("saves nothing when a stumping is not credited to the fielding side's keeper", async () => {
  const d = stumping("sam", "suman");
  m.roster.mockResolvedValue([]);
  const res = await saveSheet({ run: async (fn) => { await fn(); return null; }, matchId: null, draft: d, dirt: diff(blankSheet(), d), squads: [], teamName, keeperOnly });
  expect(res.failure?.key).toBe("inn0.batting");
  expect(res.failure?.rows).toEqual([1]);
  expect(res.failure?.error.details?.["entries.0.fielder_player_id"]?.[0]).toBe(
    "sam is credited with a stumping, but the wicket keeper for mehta is suman. Correct the fielder here or the wicket keeper in the 2nd innings.",
  );
  expect(m.create).not.toHaveBeenCalled();
});

it.each([["suman", "suman"], ["sam", null]])("saves both innings' details before any batting card (fielder %s, keeper %s)", async (fielder, k) => {
  const d = stumping(fielder, k);
  d.innings[1].meta.comments = "started";
  const calls: string[] = [];
  m.roster.mockResolvedValue([]);
  m.create.mockResolvedValue("m1");
  m.innings.mockImplementation(async (_: string, inn: { innings_number: number }) => (calls.push(`innings ${inn.innings_number}`), `i${inn.innings_number}`));
  m.batting.mockImplementation(async (id: string) => void calls.push(`batting ${id}`));
  m.summary.mockResolvedValue({ batting: [] });
  const res = await saveSheet({ run: async (fn) => { await fn(); return null; }, matchId: null, draft: d, dirt: diff(blankSheet(), d), squads: [], teamName, keeperOnly });
  expect(res.failure).toBeNull();
  expect(calls).toEqual(["innings 1", "innings 2", "batting i1"]);
});

it("saves everything else when one part needs fixing, and keeps an OG Bat with no batter", async () => {
  const d = blankSheet();
  d.header = { ...d.header, team_a_id: "a", team_b_id: "b" };
  d.innings[0].battingTeamId = "a";
  d.innings[1].battingTeamId = "b";
  d.innings[0].batting[9] = { ...d.innings[0].batting[9], player: player("ten") };
  d.innings[0].fow[0] = { score: "20", ogBat: "4", over: "" };
  d.innings[1].batting[4] = { ...d.innings[1].batting[4], player: player("five"), how: "caught" };
  d.innings[1].bowling[2] = { ...d.innings[1].bowling[2], player: player("ten") };
  m.roster.mockResolvedValue([]);
  m.create.mockResolvedValue("m1");
  m.innings.mockImplementation(async (_: string, inn: { innings_number: number }) => `i${inn.innings_number}`);
  m.batting.mockResolvedValue(undefined);
  m.summary.mockResolvedValue({ batting: [{ batting_position: 10, id: "e10" }] });
  const bad = { code: "LOCAL_VALIDATION", message: "x", details: { "entries.0.fielder_player_id": ["This dismissal needs a fielder."] }, retryable: false, needs_connection: false };
  const res = await saveSheet({
    run: async (fn) => { await fn(); return m.batting.mock.lastCall?.[0] === "i2" && !m.bowling.mock.calls.length ? bad : null; },
    matchId: null, draft: d, dirt: diff(blankSheet(), d), squads: [], teamName, keeperOnly, wicketTypes: new Set(["caught"]),
  });
  expect(Object.keys(res.failures).sort()).toEqual(["inn0.fow", "inn1.batting"]);
  expect(res.failures["inn0.fow"].error.details?.["entries.0.outgoing_batting_entry_id"]?.[0]).toBe("Wicket 1: there is no batter on line 4 yet.");
  expect(m.batting).toHaveBeenCalledWith("i1", [expect.objectContaining({ batting_position: 10 })]);
  expect(m.fow).toHaveBeenCalledWith("i1", [expect.objectContaining({ score: 20, outgoing_batting_entry_id: null })]);
  expect(m.bowling).toHaveBeenCalledWith("i2", [expect.objectContaining({ bowling_order: 3 })]);
});

it("saves nothing when a player is on the wrong side", async () => {
  const d = blankSheet();
  d.header = { ...d.header, team_a_id: "a", team_b_id: "b" };
  d.innings[0].battingTeamId = "a";
  d.innings[1].battingTeamId = "b";
  d.innings[0].bowling[0] = { ...d.innings[0].bowling[0], player: { id: "k", name: "kallu" } };
  m.roster.mockImplementation(async (id: string) => (id === "a" ? [{ player: { id: "k", name: "kallu" } }] : []));
  const res = await saveSheet({
    run: async (fn) => { await fn(); return null; },
    matchId: null, draft: d, dirt: diff(blankSheet(), d), squads: [], teamName, keeperOnly,
  });
  expect(res.failure?.key).toBe("squads");
  expect(res.failure?.error.message).toContain("kallu plays for bhide and cannot also play for mehta");
  expect(m.create).not.toHaveBeenCalled();
  expect(m.add).not.toHaveBeenCalled();
});
