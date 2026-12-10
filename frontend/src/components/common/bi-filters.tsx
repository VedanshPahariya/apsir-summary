import { CalendarDays } from "lucide-react";
import { Combobox } from "./combobox";
import { ClearFilters, DateRange, useUrlFilters } from "./filters";
import { SimpleSelect } from "./select";
import type { R } from "@/lib/api";
import { toOptions, useReference, useTeamOptions, useTournamentOptions } from "@/lib/refdata";
import { formatDate } from "@/lib/format";

export const biKeys = ["tournament_id", "zone_id", "competition_category_id", "team_id", "date_from", "date_to"] as const;

/** useBIFilters keeps the shared report filters in the URL. */
export function useBIFilters() {
  const f = useUrlFilters(biKeys);
  const filters: R.Filters = { ...f.values };
  return { ...f, filters };
}

/** describeRange explains the time window shown (dashboard design rule). */
export function describeRange(f: R.Filters): string {
  if (f.date_from && f.date_to) return `${formatDate(f.date_from)} – ${formatDate(f.date_to)}`;
  if (f.date_from) return `From ${formatDate(f.date_from)}`;
  if (f.date_to) return `Up to ${formatDate(f.date_to)}`;
  return "All dates";
}

export function BIFilterBar({ state }: { state: ReturnType<typeof useBIFilters> }) {
  const { values: v, set, clear, active } = state;
  const ref = useReference();
  const tournaments = useTournamentOptions();
  const teams = useTeamOptions();
  const year = new Date().getFullYear();
  const presets = [
    { label: "This season", from: `${year}-01-01`, to: `${year}-12-31` },
    { label: "Last 30 days", from: new Date(Date.now() - 30 * 864e5).toISOString().slice(0, 10), to: "" },
  ];
  return (
    <div className="flex flex-wrap items-center gap-2 rounded-lg border bg-card p-2">
      <Combobox className="w-52" options={tournaments.data ?? []} value={v.tournament_id} onChange={(x) => set("tournament_id", x)} placeholder="All tournaments" allLabel="All tournaments" />
      <SimpleSelect className="w-40" options={toOptions(ref.data?.zones)} value={v.zone_id} onChange={(x) => set("zone_id", x)} placeholder="All zones" noneLabel="All zones" />
      <SimpleSelect className="w-44" options={toOptions(ref.data?.competition_categories)} value={v.competition_category_id} onChange={(x) => set("competition_category_id", x)} placeholder="All categories" noneLabel="All categories" />
      <Combobox className="w-44" options={teams.data ?? []} value={v.team_id} onChange={(x) => set("team_id", x)} placeholder="All teams" allLabel="All teams" />
      <DateRange from={v.date_from} to={v.date_to} onChange={(a, b) => (set("date_from", a || null), set("date_to", b || null))} />
      <SimpleSelect
        className="w-36"
        options={presets.map((p, i) => ({ value: String(i), label: p.label }))}
        value={null}
        onChange={(x) => {
          if (x === null) return;
          const p = presets[Number(x)];
          set("date_from", p.from);
          set("date_to", p.to || null);
        }}
        placeholder="Quick range"
      />
      <CalendarDays className="hidden size-4 text-muted-foreground" />
      <ClearFilters active={active} onClear={clear} />
    </div>
  );
}
