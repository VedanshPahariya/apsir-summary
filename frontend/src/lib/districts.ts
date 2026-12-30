import { AdminService, ReferenceService, SyncService } from "./api";
import { toAppError, type AppError } from "./apperror";
import { displayName, normalizeExactName } from "./refdata";

const fail = (message: string): AppError => ({ code: "LOCAL_VALIDATION", message, retryable: false, needs_connection: false });

/** districtCode makes the upper-snake code reference data needs from a name:
 *  "Kanpur Dehat" → "KANPUR_DEHAT". Names without Latin letters or digits get
 *  a code from their characters, so they stay distinct. */
export function districtCode(name: string): string {
  const plain = name.normalize("NFKD").replace(/\p{M}/gu, "").toUpperCase().replace(/[^A-Z0-9]+/g, "_").replace(/^_+|_+$/g, "");
  if (plain) return plain.slice(0, 40);
  return ("D_" + Array.from(name, (c) => c.codePointAt(0)!.toString(16).toUpperCase()).join("")).slice(0, 40);
}

async function findDistrict(name: string) {
  const all = (await ReferenceService.List("districts", true, "")) ?? [];
  return all.find((d) => normalizeExactName(d.name) === normalizeExactName(name));
}

/**
 * addDistrict adds a district to the shared list on the server (Super Admin,
 * online) and returns its id once this computer has it, because a player can
 * only be saved against a district in the local database. An existing district
 * with the same name is reused. Throws an AppError.
 */
export async function addDistrict(typed: string, wait = (ms: number) => new Promise<void>((r) => setTimeout(r, ms))): Promise<string> {
  const name = displayName(typed);
  if (name.length < 2 || name.length > 80) throw fail("A district name must be between 2 and 80 characters.");
  const usable = async () => {
    const d = await findDistrict(name);
    if (d && !d.is_active) throw fail(`“${d.name}” is turned off. Turn it on again in Super Admin, Reference data.`);
    return d?.id;
  };
  const known = await usable();
  if (known) return known;
  let refused: AppError | null = null;
  try {
    await AdminService.CreateReference("districts", { name, code: districtCode(name), zone_id: null });
  } catch (e) {
    refused = toAppError(e);
    // Already on the server but not here yet: a sync brings it.
    if (refused.code !== "VALIDATION_FAILED") throw refused;
  }
  // CreateReference normally brings it here at once; if not, sync and look again.
  for (let i = 0; i < 4; i++) {
    const id = await usable();
    if (id) return id;
    if (i > 0) await wait(1000);
    await SyncService.SyncNow().catch(() => {});
  }
  const id = await usable();
  if (id) return id;
  if (refused) throw { ...refused, message: Object.values(refused.details ?? {}).flat()[0] ?? refused.message };
  throw fail(`“${name}” was added, but this computer has not received it yet. Choose it from the list after the next sync.`);
}
