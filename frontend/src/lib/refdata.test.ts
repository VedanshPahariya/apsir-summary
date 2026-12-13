import { describe, expect, it } from "vitest";
import { displayName, mergeOptions, normalizeExactName } from "./refdata";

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
