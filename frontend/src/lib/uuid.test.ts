import { describe, expect, it } from "vitest";
import { uuidv7 } from "./uuid";

const V7 = /^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/;

describe("uuidv7", () => {
  it("produces version-7 UUIDs", () => {
    for (let i = 0; i < 50; i++) expect(uuidv7()).toMatch(V7);
  });

  it("is unique across many generations", () => {
    const seen = new Set(Array.from({ length: 1000 }, () => uuidv7()));
    expect(seen.size).toBe(1000);
  });
});
