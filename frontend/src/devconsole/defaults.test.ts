import { describe, expect, it } from "vitest";
import catalog from "./catalog.json";
import { defaultFor, exampleArgs, idsIn } from "./defaults";

describe("D10T3S1 developer console defaults", () => {
  it("has an argument list matching every method's parameters", () => {
    for (const m of catalog) {
      const args = exampleArgs(m.service, m.name, m.params);
      expect(args.length, `${m.service}.${m.name}`).toBe(m.params.length);
    }
  });
  it("maps Go types to JSON defaults", () => {
    expect(defaultFor("string")).toBe("");
    expect(defaultFor("[]string")).toEqual([]);
    expect(defaultFor("query.ListQuery")).toMatchObject({ limit: 20 });
  });
  it("extracts ids from results", () => {
    expect(idsIn({ id: "0193b5e8-7c1a-7f00-8000-0000000000aa", x: ["0193b5e8-7c1a-7f00-8000-0000000000aa"] })).toEqual([
      "0193b5e8-7c1a-7f00-8000-0000000000aa",
    ]);
  });
});
