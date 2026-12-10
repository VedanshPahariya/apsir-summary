import { useMemo, useState } from "react";
import type { ColumnDef } from "@tanstack/react-table";
import { Plus, UserRound } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Combobox } from "@/components/common/combobox";
import { DataTable } from "@/components/common/data-table";
import { cleanParams, ExportMenu } from "@/components/common/export-menu";
import { ClearFilters, SearchBox, useUrlFilters } from "@/components/common/filters";
import { EmptyState, Page, PageHeader } from "@/components/common/page";
import { SimpleSelect } from "@/components/common/select";
import { SyncMark } from "@/components/common/status";
import { PlayerService, type Q } from "@/lib/api";
import { useKeysetList } from "@/lib/list";
import { toOptions, useReference, useTeamOptions } from "@/lib/refdata";
import { PlayerSheet } from "./PlayerSheet";

const keys = ["q", "district_id", "zone_id", "player_type_id", "batting_style_id", "bowling_type_id", "team_id"] as const;

export default function Players() {
  const { values: v, set, clear, active } = useUrlFilters(keys);
  const ref = useReference();
  const teams = useTeamOptions();
  const [edit, setEdit] = useState<{ open: boolean; id: string | null }>({ open: false, id: null });
  const { q, ...filters } = v;
  const list = useKeysetList(["players"], PlayerService.List, { q, filters, sort: "name" });

  const columns = useMemo<ColumnDef<Q.PlayerListItem, unknown>[]>(
    () => [
      {
        header: "Name",
        accessorKey: "display_name",
        cell: ({ row }) => (
          <div className="flex items-center gap-2">
            <span className="font-medium">{row.original.display_name}</span>
            <SyncMark state={row.original.sync_state} compact />
          </div>
        ),
      },
      { header: "District", accessorFn: (r) => r.district?.name ?? "—" },
      { header: "Zone", accessorFn: (r) => r.zone?.name ?? "—" },
      { header: "Type", accessorFn: (r) => r.player_type?.name ?? "—" },
      { header: "Batting style", accessorFn: (r) => r.batting_style?.name ?? "—" },
      { header: "Age", accessorFn: (r) => r.age ?? null, meta: { align: "right", width: "70px" } },
    ],
    [],
  );

  return (
    <Page>
      <PageHeader
        title="Players"
        description="Everyone registered on this device. Filter by district, zone, type or team."
        actions={
          <>
            <ExportMenu dataset="players" params={cleanParams(v)} />
            <Button size="sm" onClick={() => setEdit({ open: true, id: null })}>
              <Plus /> New player
            </Button>
          </>
        }
      />
      <DataTable
        columns={columns}
        data={list.items}
        loading={list.isLoading}
        error={list.error}
        onRetry={() => list.refetch()}
        hasMore={list.hasNextPage}
        loadingMore={list.isFetchingNextPage}
        onLoadMore={() => list.fetchNextPage()}
        onRowClick={(r) => setEdit({ open: true, id: r.id })}
        toolbar={
          <>
            <SearchBox value={v.q} onChange={(x) => set("q", x)} placeholder="Search players" />
            <Combobox className="w-44" options={toOptions(ref.data?.districts)} value={v.district_id} onChange={(x) => set("district_id", x)} placeholder="District" allLabel="All districts" />
            <SimpleSelect className="w-40" options={toOptions(ref.data?.zones)} value={v.zone_id} onChange={(x) => set("zone_id", x)} placeholder="Zone" noneLabel="All zones" />
            <SimpleSelect className="w-36" options={toOptions(ref.data?.player_types)} value={v.player_type_id} onChange={(x) => set("player_type_id", x)} placeholder="Type" noneLabel="All types" />
            <SimpleSelect className="w-44" options={toOptions(ref.data?.batting_styles)} value={v.batting_style_id} onChange={(x) => set("batting_style_id", x)} placeholder="Batting style" noneLabel="Any batting style" />
            <SimpleSelect className="w-48" options={toOptions(ref.data?.bowling_types)} value={v.bowling_type_id} onChange={(x) => set("bowling_type_id", x)} placeholder="Bowling type" noneLabel="Any bowling type" />
            <Combobox className="w-44" options={teams.data ?? []} value={v.team_id} onChange={(x) => set("team_id", x)} placeholder="Team" allLabel="All teams" />
            <ClearFilters active={active} onClear={clear} />
          </>
        }
        empty={
          <EmptyState
            icon={<UserRound className="size-8" />}
            title={active ? "No players match these filters" : "No players yet"}
            hint={active ? "Clear a filter to see more." : "Add players, then put them on team rosters."}
            action={!active && <Button onClick={() => setEdit({ open: true, id: null })}>New player</Button>}
          />
        }
      />
      <PlayerSheet id={edit.id} open={edit.open} onOpenChange={(o) => setEdit((e) => ({ ...e, open: o }))} />
    </Page>
  );
}
