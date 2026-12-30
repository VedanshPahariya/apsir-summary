import { useMemo, useState } from "react";
import type { ColumnDef } from "@tanstack/react-table";
import { Plus } from "lucide-react";
import { toast } from "sonner";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Checkbox } from "@/components/ui/checkbox";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Switch } from "@/components/ui/switch";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { DataTable } from "@/components/common/data-table";
import { Field, errorFor } from "@/components/common/field";
import { EmptyState, Page, PageHeader } from "@/components/common/page";
import { SimpleSelect } from "@/components/common/select";
import { AdminService, ReferenceService, type Q } from "@/lib/api";
import { useAction, useApi } from "@/lib/query";

type RefType = "zones" | "districts" | "competition_categories" | "player_types" | "batting_styles" | "bowling_types" | "dismissal_types" | "result_types";

const types: { key: RefType; label: string; flags: string[] }[] = [
  { key: "zones", label: "Zones", flags: [] },
  { key: "districts", label: "Districts", flags: [] },
  { key: "competition_categories", label: "Categories", flags: ["requires_zone"] },
  { key: "player_types", label: "Player types", flags: ["requires_batting_style", "requires_bowling_type"] },
  { key: "batting_styles", label: "Batting styles", flags: [] },
  { key: "bowling_types", label: "Bowling types", flags: [] },
  { key: "dismissal_types", label: "Dismissals", flags: ["is_out", "counts_as_wicket", "credited_to_bowler", "fielder_must_be_keeper"] },
  { key: "result_types", label: "Result types", flags: ["requires_winner", "allows_margin"] },
];

type Draft = { id?: string; name: string; code: string; sort_order: string; zone_id: string; family: string; bowler_rule: string; fielder_rule: string; flags: Record<string, boolean> };

