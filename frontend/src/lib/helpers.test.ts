import { describe, expect, it } from "vitest";
import { cleanParams } from "@/components/common/export-menu";
import { errorFor } from "@/components/common/field";
import { describeRange } from "@/components/common/bi-filters";
import { cellError, num } from "@/pages/matches/grid";

const blank = { tournament_id: "", zone_id: "", competition_category_id: "", team_id: "", date_from: "", date_to: "" };

describe("UI helpers", () => {
  it("cleanParams keeps only active filters for exports", () => {
    expect(cleanParams({ zone_id: "z1", team_id: "", q: null, min_innings: 0, sort: undefined })).toEqual({ zone_id: "z1", min_innings: "0" });
  });
  it("errorFor finds Go's message for a field or any path under it", () => {
    const e = { code: "LOCAL_VALIDATION", message: "x", retryable: false, needs_connection: false, details: { "bowling_type_ids.1": ["Must differ."] } };
    expect(errorFor(e, "bowling_type_ids")).toBe("Must differ.");
    expect(errorFor(e, "age")).toBeUndefined();
  });
  it("cellError maps entries.<i>.<field> to a grid cell", () => {
    expect(cellError({ "entries.3.runs": ["Too many boundaries."] }, "entries", 3, "runs")).toBe("Too many boundaries.");
    expect(cellError({ "entries.3.runs": ["x"] }, "entries", 2, "runs")).toBeUndefined();
  });
  it("num parses grid cells without inventing zeros", () => {
    expect(num("")).toBeNull();
    expect(num("12")).toBe(12);
  });
  it("describeRange states the time window", () => {
    expect(describeRange(blank)).toBe("All dates");
    expect(describeRange({ ...blank, date_from: "2026-01-01" })).toMatch(/^From /);
  });
});
