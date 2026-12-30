import { describe, expect, it } from "vitest";
import { displayName, mergeOptions, normalizeExactName, zoneForDistrict } from "./refdata";

describe("normalizeExactName", () => {
  it("trims, collapses spaces and lowercases", () => {
    expect(normalizeExactName("  Green   Park ")).toBe("green park");
    expect(normalizeExactName("GREEN PARK")).toBe(normalizeExactName("green park"));
    expect(normalizeExactName("Kanpur XI")).not.toBe(normalizeExactName("Kanpur XI 2"));
  });
});

describe("displayName", () => {
  it("keeps case but normalizes whitespace", () => {
    expect(displayName("  Green   Park ")).toBe("Green Park");
  });
});

describe("mergeOptions", () => {
  it("unions by value without duplicates", () => {
    const a = [{ value: "1", label: "One" }];
    const b = [
      { value: "1", label: "One" },
      { value: "2", label: "Two" },
    ];
    expect(mergeOptions(a, b, undefined)).toEqual([
      { value: "1", label: "One" },
      { value: "2", label: "Two" },
    ]);
  });
});

describe("zoneForDistrict", () => {
  const item = (id: string, zone_id?: string) => ({ id, name: id, is_active: true, sort_order: 0, flags: { zone_id } });
  const ref = { zones: [item("west"), item("east")], districts: [item("etah", "west"), item("agra", "east"), item("plain"), item("old", "turned-off")] };
  it("fills in and follows the district's zone", () => {
    expect(zoneForDistrict(ref, "", "etah", null)).toBe("west");
    expect(zoneForDistrict(ref, "etah", "agra", "west")).toBe("east");
    expect(zoneForDistrict(ref, "etah", "plain", "west")).toBeNull();
  });
  it("keeps a zone the user or team chose", () => {
    expect(zoneForDistrict(ref, "etah", "agra", "north")).toBe("north");
    expect(zoneForDistrict(ref, "etah", "", "west")).toBe("west");
  });
  it("never picks a zone that is turned off", () => {
    expect(zoneForDistrict(ref, "", "old", null)).toBeNull();
  });
});
