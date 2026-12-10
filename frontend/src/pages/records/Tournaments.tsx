import { useEffect, useMemo, useState } from "react";
import type { ColumnDef } from "@tanstack/react-table";
import { Plus, Trash2, Trophy } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Sheet, SheetContent, SheetDescription, SheetFooter, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import { Confirm } from "@/components/common/confirm";
import { DataTable } from "@/components/common/data-table";
import { cleanParams, ExportMenu } from "@/components/common/export-menu";
import { errorFor, Field, FormError } from "@/components/common/field";
import { ClearFilters, SearchBox, useUrlFilters } from "@/components/common/filters";
import { EmptyState, Page, PageHeader, Spinner } from "@/components/common/page";
import { SimpleSelect } from "@/components/common/select";
import { SyncMark } from "@/components/common/status";
import { MasterService, type C, type Q } from "@/lib/api";
import type { AppError } from "@/lib/apperror";
import { formatDate } from "@/lib/format";
import { useKeysetList } from "@/lib/list";
import { useAction } from "@/lib/query";
import { toOptions, useReference } from "@/lib/refdata";

const keys = ["q", "competition_category_id", "zone_id"] as const;
const blank: C.TournamentInput = { name: "", season: null, competition_category_id: "", zone_id: null, start_date: null, end_date: null };

function TournamentSheet({ row, open, onOpenChange }: { row: Q.MasterListItem | null; open: boolean; onOpenChange: (o: boolean) => void }) {
  const ref = useReference();
  const [f, setF] = useState<C.TournamentInput>(blank);
  const [err, setErr] = useState<AppError | null>(null);
  useEffect(() => {
    setErr(null);
    setF(
      row
        ? { name: row.name, season: row.season ?? null, competition_category_id: row.competition_category?.id ?? "", zone_id: row.zone?.id ?? null, start_date: row.start_date ?? null, end_date: row.end_date ?? null }
        : blank,
    );
  }, [row, open]);
  const cat = ref.data?.competition_categories?.find((c) => c.id === f.competition_category_id);
  const save = useAction(async (v: C.TournamentInput) => (row ? MasterService.UpdateTournament(row.id, v) : MasterService.CreateTournament(v)), {
    success: row ? "Tournament updated" : "Tournament created",
    onSuccess: () => onOpenChange(false),
    onError: setErr,
  });
  const del = useAction(() => MasterService.Delete("tournament", row!.id), { success: "Tournament deleted", onSuccess: () => onOpenChange(false) });
  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SheetContent className="sm:max-w-md">
        <SheetHeader>
          <SheetTitle>{row ? "Edit tournament" : "New tournament"}</SheetTitle>
          <SheetDescription>Zone tournaments need a zone; inter-district and inter-zonal ones do not.</SheetDescription>
        </SheetHeader>
        <form className="space-y-4 px-4" onSubmit={(e) => (e.preventDefault(), setErr(null), save.mutate(f))}>
          <FormError err={err} shown={Object.keys(blank)} />
          <Field label="Name" htmlFor="tn" error={errorFor(err, "name")} required>
            <Input id="tn" autoFocus value={f.name} onChange={(e) => setF({ ...f, name: e.target.value })} />
          </Field>
          <div className="grid grid-cols-2 gap-3">
            <Field label="Category" error={errorFor(err, "competition_category_id")} required>
              <SimpleSelect options={toOptions(ref.data?.competition_categories)} value={f.competition_category_id} onChange={(v) => setF({ ...f, competition_category_id: v ?? "" })} placeholder="Choose" invalid={!!errorFor(err, "competition_category_id")} />
            </Field>
            <Field label="Season" htmlFor="ts" error={errorFor(err, "season")}>
              <Input id="ts" value={f.season ?? ""} placeholder="2026-27" onChange={(e) => setF({ ...f, season: e.target.value || null })} />
            </Field>
          </div>
          <Field label="Zone" error={errorFor(err, "zone_id")} required={cat?.flags?.requires_zone === true}>
            <SimpleSelect options={toOptions(ref.data?.zones)} value={f.zone_id} onChange={(v) => setF({ ...f, zone_id: v })} placeholder="No zone" noneLabel="No zone" invalid={!!errorFor(err, "zone_id")} />
          </Field>
          <div className="grid grid-cols-2 gap-3">
            <Field label="Start date" htmlFor="tsd" error={errorFor(err, "start_date")}>
              <Input id="tsd" type="date" value={f.start_date ?? ""} onChange={(e) => setF({ ...f, start_date: e.target.value || null })} />
            </Field>
            <Field label="End date" htmlFor="ted" error={errorFor(err, "end_date")}>
              <Input id="ted" type="date" value={f.end_date ?? ""} min={f.start_date ?? undefined} onChange={(e) => setF({ ...f, end_date: e.target.value || null })} />
            </Field>
          </div>
          <SheetFooter className="flex-row justify-between px-0">
            {row ? (
              <Confirm trigger={<Button type="button" variant="ghost" className="text-destructive"><Trash2 /> Delete</Button>} title="Delete this tournament?" description="A tournament with matches cannot be deleted." action="Delete" onConfirm={() => del.mutate(undefined)} />
            ) : (
              <span />
            )}
            <Button type="submit" disabled={save.isPending}>
              {save.isPending && <Spinner />} {row ? "Save changes" : "Create tournament"}
            </Button>
          </SheetFooter>
        </form>
      </SheetContent>
    </Sheet>
  );
}

