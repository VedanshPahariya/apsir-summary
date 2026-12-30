import { expect, it, vi } from "vitest";

const m = vi.hoisted(() => ({ roster: vi.fn(), create: vi.fn(), add: vi.fn() }));
vi.mock("@/lib/api", () => ({ TeamService: { Roster: m.roster, AddPlayers: m.add }, MatchService: { Create: m.create }, InningsService: {} }));

import { blankSheet, diff } from "./draft";
import { saveSheet } from "./save";

it("saves nothing when a player is on the wrong side", async () => {
  const d = blankSheet();
  d.header = { ...d.header, team_a_id: "a", team_b_id: "b" };
  d.innings[0].battingTeamId = "a";
  d.innings[1].battingTeamId = "b";
  d.innings[0].bowling[0] = { ...d.innings[0].bowling[0], player: { id: "k", name: "kallu" } };
  m.roster.mockImplementation(async (id: string) => (id === "a" ? [{ player: { id: "k", name: "kallu" } }] : []));
  const res = await saveSheet({
    run: async (fn) => { await fn(); return null; },
    matchId: null, draft: d, dirt: diff(blankSheet(), d), squads: [], teamName: (id) => ({ a: "bhide", b: "mehta" })[id] ?? id,
  });
  expect(res.failure?.key).toBe("squads");
  expect(res.failure?.error.message).toContain("kallu plays for bhide and cannot also play for mehta");
  expect(m.create).not.toHaveBeenCalled();
  expect(m.add).not.toHaveBeenCalled();
});
