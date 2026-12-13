import { useMemo, useState } from "react";
import type { ColumnDef } from "@tanstack/react-table";
import { EyeOff, Plus, RefreshCcw, Search } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Checkbox } from "@/components/ui/checkbox";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { Confirm } from "@/components/common/confirm";
import { DataTable } from "@/components/common/data-table";
import { Field, errorFor } from "@/components/common/field";
import { EmptyState, Page, PageHeader } from "@/components/common/page";
import { SimpleSelect } from "@/components/common/select";
import { AdminService, MasterService, ReferenceService, type API } from "@/lib/api";
import { formatDateTime } from "@/lib/format";
import { useKeysetList } from "@/lib/list";
import { useAction, useApi } from "@/lib/query";

const recordTypes = [
  { value: "matches", label: "Match" },
  { value: "tournaments", label: "Tournament" },
  { value: "teams", label: "Team" },
  { value: "players", label: "Player" },
  { value: "grounds", label: "Ground" },
  { value: "umpires", label: "Umpire" },
  { value: "referees", label: "Referee" },
  { value: "scorers", label: "Scorer" },
];

/** Users for pickers (first 200 accounts). */
function useUserOptions() {
  const users = useApi(["admin-users-all"], () => AdminService.Users({ q: "", filters: {}, sort: "", cursor: "", limit: 100 }));
  const opts = useMemo(() => (users.data?.items ?? []).map((u) => ({ value: u.id, label: `${u.name}${u.username ? ` (@${u.username})` : ""}` })), [users.data]);
  const name = (id: string) => opts.find((o) => o.value === id)?.label ?? id.slice(0, 8);
  return { opts, name };
}

function useScopeOptions() {
  const ref = useApi(["ref-all"], () => ReferenceService.All(true));
  const tours = useApi(["tournaments-all"], () => MasterService.List("tournament", { q: "", filters: {}, sort: "", cursor: "", limit: 200 }));
  return {
    zones: (ref.data?.zones ?? []).map((z) => ({ value: z.id, label: z.name })),
    tournaments: (tours.data?.items ?? []).map((t) => ({ value: t.id, label: t.name })),
  };
}

export default function Access() {
  const [tab, setTab] = useState("grants");
  return (
    <Page>
      <PageHeader
        title="Access"
        description="Who can see and edit what. Grants add access; hides remove one record from one user. The server decides; devices follow on their next sync."
      />
      <Tabs value={tab} onValueChange={setTab}>
        <TabsList>
          <TabsTrigger value="grants">Grants</TabsTrigger>
          <TabsTrigger value="hides">Hides</TabsTrigger>
          <TabsTrigger value="explain">Check access</TabsTrigger>
          <TabsTrigger value="ownership">Ownership</TabsTrigger>
        </TabsList>
      </Tabs>
      {tab === "grants" && <Grants />}
      {tab === "hides" && <Hides />}
      {tab === "explain" && <Explain />}
      {tab === "ownership" && <Ownership />}
    </Page>
  );
}

function Grants() {
  const { opts, name } = useUserOptions();
  const [user, setUser] = useState("");
  const [open, setOpen] = useState(false);
  const list = useKeysetList(["admin-grants"], (q) => AdminService.Grants(q), { q: "", filters: { user_id: user }, sort: "" }, 50);
  const revoke = useAction((id: string) => AdminService.RevokeGrant(id), { success: "Grant revoked" });
  const cols = useMemo<ColumnDef<API.Grant, unknown>[]>(
    () => [
      { header: "User", accessorKey: "user_id", cell: ({ row }) => name(row.original.user_id) },
      {
        header: "Scope",
        id: "scope",
        cell: ({ row }) => {
          const g = row.original;
          const target = g.scope_type === "record" ? `${g.resource_type} ${g.resource_id?.slice(0, 8)}` : g.scope_type === "zone" ? `zone ${g.zone_id?.slice(0, 8)}` : `tournament ${g.tournament_id?.slice(0, 8)}`;
          return (
            <span className="text-xs">
              <Badge variant="outline" className="mr-2 capitalize">
                {g.scope_type}
              </Badge>
              {target}
            </span>
          );
        },
      },
      { header: "Access", accessorKey: "access_level", cell: ({ row }) => <Badge variant={row.original.access_level === "edit" ? "default" : "secondary"}>{row.original.access_level}</Badge> },
      { header: "Expires", accessorKey: "expires_at", cell: ({ row }) => <span className="text-xs">{row.original.expires_at ? formatDateTime(row.original.expires_at) : "Never"}</span> },
      { header: "State", id: "state", cell: ({ row }) => (row.original.revoked_at ? <span className="text-xs text-muted-foreground">Revoked</span> : <span className="text-xs">Active</span>) },
      {
        header: "",
        id: "act",
        meta: { width: "110px" },
        cell: ({ row }) =>
          !row.original.revoked_at && (
            <Confirm trigger={<Button size="sm" variant="ghost">Revoke</Button>} title="Revoke this grant?" description="The user loses this access on their next sync." action="Revoke" onConfirm={() => revoke.mutate(row.original.id)} />
          ),
      },
    ],
    [name, revoke],
  );
  return (
    <Card className="py-4">
      <CardContent className="space-y-3 px-4">
        <div className="flex flex-wrap gap-2">
          <SimpleSelect className="w-72" value={user} onChange={(v) => setUser(v ?? "")} options={opts} placeholder="All users" noneLabel="All users" />
          <Button size="sm" className="ml-auto" onClick={() => setOpen(true)}>
            <Plus /> New grant
          </Button>
        </div>
        <DataTable columns={cols} data={list.items} loading={list.isLoading} error={list.error} hasMore={list.hasNextPage} onLoadMore={() => list.fetchNextPage()} loadingMore={list.isFetchingNextPage} dense empty={<EmptyState title="No grants." />} />
        <GrantDialog open={open} onClose={() => setOpen(false)} users={opts} />
      </CardContent>
    </Card>
  );
}