export default function Tournaments() {
  const { values: v, set, clear, active } = useUrlFilters(keys);
  const ref = useReference();
  const [edit, setEdit] = useState<{ open: boolean; row: Q.MasterListItem | null }>({ open: false, row: null });
  const { q, ...filters } = v;
  const list = useKeysetList(["masters", "tournament"], (lq) => MasterService.List("tournament", lq), { q, filters, sort: "name" });
  const columns = useMemo<ColumnDef<Q.MasterListItem, unknown>[]>(
    () => [
      { header: "Tournament", accessorKey: "name", cell: ({ row }) => <span className="font-medium">{row.original.name} <SyncMark state={row.original.sync_state} compact /></span> },
      { header: "Season", accessorFn: (r) => r.season ?? "—" },
      { header: "Category", accessorFn: (r) => r.competition_category?.name ?? "—" },
      { header: "Zone", accessorFn: (r) => r.zone?.name ?? "—" },
      { header: "Dates", accessorFn: (r) => r.start_date ?? "", cell: ({ row }) => (row.original.start_date ? `${formatDate(row.original.start_date)} – ${formatDate(row.original.end_date)}` : "—") },
    ],
    [],
  );
  return (
    <Page>
      <PageHeader
        title="Tournaments"
        description="Competitions matches belong to."
        actions={
          <>
            <ExportMenu dataset="masters" params={cleanParams({ ...v, kind: "tournament" })} />
            <Button size="sm" onClick={() => setEdit({ open: true, row: null })}>
              <Plus /> New tournament
            </Button>
          </>
        }
      />
      <DataTable
        columns={columns}
        data={list.items}
        loading={list.isLoading}
        error={list.error}
        hasMore={list.hasNextPage}
        onLoadMore={() => list.fetchNextPage()}
        loadingMore={list.isFetchingNextPage}
        onRowClick={(r) => setEdit({ open: true, row: r })}
        toolbar={
          <>
            <SearchBox value={v.q} onChange={(x) => set("q", x)} placeholder="Search tournaments" />
            <SimpleSelect className="w-44" options={toOptions(ref.data?.competition_categories)} value={v.competition_category_id} onChange={(x) => set("competition_category_id", x)} placeholder="Category" noneLabel="All categories" />
            <SimpleSelect className="w-40" options={toOptions(ref.data?.zones)} value={v.zone_id} onChange={(x) => set("zone_id", x)} placeholder="Zone" noneLabel="All zones" />
            <ClearFilters active={active} onClear={clear} />
          </>
        }
        empty={<EmptyState icon={<Trophy className="size-8" />} title={active ? "No tournaments match" : "No tournaments yet"} action={!active && <Button onClick={() => setEdit({ open: true, row: null })}>New tournament</Button>} />}
      />
      <TournamentSheet row={edit.row} open={edit.open} onOpenChange={(o) => setEdit((e) => ({ ...e, open: o }))} />
    </Page>
  );
}
