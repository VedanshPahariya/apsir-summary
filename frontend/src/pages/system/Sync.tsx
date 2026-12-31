import { useEffect, useMemo } from "react";
import type { ColumnDef } from "@tanstack/react-table";
import { useQueryClient } from "@tanstack/react-query";
import { AlertTriangle, Cloud, CloudOff, CloudUpload, Loader2, RefreshCw, RotateCcw, Send, Trash2 } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Progress } from "@/components/ui/progress";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { Confirm } from "@/components/common/confirm";
import { DataTable } from "@/components/common/data-table";
import { useUrlFilters } from "@/components/common/filters";
import { EmptyState, Page, PageHeader } from "@/components/common/page";
import { Kpi } from "@/components/common/kpi";
import { SyncService, type Q } from "@/lib/api";
import { on } from "@/lib/events";
import { formatDateTime } from "@/lib/format";
import { useKeysetList } from "@/lib/list";
import { useAction, useApi } from "@/lib/query";

const resource: Record<string, string> = {
  tournaments: "Tournament", grounds: "Ground", umpires: "Umpire", referees: "Referee", scorers: "Scorer", players: "Player",
  player_bowling_types: "Player bowling type", teams: "Team", team_players: "Roster entry", matches: "Match", match_squads: "Squad entry",
  innings: "Innings", batting_entries: "Batting row", batting_milestones: "Batter milestone", bowling_entries: "Bowling row",
  fall_of_wickets: "Fall of wicket", innings_milestones: "Team milestone", innings_overs: "Over",
};

type View = "pending" | "failed" | "review" | "removed" | "merged" | "outcomes";

const outboxViews = {
  pending: { label: "Waiting to sync", fn: SyncService.PendingChanges, empty: "Nothing is waiting. Every change has been sent." },
  failed: { label: "Rejected", fn: SyncService.FailedChanges, empty: "No changes were rejected by the server." },
  review: { label: "Awaiting review", fn: SyncService.AwaitingReview, empty: "No changes are waiting for the Super Admin." },
  removed: { label: "Access removed", fn: SyncService.AccessRemoved, empty: "No changes lost access." },
} as const;

const conflictViews = {
  merged: { label: "Merged", fn: SyncService.MergedChanges, empty: "No edits were merged with someone else's." },
  outcomes: { label: "Review outcomes", fn: SyncService.ReviewOutcomes, empty: "The Super Admin has not decided on any of your changes yet." },
} as const;

const states: Record<string, { label: string; hint: string; icon: typeof Cloud; tone: string }> = {
  synced: { label: "Up to date", hint: "Every change has reached the server.", icon: Cloud, tone: "text-success" },
  syncing: { label: "Syncing", hint: "Sending and receiving changes.", icon: RefreshCw, tone: "text-primary" },
  pending: { label: "Waiting", hint: "Changes will be sent in a moment.", icon: CloudUpload, tone: "text-warning" },
  offline: { label: "Offline", hint: "The server cannot be reached. Changes stay on this computer.", icon: CloudOff, tone: "text-muted-foreground" },
  conflict: { label: "Needs attention", hint: "Some changes were rejected or wait for review.", icon: AlertTriangle, tone: "text-warning" },
  failed: { label: "Sync failed", hint: "The last sync stopped with an error; it retries automatically.", icon: AlertTriangle, tone: "text-destructive" },
  upgrade_required: { label: "Update required", hint: "Install the newer version to sync. Local work continues.", icon: AlertTriangle, tone: "text-destructive" },
};

function errorText(o: Q.OutboxItem): string {
  const d = (o.error_details ?? null) as { message?: string; details?: Record<string, string[]> } | null;
  const field = d?.details ? Object.values(d.details).flat()[0] : undefined;
  return field || d?.message || (o.error_code ? o.error_code.replaceAll("_", " ").toLowerCase() : "");
}

