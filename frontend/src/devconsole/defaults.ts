// Pre-filled argument examples for the developer console. Generic defaults
// come from the Go parameter types in catalog.json; a few methods get
// curated examples so the common flow runs with one click.

export interface Param {
  name: string;
  type: string;
}

export function defaultFor(type: string): unknown {
  if (type === "string") return "";
  if (type === "bool") return false;
  if (type === "int" || type === "int64") return 0;
  if (type.startsWith("[]")) return [];
  if (type.startsWith("map[")) return {};
  if (type === "query.ListQuery") return { q: "", filters: {}, sort: "", cursor: "", limit: 20 };
  return {};
}

const curated: Record<string, unknown[]> = {
  "DevService.StartProfile": ["Developer", false],
  "DevService.SeedFakeData": [],
  "MasterService.Create": ["ground", { name: "Green Park" }],
  "MasterService.List": ["ground", { limit: 20 }],
  "ReferenceService.All": [false],
  "ReferenceService.List": ["dismissal_types", false, ""],
  "PlayerService.Create": [
    { name: "Ravi Kumar", district_id: "", zone_id: null, player_type_id: "", batting_style_id: "", bowling_type_ids: [], age: 21, date_of_birth: null },
  ],
  "TeamService.Create": [{ team_name: "Kanpur XI", short_name: "KXI", zone_id: null, district_id: null }],
  "MatchService.Create": [{ tournament_id: "", team_a_id: "", team_b_id: "", match_date: "2026-12-10", overs_per_innings: 20 }],
  "MatchService.DashboardSummary": [{}],
  "SyncService.PendingChanges": ["", { limit: 50 }],
};

export function exampleArgs(service: string, method: string, params: Param[]): unknown[] {
  return curated[`${service}.${method}`] ?? params.map((p) => defaultFor(p.type));
}

const UUID = /[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/gi;

/** idsIn collects the distinct UUIDs in a result, for copy-paste. */
export function idsIn(value: unknown, limit = 12): string[] {
  const text = JSON.stringify(value) ?? "";
  return [...new Set(text.match(UUID) ?? [])].slice(0, limit);
}
