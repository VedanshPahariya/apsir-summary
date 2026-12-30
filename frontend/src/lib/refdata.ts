import { useEffect, useState } from "react";
import { MasterService, ReferenceService, TeamService, type Q } from "./api";
import { useApi } from "./query";

/** useReference returns every reference list (active only by default). */
export function useReference(includeInactive = false) {
  return useApi(["reference", includeInactive], () => ReferenceService.All(includeInactive), { staleTime: 5 * 60_000 });
}

export interface Option {
  value: string;
  label: string;
  hint?: string;
}

export function toOptions(items: Q.RefItem[] | null | undefined): Option[] {
  return (items ?? []).map((i) => ({ value: i.id, label: i.name, hint: i.code || undefined }));
}

/** zoneForDistrict is the zone a player's form shows after its district
 *  changes: the new district's own zone, unless the zone on the form is one
 *  the previous district did not fill in. Turned-off zones are never offered. */
export function zoneForDistrict(ref: Pick<Q.ReferenceData, "districts" | "zones"> | undefined, from: string, to: string, zoneId: string | null): string | null {
  const zoneOf = (id: string) => {
    const z = ref?.districts?.find((d) => d.id === id)?.flags?.zone_id;
    return ref?.zones?.find((x) => x.id === z)?.id ?? null;
  };
  if (!to || (zoneId && zoneId !== zoneOf(from))) return zoneId;
  return zoneOf(to);
}

const bigList = { q: "", filters: {}, sort: "", cursor: "", limit: 200 };

export function useTournamentOptions() {
  return useApi(["opt-tournaments"], async () =>
    ((await MasterService.List("tournament", bigList)).items ?? []).map((m) => ({ value: m.id, label: m.name, hint: m.season ?? undefined })),
  );
}

export function useTeamOptions() {
  return useApi(["opt-teams"], async () => ((await TeamService.List(bigList)).items ?? []).map((t) => ({ value: t.id, label: t.team_name, hint: t.short_name ?? undefined })));
}

export function useMasterOptions(kind: string) {
  return useApi(["opt-master", kind], async () => ((await MasterService.List(kind, bigList)).items ?? []).map((m) => ({ value: m.id, label: m.name })));
}

/** normalizeExactName trims, collapses inner spaces and lowercases: the
 *  comparison behind exact-match reuse in type-to-create fields. Go applies
 *  the same normalization authoritatively. */
export function normalizeExactName(s: string): string {
  return s.trim().replace(/\s+/g, " ").toLowerCase();
}

/** displayName is a name as typed but trimmed with inner spaces collapsed. */
export function displayName(s: string): string {
  return s.trim().replace(/\s+/g, " ");
}

/** useDebouncedValue returns value after it settles for delay ms (250 ms
 *  matches SearchBox); used to debounce Db searches while typing. */
export function useDebouncedValue<T>(value: T, delay = 250): T {
  const [v, setV] = useState(value);
  useEffect(() => {
    const t = setTimeout(() => setV(value), delay);
    return () => clearTimeout(t);
  }, [value, delay]);
  return v;
}

/** mergeOptions unions option lists by value, first occurrence wins. */
export function mergeOptions(...lists: (Option[] | null | undefined)[]): Option[] {
  const seen = new Set<string>();
  const out: Option[] = [];
  for (const list of lists) {
    for (const o of list ?? []) {
      if (!seen.has(o.value)) {
        seen.add(o.value);
        out.push(o);
      }
    }
  }
  return out;
}

const searchList = (q: string) => ({ q, filters: {}, sort: "name", cursor: "", limit: 50 });

/** Debounced Db-backed search options for type-to-create fields, so filtering
 *  keeps working past the 200-record preload cap. q should already be the
 *  debounced text; an empty q disables the query. */
export function useTournamentSearch(q: string) {
  return useApi(
    ["opt-tournaments-q", q],
    async () => ((await MasterService.List("tournament", searchList(q))).items ?? []).map((m) => ({ value: m.id, label: m.name, hint: m.season ?? undefined })),
    { enabled: q.trim() !== "" },
  );
}

export function useTeamSearch(q: string) {
  return useApi(
    ["opt-teams-q", q],
    async () => ((await TeamService.List(searchList(q))).items ?? []).map((t) => ({ value: t.id, label: t.team_name, hint: t.short_name ?? undefined })),
    { enabled: q.trim() !== "" },
  );
}

export function useMasterSearch(kind: string, q: string) {
  return useApi(
    ["opt-master-q", kind, q],
    async () => ((await MasterService.List(kind, searchList(q))).items ?? []).map((m) => ({ value: m.id, label: m.name })),
    { enabled: q.trim() !== "" },
  );
}
