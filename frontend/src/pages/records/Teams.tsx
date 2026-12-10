import { useMemo, useState } from "react";
import { useNavigate } from "react-router";
import type { ColumnDef } from "@tanstack/react-table";
import { Plus, Users } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Combobox } from "@/components/common/combobox";
import { DataTable } from "@/components/common/data-table";
import { cleanParams, ExportMenu } from "@/components/common/export-menu";
import { ClearFilters, SearchBox, useUrlFilters } from "@/components/common/filters";
import { EmptyState, Page, PageHeader } from "@/components/common/page";
import { SimpleSelect } from "@/components/common/select";
import { SyncMark } from "@/components/common/status";
import { TeamService, type Q } from "@/lib/api";
import { useKeysetList } from "@/lib/list";
import { toOptions, useReference } from "@/lib/refdata";
import { TeamSheet } from "./TeamSheet";

const keys = ["q", "zone_id", "district_id"] as const;

export default function Teams() {
  const nav = useNavigate();
  const { values: v, set, clear, active } = useUrlFilters(keys);
  const ref = useReference();
  const [open, setOpen] = useState(false);
  const { q, ...filters } = v;
  const list = useKeysetList(["teams"], TeamService.List, { q, filters, sort: "name" });
  const columns = useMemo<ColumnDef<Q.TeamListItem, unknown>[]>(
    () => [
      {
        header: "Team",
        accessorKey: "team_name",
        cell: ({ row }) => (
          <div className="flex items-center gap-2">
            <span className="font-medium">{row.original.team_name}</span>
            {row.original.short_name && <span className="text-xs text-muted-foreground">{row.original.short_name}</span>}
            <SyncMark state={row.original.sync_state} compact />
          </div>
        ),
      },
      { header: "Zone", accessorFn: (r) => r.zone?.name ?? "—" },
      { header: "District", accessorFn: (r) => r.district?.name ?? "—" },
      {
        header: "Roster",
        accessorKey: "roster_count",
        meta: { align: "right", width: "120px" },
        cell: ({ row }) => <span className={row.original.roster_count >= 20 ? "text-warning" : undefined}>{row.original.roster_count} / 20</span>,
      },
    ],
    [],
  );
  return (
    <Page>
      <PageHeader
        title="Teams"
        description="Teams and their rosters (up to 20 players each)."
        actions={
          <>
            <ExportMenu dataset="teams" params={cleanParams(v)} />
            <Button size="sm" onClick={() => setOpen(true)}>
              <Plus /> New team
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
        onRowClick={(r) => nav(`/teams/${r.id}`)}
        toolbar={
          <>
            <SearchBox value={v.q} onChange={(x) => set("q", x)} placeholder="Search teams" />
            <SimpleSelect className="w-40" options={toOptions(ref.data?.zones)} value={v.zone_id} onChange={(x) => set("zone_id", x)} placeholder="Zone" noneLabel="All zones" />
            <Combobox className="w-44" options={toOptions(ref.data?.districts)} value={v.district_id} onChange={(x) => set("district_id", x)} placeholder="District" allLabel="All districts" />
            <ClearFilters active={active} onClear={clear} />
          </>
        }
        empty={<EmptyState icon={<Users className="size-8" />} title={active ? "No teams match" : "No teams yet"} action={!active && <Button onClick={() => setOpen(true)}>New team</Button>} />}
      />
      <TeamSheet team={null} open={open} onOpenChange={setOpen} onCreated={(id) => nav(`/teams/${id}`)} />
    </Page>
  );
}
