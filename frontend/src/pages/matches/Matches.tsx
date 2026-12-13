import { useMemo, useState } from "react";
import { useNavigate } from "react-router";
import type { ColumnDef } from "@tanstack/react-table";
import { CalendarRange, Plus } from "lucide-react";
import { Button } from "@/components/ui/button";
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group";
import { Combobox } from "@/components/common/combobox";
import { DataTable } from "@/components/common/data-table";
import { cleanParams, ExportMenu } from "@/components/common/export-menu";
import { ClearFilters, DateRange, SearchBox, useUrlFilters } from "@/components/common/filters";
import { EmptyState, Page, PageHeader } from "@/components/common/page";
import { SimpleSelect } from "@/components/common/select";
import { MatchStatus, SyncMark } from "@/components/common/status";
import { MatchService, SyncService, type Q } from "@/lib/api";
import { formatDate } from "@/lib/format";
import { useKeysetList } from "@/lib/list";
import { useApi } from "@/lib/query";
import { toOptions, useReference, useTeamOptions, useTournamentOptions } from "@/lib/refdata";
import { NewMatchDialog } from "./NewMatch";

const keys = ["q", "tournament_id", "zone_id", "competition_category_id", "team_id", "status", "date_from", "date_to", "sort"] as const;

export default function Matches() {
  const nav = useNavigate();
  const { values: v, set, clear, active } = useUrlFilters(keys);
  const ref = useReference();
  const tournaments = useTournamentOptions();
  const teams = useTeamOptions();
  const [open, setOpen] = useState(false);
  const sync = useApi(["sync-status"], () => SyncService.Status());
  const noVisibleData = sync.data?.snapshot_status === "complete" && sync.data?.last_pulled_seq > 0 && (sync.data?.visible_counts?.matches ?? 0) === 0;
  const { q, sort, ...filters } = v;
  const list = useKeysetList(["matches"], MatchService.List, { q, filters, sort: sort || "-match_date" });

  const columns = useMemo<ColumnDef<Q.MatchListItem, unknown>[]>(
    () => [
      { header: "Date", accessorKey: "match_date", meta: { width: "120px" }, cell: ({ row }) => <span className="tabular">{formatDate(row.original.match_date)}</span> },
      {
        header: "Match",
        accessorFn: (r) => r.team_a.name + " vs " + r.team_b.name,
        cell: ({ row }) => (
          <div className="min-w-0">
            <div className="flex items-center gap-2 font-medium">
              {row.original.team_a.name} <span className="text-muted-foreground">vs</span> {row.original.team_b.name}
              <SyncMark state={row.original.sync_state} compact />
            </div>
            <div className="truncate text-xs text-muted-foreground">
              {row.original.tournament.name}
              {row.original.match_number ? ` · Match ${row.original.match_number}` : ""}
            </div>
          </div>
        ),
      },
      { header: "Status", accessorKey: "status", meta: { width: "150px" }, cell: ({ row }) => <MatchStatus status={row.original.status} /> },
      {
        header: "Result",
        accessorFn: (r) => r.winner?.name ?? r.result_type?.name ?? "",
        cell: ({ row }) =>
          row.original.winner ? (
            <span>
              <span className="font-medium">{row.original.winner.name}</span> <span className="text-muted-foreground">won</span>
            </span>
          ) : (
            <span className="text-muted-foreground">{row.original.result_type?.name ?? "—"}</span>
          ),
      },
    ],
    [],
  );

  return (
    <Page>
      <PageHeader
        title="Match Summary"
        description="Every match on this device, newest first."
        actions={
          <>
            <ExportMenu dataset="matches" params={cleanParams(v)} />
            <Button size="sm" onClick={() => setOpen(true)}>
              <Plus /> New match summary
            </Button>
          </>
        }
      />
      <div className="flex flex-wrap items-center gap-2">
        <ToggleGroup type="single" variant="outline" size="sm" value={v.status || "all"} onValueChange={(x) => set("status", !x || x === "all" ? null : x)}>
          <ToggleGroupItem value="all">All</ToggleGroupItem>
          <ToggleGroupItem value="draft">Draft</ToggleGroupItem>
          <ToggleGroupItem value="in_progress">In progress</ToggleGroupItem>
          <ToggleGroupItem value="completed">Completed</ToggleGroupItem>
          <ToggleGroupItem value="finalized">Finalized</ToggleGroupItem>
        </ToggleGroup>
      </div>
      <DataTable
        columns={columns}
        data={list.items}
        loading={list.isLoading}
        error={list.error}
        onRetry={() => list.refetch()}
        hasMore={list.hasNextPage}
        loadingMore={list.isFetchingNextPage}
        onLoadMore={() => list.fetchNextPage()}
        onRowClick={(r) => nav(`/matches/${r.id}`)}
        toolbar={
          <>
            <SearchBox value={v.q} onChange={(x) => set("q", x)} placeholder="Search team, tournament, match no." />
            <Combobox className="w-48" options={tournaments.data ?? []} value={v.tournament_id} onChange={(x) => set("tournament_id", x)} placeholder="Tournament" allLabel="All tournaments" />
            <Combobox className="w-40" options={teams.data ?? []} value={v.team_id} onChange={(x) => set("team_id", x)} placeholder="Team" allLabel="All teams" />
            <SimpleSelect className="w-36" options={toOptions(ref.data?.zones)} value={v.zone_id} onChange={(x) => set("zone_id", x)} placeholder="Zone" noneLabel="All zones" />
            <SimpleSelect className="w-40" options={toOptions(ref.data?.competition_categories)} value={v.competition_category_id} onChange={(x) => set("competition_category_id", x)} placeholder="Category" noneLabel="All categories" />
            <DateRange from={v.date_from} to={v.date_to} onChange={(a, b) => (set("date_from", a || null), set("date_to", b || null))} />
            <SimpleSelect className="w-36" options={[{ value: "-match_date", label: "Newest first" }, { value: "match_date", label: "Oldest first" }]} value={v.sort || "-match_date"} onChange={(x) => set("sort", x)} placeholder="Sort" />
            <ClearFilters active={active - (v.sort ? 1 : 0)} onClear={clear} />
          </>
        }
        empty={
          <EmptyState
            icon={<CalendarRange className="size-8" />}
            title={active ? "No matches match these filters" : "No matches yet"}
            hint={active ? "Clear a filter or widen the dates." : noVisibleData ? "The server download finished, but no match summaries are visible to this account yet. Ask the Super Admin to share records or grant access — see Sync & data." : "Create a match, choose the squads, then enter the scorecard."}
            action={!active && <Button onClick={() => setOpen(true)}>New match summary</Button>}
          />
        }
      />
      <NewMatchDialog open={open} onOpenChange={setOpen} />
    </Page>
  );
}
