import { useMemo } from "react";
import type { ColumnDef } from "@tanstack/react-table";
import { CloudOff, CloudUpload } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { DataTable } from "@/components/common/data-table";
import { useUrlFilters } from "@/components/common/filters";
import { EmptyState, Page, PageHeader } from "@/components/common/page";
import { Kpi } from "@/components/common/kpi";
import { SyncService, type Q } from "@/lib/api";
import { formatDateTime } from "@/lib/format";
import { useKeysetList } from "@/lib/list";
import { useApi } from "@/lib/query";

const resource: Record<string, string> = {
  tournaments: "Tournament", grounds: "Ground", umpires: "Umpire", referees: "Referee", scorers: "Scorer", players: "Player",
  player_bowling_types: "Player bowling type", teams: "Team", team_players: "Roster entry", matches: "Match", match_squads: "Squad entry",
  innings: "Innings", batting_entries: "Batting row", batting_milestones: "Batter milestone", bowling_entries: "Bowling row",
  fall_of_wickets: "Fall of wicket", innings_milestones: "Team milestone", innings_overs: "Over",
};

const views = {
  pending: { label: "Waiting to sync", fn: SyncService.PendingChanges, empty: "Nothing is waiting. Every change has been sent." },
  failed: { label: "Rejected", fn: SyncService.FailedChanges, empty: "No changes were rejected by the server." },
  review: { label: "Awaiting review", fn: SyncService.AwaitingReview, empty: "No changes are waiting for the Super Admin." },
  removed: { label: "Access removed", fn: SyncService.AccessRemoved, empty: "No changes lost access." },
} as const;

export default function Sync() {
  const { values, set } = useUrlFilters(["view"] as const);
  const view = (values.view || "pending") as keyof typeof views;
  const st = useApi(["sync-status"], () => SyncService.Status());
  const list = useKeysetList(["outbox", view], (q) => views[view].fn("", q), { q: "", filters: {}, sort: "" });
  const cols = useMemo<ColumnDef<Q.OutboxItem, unknown>[]>(
    () => [
      { header: "Changed", accessorKey: "client_changed_at", cell: ({ row }) => <span className="tabular text-xs">{formatDateTime(row.original.client_changed_at)}</span>, meta: { width: "170px" } },
      { header: "Record", accessorKey: "resource_type", cell: ({ row }) => resource[row.original.resource_type] ?? row.original.resource_type },
      { header: "Change", accessorKey: "op", cell: ({ row }) => <Badge variant="outline" className="capitalize">{row.original.op}</Badge> },
      {
        header: "Fields",
        id: "fields",
        enableSorting: false,
        cell: ({ row }) => {
          const f = (row.original.fields ?? {}) as Record<string, unknown>;
          const keys = Object.keys(f);
          return <span className="text-xs text-muted-foreground">{keys.slice(0, 5).map((k) => k.replaceAll("_", " ")).join(", ")}{keys.length > 5 ? ` +${keys.length - 5}` : ""}</span>;
        },
      },
      { header: "Status", accessorKey: "status", cell: ({ row }) => <span className="text-xs capitalize">{row.original.status.replaceAll("_", " ")}</span> },
    ],
    [],
  );
  return (
    <Page>
      <PageHeader title="Sync & data" description="Everything you enter is saved on this computer first, then sent to the UPCA server when connected." />
      <div className="grid gap-3 md:grid-cols-4">
        <Card className="gap-1 px-4 py-3 md:col-span-1">
          <div className="text-xs font-medium text-muted-foreground">Connection</div>
          <div className="flex items-center gap-2 text-lg font-semibold">
            <CloudOff className="size-5 text-muted-foreground" /> Offline
          </div>
          <div className="text-xs text-muted-foreground">The server connection is not set up yet.</div>
        </Card>
        <Kpi label="Waiting to sync" value={<span className="flex items-center gap-2">{st.data?.pending_count ?? 0}<CloudUpload className="size-4 text-muted-foreground" /></span>} context="Saved safely on this computer" loading={st.isLoading} />
        <Kpi label="Awaiting review" value={st.data?.review_count ?? 0} loading={st.isLoading} context="Sent to the Super Admin" />
        <Kpi label="Rejected" value={st.data?.failed_count ?? 0} loading={st.isLoading} context={st.data?.last_success_at ? `Last sync ${formatDateTime(st.data.last_success_at)}` : "Never synced"} />
      </div>
      <Card className="gap-3 py-4">
        <CardHeader className="px-4">
          <CardTitle className="text-sm">Changes</CardTitle>
          <CardDescription className="text-xs">One line per record; several edits to the same record are combined before sending.</CardDescription>
        </CardHeader>
        <CardContent className="space-y-3 px-4">
          <Tabs value={view} onValueChange={(v) => set("view", v)}>
            <TabsList>
              {Object.entries(views).map(([k, v]) => (
                <TabsTrigger key={k} value={k}>
                  {v.label}
                </TabsTrigger>
              ))}
            </TabsList>
          </Tabs>
          <DataTable columns={cols} data={list.items} loading={list.isLoading} error={list.error} hasMore={list.hasNextPage} onLoadMore={() => list.fetchNextPage()} loadingMore={list.isFetchingNextPage} dense empty={<EmptyState title={views[view].empty} />} />
        </CardContent>
      </Card>
    </Page>
  );
}
