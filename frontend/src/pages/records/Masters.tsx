import { useEffect, useMemo, useState } from "react";
import type { ColumnDef } from "@tanstack/react-table";
import { Plus, Trash2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { Confirm } from "@/components/common/confirm";
import { DataTable } from "@/components/common/data-table";
import { cleanParams, ExportMenu } from "@/components/common/export-menu";
import { errorFor, Field } from "@/components/common/field";
import { SearchBox, useUrlFilters } from "@/components/common/filters";
import { EmptyState, Page, PageHeader, Spinner } from "@/components/common/page";
import { SyncMark } from "@/components/common/status";
import { MasterService, type Q } from "@/lib/api";
import type { AppError } from "@/lib/apperror";
import { useKeysetList } from "@/lib/list";
import { useAction } from "@/lib/query";

const kinds = [
  { kind: "ground", label: "Grounds", one: "ground" },
  { kind: "umpire", label: "Umpires", one: "umpire" },
  { kind: "referee", label: "Referees & observers", one: "referee" },
  { kind: "scorer", label: "Scorers", one: "scorer" },
] as const;

export default function Masters() {
  const { values: v, set } = useUrlFilters(["kind", "q"] as const);
  const kind = (v.kind || "ground") as (typeof kinds)[number]["kind"];
  const meta = kinds.find((k) => k.kind === kind)!;
  const list = useKeysetList(["masters", kind], (lq) => MasterService.List(kind, lq), { q: v.q, filters: {}, sort: "name" });
  const [edit, setEdit] = useState<{ open: boolean; row: Q.MasterListItem | null }>({ open: false, row: null });
  const [name, setName] = useState("");
  const [err, setErr] = useState<AppError | null>(null);
  useEffect(() => {
    setName(edit.row?.name ?? "");
    setErr(null);
  }, [edit]);
  const save = useAction(async (n: string) => (edit.row ? MasterService.Update(kind, edit.row.id, { name: n }) : MasterService.Create(kind, { name: n })), {
    success: edit.row ? "Saved" : `New ${meta.one} added`,
    onSuccess: () => setEdit({ open: false, row: null }),
    onError: setErr,
  });
  const del = useAction((id: string) => MasterService.Delete(kind, id), { success: "Deleted", onSuccess: () => setEdit({ open: false, row: null }) });
  const columns = useMemo<ColumnDef<Q.MasterListItem, unknown>[]>(
    () => [{ header: "Name", accessorKey: "name", cell: ({ row }) => <span className="font-medium">{row.original.name} <SyncMark state={row.original.sync_state} compact /></span> }],
    [],
  );
  return (
    <Page>
      <PageHeader
        title="Grounds & officials"
        description="Venues, umpires, match referees and scorers used on scorecards."
        actions={
          <>
            <ExportMenu dataset="masters" params={cleanParams({ kind, q: v.q })} />
            <Button size="sm" onClick={() => setEdit({ open: true, row: null })}>
              <Plus /> New {meta.one}
            </Button>
          </>
        }
      />
      <Tabs value={kind} onValueChange={(k) => set("kind", k)}>
        <TabsList>
          {kinds.map((k) => (
            <TabsTrigger key={k.kind} value={k.kind}>
              {k.label}
            </TabsTrigger>
          ))}
        </TabsList>
      </Tabs>
      <DataTable
        columns={columns}
        data={list.items}
        loading={list.isLoading}
        error={list.error}
        hasMore={list.hasNextPage}
        onLoadMore={() => list.fetchNextPage()}
        loadingMore={list.isFetchingNextPage}
        onRowClick={(r) => setEdit({ open: true, row: r })}
        toolbar={<SearchBox value={v.q} onChange={(x) => set("q", x)} placeholder={`Search ${meta.label.toLowerCase()}`} />}
        empty={<EmptyState title={`No ${meta.label.toLowerCase()} yet`} action={<Button onClick={() => setEdit({ open: true, row: null })}>New {meta.one}</Button>} />}
      />
      <Dialog open={edit.open} onOpenChange={(o) => setEdit((e) => ({ ...e, open: o }))}>
        <DialogContent className="sm:max-w-sm">
          <DialogHeader>
            <DialogTitle>{edit.row ? `Edit ${meta.one}` : `New ${meta.one}`}</DialogTitle>
            <DialogDescription>Names are trimmed; 2 to 120 characters.</DialogDescription>
          </DialogHeader>
          <form onSubmit={(e) => (e.preventDefault(), setErr(null), save.mutate(name))} className="space-y-4">
            <Field label="Name" htmlFor="mn" error={errorFor(err, "name") ?? (err && !err.details ? err.message : undefined)}>
              <Input id="mn" autoFocus value={name} onChange={(e) => setName(e.target.value)} />
            </Field>
            <DialogFooter className="sm:justify-between">
              {edit.row ? (
                <Confirm trigger={<Button type="button" variant="ghost" className="text-destructive"><Trash2 /> Delete</Button>} title={`Delete ${edit.row.name}?`} description="Records used by a match cannot be deleted." action="Delete" onConfirm={() => del.mutate(edit.row!.id)} />
              ) : (
                <span />
              )}
              <Button type="submit" disabled={save.isPending}>
                {save.isPending && <Spinner />} Save
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </Page>
  );
}