function GrantDialog({ open, onClose, users }: { open: boolean; onClose: () => void; users: { value: string; label: string }[] }) {
  const scopes = useScopeOptions();
  const [f, setF] = useState<{ user_id: string; scope_type: string; target: string; resource_type: string; access_level: string; expires_at: string; note: string }>({
    user_id: "",
    scope_type: "tournament",
    target: "",
    resource_type: "matches",
    access_level: "view",
    expires_at: "",
    note: "",
  });
  const save = useAction(
    () =>
      AdminService.CreateGrant({
        user_id: f.user_id,
        scope_type: f.scope_type,
        tournament_id: f.scope_type === "tournament" ? f.target : null,
        zone_id: f.scope_type === "zone" ? f.target : null,
        resource_type: f.scope_type === "record" ? f.resource_type : null,
        resource_id: f.scope_type === "record" ? f.target.trim() : null,
        access_level: f.access_level,
        expires_at: f.expires_at ? new Date(f.expires_at).toISOString() : null,
        note: f.note || null,
      }),
    { success: "Grant created", onSuccess: onClose },
  );
  return (
    <Dialog open={open} onOpenChange={(o) => !o && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>New grant</DialogTitle>
          <DialogDescription>Edit access never extends to records a match only depends on (teams, players, grounds).</DialogDescription>
        </DialogHeader>
        <div className="grid gap-3">
          <Field label="User" htmlFor="gu" error={errorFor(save.error, "user_id")}>
            <SimpleSelect id="gu" value={f.user_id} onChange={(v) => setF({ ...f, user_id: v ?? "" })} options={users} placeholder="Choose a user" />
          </Field>
          <div className="grid grid-cols-2 gap-3">
            <Field label="Scope" htmlFor="gs">
              <SimpleSelect
                id="gs"
                value={f.scope_type}
                onChange={(v) => setF({ ...f, scope_type: v ?? "tournament", target: "" })}
                options={[
                  { value: "tournament", label: "Tournament" },
                  { value: "zone", label: "Zone" },
                  { value: "record", label: "One record" },
                ]}
                placeholder="Scope"
              />
            </Field>
            <Field label="Access" htmlFor="ga">
              <SimpleSelect
                id="ga"
                value={f.access_level}
                onChange={(v) => setF({ ...f, access_level: v ?? "view" })}
                options={[
                  { value: "view", label: "View" },
                  { value: "edit", label: "Edit" },
                ]}
                placeholder="Access"
              />
            </Field>
          </div>
          {f.scope_type === "tournament" && (
            <Field label="Tournament" htmlFor="gt" error={errorFor(save.error, "tournament_id")}>
              <SimpleSelect id="gt" value={f.target} onChange={(v) => setF({ ...f, target: v ?? "" })} options={scopes.tournaments} placeholder="Choose a tournament" />
            </Field>
          )}
          {f.scope_type === "zone" && (
            <Field label="Zone" htmlFor="gz" error={errorFor(save.error, "zone_id")}>
              <SimpleSelect id="gz" value={f.target} onChange={(v) => setF({ ...f, target: v ?? "" })} options={scopes.zones} placeholder="Choose a zone" />
            </Field>
          )}
          {f.scope_type === "record" && (
            <div className="grid grid-cols-[150px_1fr] gap-3">
              <Field label="Record type" htmlFor="grt">
                <SimpleSelect id="grt" value={f.resource_type} onChange={(v) => setF({ ...f, resource_type: v ?? "matches" })} options={recordTypes} placeholder="Type" />
              </Field>
              <Field label="Record id" htmlFor="gri" hint="Copy it from the record's page." error={errorFor(save.error, "resource_id")}>
                <Input id="gri" value={f.target} onChange={(e) => setF({ ...f, target: e.target.value })} className="font-mono text-xs" />
              </Field>
            </div>
          )}
          <div className="grid grid-cols-2 gap-3">
            <Field label="Expires (optional)" htmlFor="ge" error={errorFor(save.error, "expires_at")}>
              <Input id="ge" type="datetime-local" value={f.expires_at} onChange={(e) => setF({ ...f, expires_at: e.target.value })} />
            </Field>
            <Field label="Note (optional)" htmlFor="gn">
              <Input id="gn" value={f.note} onChange={(e) => setF({ ...f, note: e.target.value })} />
            </Field>
          </div>
          {save.error && !save.error.details && <p className="text-sm text-destructive">{save.error.message}</p>}
        </div>
        <DialogFooter>
          <Button onClick={() => save.mutate(undefined)} disabled={!f.user_id || !f.target || save.isPending}>
            Create grant
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

function Hides() {
  const { opts, name } = useUserOptions();
  const [user, setUser] = useState("");
  const [open, setOpen] = useState(false);
  const [f, setF] = useState({ user_id: "", resource_type: "matches", resource_id: "", reason: "", cascade: false });
  const list = useKeysetList(["admin-blocks"], (q) => AdminService.Blocks(q), { q: "", filters: { user_id: user }, sort: "" }, 50);
  const lift = useAction((id: string) => AdminService.LiftBlock(id), { success: "Hide lifted" });
  const create = useAction(() => AdminService.CreateBlock({ ...f, reason: f.reason || null }), { success: "Record hidden", onSuccess: () => setOpen(false) });
  const cols = useMemo<ColumnDef<API.Block, unknown>[]>(
    () => [
      { header: "User", accessorKey: "user_id", cell: ({ row }) => name(row.original.user_id) },
      { header: "Record", id: "rec", cell: ({ row }) => <span className="text-xs">{row.original.resource_type} <span className="font-mono">{row.original.resource_id.slice(0, 8)}</span></span> },
      { header: "Reason", accessorKey: "reason", cell: ({ row }) => <span className="text-xs text-muted-foreground">{row.original.reason ?? ""}</span> },
      { header: "Hidden", accessorKey: "hidden_at", cell: ({ row }) => <span className="text-xs">{row.original.hidden_at ? formatDateTime(row.original.hidden_at) : ""}</span> },
      { header: "State", id: "st", cell: ({ row }) => (row.original.is_active ? <Badge variant="secondary">Active</Badge> : <span className="text-xs text-muted-foreground">Lifted</span>) },
      {
        header: "",
        id: "act",
        meta: { width: "90px" },
        cell: ({ row }) => row.original.is_active && <Confirm trigger={<Button size="sm" variant="ghost">Lift</Button>} title="Lift this hide?" description="The record becomes visible again if the user otherwise has access." action="Lift" destructive={false} onConfirm={() => lift.mutate(row.original.id)} />,
      },
    ],
    [name, lift],
  );
  return (
    <Card className="py-4">
      <CardContent className="space-y-3 px-4">
        <div className="flex flex-wrap gap-2">
          <SimpleSelect className="w-72" value={user} onChange={(v) => setUser(v ?? "")} options={opts} placeholder="All users" noneLabel="All users" />
          <Button size="sm" className="ml-auto" onClick={() => setOpen(true)}>
            <EyeOff /> Hide a record
          </Button>
        </div>
        <DataTable columns={cols} data={list.items} loading={list.isLoading} error={list.error} hasMore={list.hasNextPage} onLoadMore={() => list.fetchNextPage()} loadingMore={list.isFetchingNextPage} dense empty={<EmptyState title="Nothing is hidden." />} />
        <Dialog open={open} onOpenChange={setOpen}>
          <DialogContent>
            <DialogHeader>
              <DialogTitle>Hide a record from a user</DialogTitle>
              <DialogDescription>A hidden player, team or official still used by a visible match stays as a read-only name.</DialogDescription>
            </DialogHeader>
            <div className="grid gap-3">
              <Field label="User" htmlFor="hu">
                <SimpleSelect id="hu" value={f.user_id} onChange={(v) => setF({ ...f, user_id: v ?? "" })} options={opts} placeholder="Choose a user" />
              </Field>
              <div className="grid grid-cols-[150px_1fr] gap-3">
                <Field label="Record type" htmlFor="ht">
                  <SimpleSelect id="ht" value={f.resource_type} onChange={(v) => setF({ ...f, resource_type: v ?? "matches" })} options={recordTypes} placeholder="Type" />
                </Field>
                <Field label="Record id" htmlFor="hi" error={errorFor(create.error, "resource_id")}>
                  <Input id="hi" value={f.resource_id} onChange={(e) => setF({ ...f, resource_id: e.target.value.trim() })} className="font-mono text-xs" />
                </Field>
              </div>
              <Field label="Reason (optional)" htmlFor="hr">
                <Input id="hr" value={f.reason} onChange={(e) => setF({ ...f, reason: e.target.value })} />
              </Field>
              {f.resource_type === "tournaments" && (
                <label className="flex items-center gap-2 text-sm">
                  <Checkbox checked={f.cascade} onCheckedChange={(v) => setF({ ...f, cascade: v === true })} /> Also hide every match of this tournament
                </label>
              )}
              {create.error && !create.error.details && <p className="text-sm text-destructive">{create.error.message}</p>}
            </div>
            <DialogFooter>
              <Button onClick={() => create.mutate(undefined)} disabled={!f.user_id || !f.resource_id || create.isPending}>
                Hide
              </Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>
      </CardContent>
    </Card>
  );
}

function Explain() {
  const { opts } = useUserOptions();
  const [f, setF] = useState({ user: "", type: "matches", id: "" });
  const [result, setResult] = useState<Record<string, unknown> | null>(null);
  const check = useAction(() => AdminService.EffectiveAccess(f.user, f.type, f.id.trim()), { onSuccess: (r) => setResult(r as Record<string, unknown>) });
  const rebuild = useAction(() => AdminService.RebuildVisibility(f.user), { success: "Visibility is being rebuilt" });
  return (
    <Card>
      <CardHeader>
        <CardTitle className="text-base">Check a user's access to one record</CardTitle>
        <CardDescription>Shows what the server's rules say, including grants, hides and dependencies.</CardDescription>
      </CardHeader>
      <CardContent className="space-y-3">
        <div className="grid gap-3 md:grid-cols-[1fr_150px_1fr_auto]">
          <SimpleSelect value={f.user} onChange={(v) => setF({ ...f, user: v ?? "" })} options={opts} placeholder="User" />
          <SimpleSelect value={f.type} onChange={(v) => setF({ ...f, type: v ?? "matches" })} options={recordTypes} placeholder="Type" />
          <Input placeholder="Record id" value={f.id} onChange={(e) => setF({ ...f, id: e.target.value })} className="font-mono text-xs" />
          <Button onClick={() => check.mutate(undefined)} disabled={!f.user || !f.id || check.isPending}>
            <Search /> Check
          </Button>
        </div>
        {result && (
          <dl className="grid max-w-xl grid-cols-[180px_1fr] gap-1 rounded-md border p-3 text-sm">
            {Object.entries(result).map(([k, v]) => (
              <div key={k} className="contents">
                <dt className="text-muted-foreground">{k.replaceAll("_", " ")}</dt>
                <dd className="font-mono text-xs">{typeof v === "object" ? JSON.stringify(v) : String(v)}</dd>
              </div>
            ))}
          </dl>
        )}
        <div className="border-t pt-3">
          <Button variant="outline" size="sm" onClick={() => rebuild.mutate(undefined)} disabled={rebuild.isPending}>
            <RefreshCcw /> Rebuild visibility {f.user ? "for this user" : "for everyone"}
          </Button>
        </div>
      </CardContent>
    </Card>
  );
}

function Ownership() {
  const { opts } = useUserOptions();
  const [f, setF] = useState({ type: "teams", id: "", owner: "" });
  const move = useAction(() => AdminService.TransferOwnership(f.type, f.id.trim(), f.owner), { success: "Ownership transferred" });
  return (
    <Card>
      <CardHeader>
        <CardTitle className="text-base">Transfer ownership</CardTitle>
        <CardDescription>The new owner can edit the record; visibility is rebuilt for both users.</CardDescription>
      </CardHeader>
      <CardContent className="grid gap-3 md:grid-cols-[150px_1fr_1fr_auto]">
        <SimpleSelect value={f.type} onChange={(v) => setF({ ...f, type: v ?? "teams" })} options={recordTypes} placeholder="Type" />
        <Input placeholder="Record id" value={f.id} onChange={(e) => setF({ ...f, id: e.target.value })} className="font-mono text-xs" />
        <SimpleSelect value={f.owner} onChange={(v) => setF({ ...f, owner: v ?? "" })} options={opts} placeholder="New owner" />
        <Button onClick={() => move.mutate(undefined)} disabled={!f.id || !f.owner || move.isPending}>
          Transfer
        </Button>
      </CardContent>
    </Card>
  );
}
