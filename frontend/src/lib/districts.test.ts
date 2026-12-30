import { beforeEach, describe, expect, it, vi } from "vitest";

const m = vi.hoisted(() => ({ list: vi.fn(), create: vi.fn(), sync: vi.fn() }));
vi.mock("./api", () => ({ ReferenceService: { List: m.list }, AdminService: { CreateReference: m.create }, SyncService: { SyncNow: m.sync } }));

import { addDistrict, districtCode } from "./districts";

const now = async () => {};
const row = (id: string, name: string, is_active = true) => ({ id, name, is_active, sort_order: 0 });

beforeEach(() => {
  vi.resetAllMocks();
  m.sync.mockResolvedValue(undefined);
  m.create.mockResolvedValue({});
});

describe("addDistrict", () => {
  it("creates the district and returns the id this computer received", async () => {
    m.list.mockResolvedValueOnce([row("1", "Agra")]).mockResolvedValue([row("1", "Agra"), row("2", "Kanpur Dehat")]);
    expect(await addDistrict("  Kanpur   Dehat ", now)).toBe("2");
    expect(m.create).toHaveBeenCalledWith("districts", { name: "Kanpur Dehat", code: "KANPUR_DEHAT", zone_id: null });
  });

  it("reuses an existing district whatever the case", async () => {
    m.list.mockResolvedValue([row("1", "Agra")]);
    expect(await addDistrict("AGRA", now)).toBe("1");
    expect(m.create).not.toHaveBeenCalled();
  });

  it("refuses a district that is turned off", async () => {
    m.list.mockResolvedValue([row("1", "Agra", false)]);
    await expect(addDistrict("Agra", now)).rejects.toMatchObject({ message: expect.stringContaining("turned off") });
    expect(m.create).not.toHaveBeenCalled();
  });

  it("syncs again when another sync was already running", async () => {
    m.list.mockResolvedValueOnce([]).mockResolvedValueOnce([]).mockResolvedValueOnce([]).mockResolvedValue([row("2", "Etah")]);
    expect(await addDistrict("Etah", now)).toBe("2");
    expect(m.sync).toHaveBeenCalledTimes(2);
  });

  it("uses a district the server already has", async () => {
    m.create.mockRejectedValue({ code: "VALIDATION_FAILED", message: "Invalid.", details: { name: ["Taken."] } });
    m.list.mockResolvedValueOnce([]).mockResolvedValueOnce([]).mockResolvedValue([row("2", "Etah")]);
    expect(await addDistrict("Etah", now)).toBe("2");
  });

  it("shows the server's reason, and stops at once when offline", async () => {
    m.list.mockResolvedValue([]);
    m.create.mockRejectedValue({ code: "VALIDATION_FAILED", message: "Invalid.", details: { code: ["The code is taken."] } });
    await expect(addDistrict("Etah", now)).rejects.toMatchObject({ message: "The code is taken." });
    m.sync.mockClear();
    m.create.mockRejectedValue({ code: "NEEDS_CONNECTION", message: "The server cannot be reached." });
    await expect(addDistrict("Etah", now)).rejects.toMatchObject({ code: "NEEDS_CONNECTION" });
    expect(m.sync).not.toHaveBeenCalled();
  });

  it("checks the length", async () => {
    await expect(addDistrict("K", now)).rejects.toMatchObject({ code: "LOCAL_VALIDATION" });
  });
});

it("districtCode is upper-snake for any name", () => {
  expect(districtCode("Kanpur Nagar (Rural)")).toBe("KANPUR_NAGAR_RURAL");
  expect(districtCode("एटा")).toMatch(/^D_[0-9A-F]+$/);
});