/** Reference data (Super Admin): create, edit, activate, deactivate; never delete. */
export default function Reference() {
  const [type, setType] = useState<RefType>("zones");
  const ref = useApi(["ref-all"], () => ReferenceService.All(true));
  const [draft, setDraft] = useState<Draft | null>(null);
  const meta = types.find((t) => t.key === type)!;
  const rows: Q.RefItem[] = (ref.data?.[type] as Q.RefItem[] | null) ?? [];
  const zones = (ref.data?.zones ?? []).map((z) => ({ value: z.id, label: z.name }));
  const toggle = useAction((v: { id: string; active: boolean }) => AdminService.SetReferenceActive(type, v.id, v.active), { success: (_r) => "Saved" });
  const save = useAction(
    () => {
      const d = draft!;
      const fields: Record<string, unknown> = { ...d.flags };
      fields[type === "zones" ? "zone_name" : "name"] = d.name.trim();
      if (d.sort_order !== "") fields.sort_order = Number(d.sort_order);
      if (type === "districts") fields.zone_id = d.zone_id || null;
      if (type === "bowling_types" && d.family) fields.family = d.family;
      if (type === "dismissal_types") {
        if (d.bowler_rule) fields.bowler_rule = d.bowler_rule;
        if (d.fielder_rule) fields.fielder_rule = d.fielder_rule;
      }
      if (!d.id) fields.code = d.code.trim().toUpperCase();
      return d.id ? AdminService.UpdateReference(type, d.id, 0, fields) : AdminService.CreateReference(type, fields);
    },
    {
      onSuccess: (r) => {
        setDraft(null);
        if (r?.sync_error) toast.warning(`Saved on the server, but this computer has not received it yet: ${r.sync_error}`);
        else toast.success("Saved. Other devices receive it on their next sync.");
      },
    },
  );
  const cols = useMemo<ColumnDef<Q.RefItem, unknown>[]>(
    () => [
      { header: "Name", accessorKey: "name", cell: ({ row }) => <span className="font-medium">{row.original.name}</span> },
      { header: "Code", accessorKey: "code", cell: ({ row }) => <span className="font-mono text-xs">{row.original.code ?? ""}</span> },
      { header: "Order", accessorKey: "sort_order", cell: ({ row }) => <span className="tabular text-xs">{row.original.sort_order}</span>, meta: { width: "80px" } },
      {
        header: "Flags",
        id: "flags",
        enableSorting: false,
        cell: ({ row }) => (
          <span className="flex flex-wrap gap-1">
            {Object.entries(row.original.flags ?? {})
              .filter(([, v]) => v === true || (typeof v === "string" && v))
              .map(([k, v]) => (
                <Badge key={k} variant="outline" className="text-[10px]">
                  {k.replaceAll("_", " ")}
                  {typeof v === "string" ? `: ${v}` : ""}
                </Badge>
              ))}
          </span>
        ),
      },
      {
        header: "Active",
        id: "active",
        meta: { width: "90px" },
        cell: ({ row }) => <Switch checked={row.original.is_active} onCheckedChange={(v) => toggle.mutate({ id: row.original.id, active: v })} onClick={(e) => e.stopPropagation()} aria-label="Active" />,
      },
    ],
    [toggle],
  );
  const blank = (): Draft => ({ name: "", code: "", sort_order: "", zone_id: "", family: "", bowler_rule: "", fielder_rule: "", flags: {} });
  return (
    <Page>
      <PageHeader
        title="Reference data"
        description="Lists every form uses. Values are never deleted; deactivate one to hide it from new entries."
        actions={
          <Button size="sm" onClick={() => setDraft(blank())}>
            <Plus /> Add
          </Button>
        }
      />
      <Tabs value={type} onValueChange={(v) => setType(v as RefType)}>
        <TabsList className="flex-wrap">
          {types.map((t) => (
            <TabsTrigger key={t.key} value={t.key}>
              {t.label}
            </TabsTrigger>
          ))}
        </TabsList>
      </Tabs>
      <Card className="py-4">
        <CardContent className="px-4">
          <DataTable
            columns={cols}
            data={rows}
            loading={ref.isLoading}
            error={ref.error}
            dense
            onRowClick={(r) => {
              const f = (r.flags ?? {}) as Record<string, unknown>;
              const flags: Record<string, boolean> = {};
              for (const k of meta.flags) flags[k] = f[k] === true;
              setDraft({ id: r.id, name: r.name, code: r.code ?? "", sort_order: String(r.sort_order), zone_id: String(f.zone_id ?? ""), family: String(f.family ?? ""), bowler_rule: String(f.bowler_rule ?? ""), fielder_rule: String(f.fielder_rule ?? ""), flags });
            }}
            empty={<EmptyState title="No values yet." />}
          />
        </CardContent>
      </Card>
      <Dialog open={!!draft} onOpenChange={(o) => !o && setDraft(null)}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{draft?.id ? "Edit" : "Add"} {meta.label.toLowerCase().replace(/s$/, "")}</DialogTitle>
            <DialogDescription>The code cannot change after it is created.</DialogDescription>
          </DialogHeader>
          {draft && (
            <div className="grid gap-3">
              <Field label="Name" htmlFor="rn" error={errorFor(save.error, "name", "zone_name")} required>
                <Input id="rn" value={draft.name} onChange={(e) => setDraft({ ...draft, name: e.target.value })} />
              </Field>
              <div className="grid grid-cols-2 gap-3">
                <Field label="Code" htmlFor="rc" hint="Capital letters, digits and _" error={errorFor(save.error, "code")} required>
                  <Input id="rc" disabled={!!draft.id} value={draft.code} onChange={(e) => setDraft({ ...draft, code: e.target.value.toUpperCase().replace(/[^A-Z0-9_]/g, "") })} className="font-mono" />
                </Field>
                <Field label="Order" htmlFor="ro" error={errorFor(save.error, "sort_order")}>
                  <Input id="ro" inputMode="numeric" value={draft.sort_order} onChange={(e) => setDraft({ ...draft, sort_order: e.target.value.replace(/\D/g, "") })} />
                </Field>
              </div>
              {type === "districts" && (
                <Field label="Zone" htmlFor="rz">
                  <SimpleSelect id="rz" value={draft.zone_id} onChange={(v) => setDraft({ ...draft, zone_id: v ?? "" })} options={zones} placeholder="No zone" noneLabel="No zone" />
                </Field>
              )}
              {type === "bowling_types" && (
                <Field label="Family" htmlFor="rf">
                  <SimpleSelect id="rf" value={draft.family} onChange={(v) => setDraft({ ...draft, family: v ?? "" })} options={[{ value: "fast", label: "Fast / medium" }, { value: "spin", label: "Spin" }]} placeholder="Family" />
                </Field>
              )}
              {type === "dismissal_types" && (
                <div className="grid grid-cols-2 gap-3">
                  <Field label="Bowler" htmlFor="rb">
                    <SimpleSelect id="rb" value={draft.bowler_rule} onChange={(v) => setDraft({ ...draft, bowler_rule: v ?? "" })} options={[{ value: "required", label: "Required" }, { value: "forbidden", label: "Not allowed" }]} placeholder="Bowler rule" />
                  </Field>
                  <Field label="Fielder" htmlFor="rfi">
                    <SimpleSelect id="rfi" value={draft.fielder_rule} onChange={(v) => setDraft({ ...draft, fielder_rule: v ?? "" })} options={[{ value: "required", label: "Required" }, { value: "optional", label: "Optional" }, { value: "forbidden", label: "Not allowed" }]} placeholder="Fielder rule" />
                  </Field>
                </div>
              )}
              {meta.flags.map((fl) => (
                <label key={fl} className="flex items-center gap-2 text-sm">
                  <Checkbox checked={!!draft.flags[fl]} onCheckedChange={(v) => setDraft({ ...draft, flags: { ...draft.flags, [fl]: v === true } })} /> {fl.replaceAll("_", " ")}
                </label>
              ))}
              {save.error && !save.error.details && <p className="text-sm text-destructive">{save.error.message}</p>}
            </div>
          )}
          <DialogFooter>
            <Button onClick={() => save.mutate(undefined)} disabled={!draft?.name.trim() || (!draft?.id && !draft?.code) || save.isPending}>
              Save
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </Page>
  );
}
