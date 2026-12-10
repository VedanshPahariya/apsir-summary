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
