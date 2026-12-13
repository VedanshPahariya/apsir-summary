import { useMemo, useState } from "react";
import type { ColumnDef } from "@tanstack/react-table";
import { Check, GitMerge, X } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { DataTable } from "@/components/common/data-table";
import { EmptyState, ErrorState, LoadingBlock, Page, PageHeader } from "@/components/common/page";
import { SimpleSelect } from "@/components/common/select";
import { AdminService, type API } from "@/lib/api";
import { formatDateTime } from "@/lib/format";
import { useKeysetList } from "@/lib/list";
import { useAction, useApi } from "@/lib/query";

const kinds: Record<string, string> = {
  match_locked: "Edited without the match lock",
  match_finalized: "Edited after finalizing",
  stale_base: "Edited an older version",
  field_overwrite: "Field overwritten",
  stale_delete: "Deleted an older version",
};

const show = (v: unknown) => (v === null || v === undefined ? "—" : typeof v === "object" ? JSON.stringify(v) : String(v));

/** Super Admin review queue (BE §8.6): oldest first, field-by-field diff. */
export default function Review() {
  const [status, setStatus] = useState("pending");
  const [open, setOpen] = useState<string | null>(null);
  const list = useKeysetList(["admin-conflicts"], (q) => AdminService.ConflictQueue(q), { q: "", filters: { status }, sort: "" }, 50);
  const cols = useMemo<ColumnDef<API.ConflictSummary, unknown>[]>(
    () => [
      { header: "Received", accessorKey: "created_at", cell: ({ row }) => <span className="tabular text-xs">{row.original.created_at ? formatDateTime(row.original.created_at) : ""}</span>, meta: { width: "160px" } },
      { header: "Record", accessorKey: "resource_type", cell: ({ row }) => <span className="text-xs">{row.original.resource_type.replaceAll("_", " ")}</span> },
      { header: "Why", accessorKey: "kind", cell: ({ row }) => <span className="text-xs">{kinds[row.original.kind] ?? row.original.kind}</span> },
      { header: "Versions", id: "ver", cell: ({ row }) => <span className="tabular text-xs">{row.original.base_version ?? "new"} → server {row.original.server_version ?? "—"}</span> },
      { header: "Status", accessorKey: "status", cell: ({ row }) => <Badge variant={row.original.status === "pending" ? "default" : "secondary"} className="capitalize">{row.original.status.replaceAll("_", " ")}</Badge> },
    ],
    [],
  );
  return (
    <Page>
      <PageHeader title="Review queue" description="Changes the server could not apply directly. Accept the user's version, keep the server's, or merge field by field." />
      <Card className="py-4">
        <CardContent className="space-y-3 px-4">
          <SimpleSelect
            className="w-56"
            value={status}
            onChange={(v) => setStatus(v ?? "")}
            placeholder="All"
            noneLabel="All"
            options={[
              { value: "pending", label: "Waiting for review" },
              { value: "accepted", label: "Accepted" },
              { value: "rejected", label: "Rejected" },
              { value: "merged", label: "Merged" },
              { value: "auto_resolved", label: "Merged automatically" },
            ]}
          />
          <DataTable columns={cols} data={list.items} loading={list.isLoading} error={list.error} hasMore={list.hasNextPage} onLoadMore={() => list.fetchNextPage()} loadingMore={list.isFetchingNextPage} onRowClick={(c) => setOpen(c.id)} dense empty={<EmptyState title="Nothing is waiting for review." />} />
        </CardContent>
      </Card>
      {open && <ConflictSheet id={open} onClose={() => setOpen(null)} />}
    </Page>
  );
}

function ConflictSheet({ id, onClose }: { id: string; onClose: () => void }) {
  const c = useApi(["admin-conflict", id], () => AdminService.Conflict(id));
  const [note, setNote] = useState("");
  const [pick, setPick] = useState<Record<string, boolean>>({});
  const resolve = useAction((action: string) => {
    const fields: Record<string, unknown> = {};
    if (action === "merge") for (const d of c.data?.diff ?? []) if (pick[d.field]) fields[d.field] = d.incoming;
    return AdminService.ResolveConflict(id, action, note, fields);
  }, { success: (r) => `Change ${r.status}`, onSuccess: onClose });
  const d = c.data;
  const pending = d?.status === "pending";
  return (
    <Sheet open onOpenChange={(o) => !o && onClose()}>
      <SheetContent className="w-full overflow-y-auto sm:max-w-2xl">
        <SheetHeader>
          <SheetTitle>{d ? `${d.resource_type.replaceAll("_", " ")} change` : "Change"}</SheetTitle>
          <SheetDescription>{d ? `${kinds[d.kind] ?? d.kind} · base version ${d.base_version ?? "new"}, server version ${d.server_version ?? "—"}` : ""}</SheetDescription>
        </SheetHeader>
        <div className="space-y-4 px-4 pb-6">
          {c.isLoading && <LoadingBlock rows={5} />}
          {c.error && <ErrorState error={c.error} retry={() => c.refetch()} />}
          {d && (
            <>
              <Table>
                <TableHeader>
                  <TableRow>
                    {pending && <TableHead className="w-10">Take</TableHead>}
                    <TableHead>Field</TableHead>
                    <TableHead>Submitted</TableHead>
                    <TableHead>On the server</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {(d.diff ?? []).map((r) => (
                    <TableRow key={r.field} className={r.same ? "text-muted-foreground" : ""}>
                      {pending && (
                        <TableCell>
                          <Checkbox disabled={r.same} checked={!!pick[r.field]} onCheckedChange={(v) => setPick((p) => ({ ...p, [r.field]: v === true }))} aria-label={`Take ${r.field}`} />
                        </TableCell>
                      )}
                      <TableCell className="font-medium">{r.field.replaceAll("_", " ")}</TableCell>
                      <TableCell className={r.same ? "" : "font-semibold text-amber-700 dark:text-amber-400"}>{show(r.incoming)}</TableCell>
                      <TableCell>{show(r.server)}</TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
              {d.resolution_note && <p className="text-sm">Note: {d.resolution_note}</p>}
              {pending && (
                <div className="space-y-3">
                  <Input placeholder="Note to the user (required to reject)" value={note} onChange={(e) => setNote(e.target.value)} />
                  <div className="flex flex-wrap gap-2">
                    <Button onClick={() => resolve.mutate("accept")} disabled={resolve.isPending}>
                      <Check /> Accept submitted
                    </Button>
                    <Button variant="outline" onClick={() => resolve.mutate("merge")} disabled={resolve.isPending || !Object.values(pick).some(Boolean)}>
                      <GitMerge /> Merge selected fields
                    </Button>
                    <Button variant="destructive" onClick={() => resolve.mutate("reject")} disabled={resolve.isPending || !note.trim()}>
                      <X /> Reject
                    </Button>
                  </div>
                  {resolve.error && <p className="text-sm text-destructive">{resolve.error.message}</p>}
                </div>
              )}
            </>
          )}
        </div>
      </SheetContent>
    </Sheet>
  );
}