export default function Sync() {
  const { values, set } = useUrlFilters(["view"] as const);
  const view = (values.view || "pending") as View;
  const qc = useQueryClient();
  const st = useApi(["sync-status"], () => SyncService.Status());
  useEffect(() => on("sync:state", () => qc.invalidateQueries({ queryKey: ["sync-status"] })), [qc]);
  const isOutbox = view in outboxViews;
  const outbox = useKeysetList(["outbox", view], (q) => (isOutbox ? outboxViews[view as keyof typeof outboxViews].fn("", q) : Promise.resolve({ items: [], next_cursor: "", has_more: false })), {
    q: "",
    filters: {},
    sort: "",
  });
  const conflicts = useKeysetList(["conflicts", view], (q) => (!isOutbox ? conflictViews[view as keyof typeof conflictViews].fn("", q) : Promise.resolve({ items: [], next_cursor: "", has_more: false })), {
    q: "",
    filters: {},
    sort: "",
  });
  const syncNow = useAction(() => SyncService.SyncNow(), { success: "Sync finished" });
  const resync = useAction(() => SyncService.ResyncEverything(), { success: "A full download has started" });
  const discard = useAction((id: string) => SyncService.DiscardChange(id), { success: "Change discarded" });
  const resend = useAction((id: string) => SyncService.FixAndResend(id), { success: "Change queued again" });

  const outboxCols = useMemo<ColumnDef<Q.OutboxItem, unknown>[]>(
    () => [
      { header: "Changed", accessorKey: "client_changed_at", cell: ({ row }) => <span className="tabular text-xs">{formatDateTime(row.original.client_changed_at)}</span>, meta: { width: "160px" } },
      { header: "Record", accessorKey: "resource_type", cell: ({ row }) => resource[row.original.resource_type] ?? row.original.resource_type },
      { header: "Change", accessorKey: "op", cell: ({ row }) => <Badge variant="outline" className="capitalize">{row.original.op}</Badge> },
      {
        header: "Details",
        id: "details",
        enableSorting: false,
        cell: ({ row }) => {
          const o = row.original;
          if (o.status === "rejected" || o.error_code) return <span className="text-xs text-destructive">{errorText(o)}</span>;
          const f = (o.fields ?? {}) as Record<string, unknown>;
          const keys = Object.keys(f);
          return <span className="text-xs text-muted-foreground">{keys.slice(0, 5).map((k) => k.replaceAll("_", " ")).join(", ")}{keys.length > 5 ? ` +${keys.length - 5}` : ""}</span>;
        },
      },
      { header: "Status", accessorKey: "status", cell: ({ row }) => <span className="text-xs capitalize">{row.original.status.replaceAll("_", " ")}{row.original.attempts > 1 ? ` (${row.original.attempts} tries)` : ""}</span> },
      {
        header: "",
        id: "actions",
        enableSorting: false,
        meta: { width: "200px" },
        cell: ({ row }) => {
          const o = row.original;
          if (o.status !== "rejected" && o.status !== "access_removed") return null;
          return (
            <div className="flex justify-end gap-1">
              {o.status === "rejected" && (
                <Button size="sm" variant="outline" onClick={() => resend.mutate(o.mutation_id)}>
                  <Send /> Resend
                </Button>
              )}
              <Confirm
                trigger={
                  <Button size="sm" variant="ghost">
                    <Trash2 /> Discard
                  </Button>
                }
                title="Discard this change?"
                description="The record goes back to the version on the server. If the server never accepted it, the record and everything entered under it are removed from this computer. To keep the data, correct the scoresheet instead: saving it sends the match again."
                action="Discard"
                onConfirm={() => discard.mutate(o.mutation_id)}
              />
            </div>
          );
        },
      },
    ],
    [discard, resend],
  );
  const conflictCols = useMemo<ColumnDef<Q.ConflictItem, unknown>[]>(
    () => [
      { header: "When", accessorKey: "created_at", cell: ({ row }) => <span className="tabular text-xs">{formatDateTime(row.original.resolved_at ?? row.original.created_at ?? "")}</span>, meta: { width: "160px" } },
      { header: "Record", accessorKey: "resource_type", cell: ({ row }) => resource[row.original.resource_type] ?? row.original.resource_type },
      { header: "Reason", accessorKey: "kind", cell: ({ row }) => <span className="text-xs">{row.original.kind.replaceAll("_", " ")}</span> },
      { header: "Outcome", accessorKey: "status", cell: ({ row }) => <Badge variant={row.original.status === "rejected" ? "destructive" : "secondary"} className="capitalize">{row.original.status.replaceAll("_", " ")}</Badge> },
      { header: "Note", id: "note", enableSorting: false, cell: ({ row }) => <span className="text-xs text-muted-foreground">{row.original.resolution_note ?? ""}</span> },
    ],
    [],
  );

  const s = states[st.data?.state ?? "offline"] ?? states.offline;
  const Icon = s.icon;
  const snap = st.data?.snapshot_progress;
  return (
    <Page>
      <PageHeader
        title="Sync & data"
        description="Everything you enter is saved on this computer first, then sent to the UPCA server when connected."
        actions={
          <div className="flex gap-2">
            <Confirm
              trigger={
                <Button variant="outline" size="sm">
                  <RotateCcw /> Download everything again
                </Button>
              }
              title="Download everything again?"
              description="The app downloads all records you can see from the server. Unsent changes are kept and the app stays usable."
              action="Start download"
              destructive={false}
              onConfirm={() => resync.mutate(undefined)}
            />
            <Button size="sm" onClick={() => syncNow.mutate(undefined)} disabled={syncNow.isPending}>
              {syncNow.isPending ? <Loader2 className="animate-spin" /> : <RefreshCw />} Sync now
            </Button>
          </div>
        }
      />
      <div className="grid gap-3 md:grid-cols-4">
        <Card className="gap-1 px-4 py-3 md:col-span-1">
          <div className="text-xs font-medium text-muted-foreground">Connection</div>
          <div className={`flex items-center gap-2 text-lg font-semibold ${s.tone}`}>
            <Icon className={`size-5 ${st.data?.state === "syncing" ? "animate-spin" : ""}`} /> {s.label}
          </div>
          <div className="text-xs text-muted-foreground">{st.data?.upgrade_message || s.hint}</div>
          {snap && (
            <div className="mt-2 space-y-1">
              <Progress value={snap.rows_total > 0 ? (100 * snap.rows_done) / snap.rows_total : (100 * snap.types_done) / Math.max(snap.types_total, 1)} />
              <div className="text-xs text-muted-foreground">
                First download: {snap.types_done} of {snap.types_total} kinds of records
              </div>
            </div>
          )}
        </Card>
        <Kpi label="Waiting to sync" value={<span className="flex items-center gap-2">{st.data?.pending_count ?? 0}<CloudUpload className="size-4 text-muted-foreground" /></span>} context="Saved safely on this computer" loading={st.isLoading} />
        <Kpi label="Awaiting review" value={st.data?.review_count ?? 0} loading={st.isLoading} context="Sent to the Super Admin" />
        <Kpi label="Rejected" value={st.data?.failed_count ?? 0} loading={st.isLoading} context={st.data?.last_success_at ? `Last successful sync ${formatDateTime(st.data.last_success_at)}` : "Never synced"} />
      </div>
      <div className="grid gap-3 md:grid-cols-2">
        <Card className="gap-3 py-4">
          <CardHeader className="px-4">
            <CardTitle className="text-sm">Waiting to upload, by kind</CardTitle>
            <CardDescription className="text-xs">
              {st.data?.last_push_at ? `Last sent ${formatDateTime(st.data.last_push_at)}` : "Nothing sent yet"}
              {st.data?.last_pull_at ? `. Last received ${formatDateTime(st.data.last_pull_at)}` : ""}
              {st.data?.last_error_code ? `. Last error ${st.data.last_error_code.replaceAll("_", " ").toLowerCase()}` : ""}
            </CardDescription>
          </CardHeader>
          <CardContent className="px-4">
            {Object.keys(st.data?.pending_by_resource ?? {}).length === 0 ? (
              <p className="text-sm text-muted-foreground">Nothing is waiting — every change has been sent to the server.</p>
            ) : (
              <div className="flex flex-wrap gap-1.5">
                {Object.entries(st.data?.pending_by_resource ?? {}).map(([kind, n]) => (
                  <Badge key={kind} variant="secondary">
                    {resource[kind] ?? kind}: {n}
                  </Badge>
                ))}
              </div>
            )}
          </CardContent>
        </Card>
        <Card className="gap-3 py-4">
          <CardHeader className="px-4">
            <CardTitle className="text-sm">Visible on this device</CardTitle>
            <CardDescription className="text-xs">Records this account can see. The server only sends records you own or that were shared with you.</CardDescription>
          </CardHeader>
          <CardContent className="px-4">
            {st.data?.snapshot_status === "complete" && Object.values(st.data?.visible_counts ?? {}).every((n) => n === 0) ? (
              <p className="text-sm text-muted-foreground">
                The download finished, but no records are visible to this account yet. Ask the Super Admin to share records or grant access.
              </p>
            ) : (
              <div className="flex flex-wrap gap-1.5">
                {Object.entries(st.data?.visible_counts ?? {}).map(([kind, n]) => (
                  <Badge key={kind} variant="outline">
                    {resource[kind] ?? kind}: {n}
                  </Badge>
                ))}
              </div>
            )}
          </CardContent>
        </Card>
      </div>
      {(st.data?.recent_failures?.length ?? 0) > 0 && (
        <Card className="gap-3 py-4">
          <CardHeader className="px-4">
            <CardTitle className="text-sm">Recent sync failures</CardTitle>
            <CardDescription className="text-xs">Transport problems during sending or receiving. Changes stay on this computer and retry automatically.</CardDescription>
          </CardHeader>
          <CardContent className="space-y-1.5 px-4">
            {(st.data?.recent_failures ?? []).map((f, i) => (
              <div key={i} className="flex flex-wrap items-baseline gap-x-2 text-sm">
                <span className="tabular text-xs text-muted-foreground">{formatDateTime(f.occurred_at)}</span>
                <span className="capitalize">{f.phase}</span>
                <span className="text-xs text-destructive">
                  {f.error_code.replaceAll("_", " ").toLowerCase()}
                  {f.http_status ? ` (HTTP ${f.http_status})` : ""}
                </span>
                <span className="text-xs text-muted-foreground">{f.message}</span>
              </div>
            ))}
          </CardContent>
        </Card>
      )}
      <Card className="gap-3 py-4">
        <CardHeader className="px-4">
          <CardTitle className="text-sm">Changes</CardTitle>
          <CardDescription className="text-xs">One line per record; several edits to the same record are combined before sending.</CardDescription>
        </CardHeader>
        <CardContent className="space-y-3 px-4">
          <Tabs value={view} onValueChange={(v) => set("view", v)}>
            <TabsList>
              {Object.entries(outboxViews).map(([k, v]) => (
                <TabsTrigger key={k} value={k}>
                  {v.label}
                </TabsTrigger>
              ))}
              {Object.entries(conflictViews).map(([k, v]) => (
                <TabsTrigger key={k} value={k}>
                  {v.label}
                </TabsTrigger>
              ))}
            </TabsList>
          </Tabs>
          {isOutbox ? (
            <DataTable columns={outboxCols} data={outbox.items} loading={outbox.isLoading} error={outbox.error} hasMore={outbox.hasNextPage} onLoadMore={() => outbox.fetchNextPage()} loadingMore={outbox.isFetchingNextPage} dense empty={<EmptyState title={outboxViews[view as keyof typeof outboxViews].empty} />} />
          ) : (
            <DataTable columns={conflictCols} data={conflicts.items} loading={conflicts.isLoading} error={conflicts.error} hasMore={conflicts.hasNextPage} onLoadMore={() => conflicts.fetchNextPage()} loadingMore={conflicts.isFetchingNextPage} dense empty={<EmptyState title={conflictViews[view as keyof typeof conflictViews].empty} />} />
          )}
        </CardContent>
      </Card>
    </Page>
  );
}
