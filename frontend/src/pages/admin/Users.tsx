import { useMemo, useState } from "react";
import type { ColumnDef } from "@tanstack/react-table";
import { Laptop, Plus, UserCheck, UserX } from "lucide-react";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Checkbox } from "@/components/ui/checkbox";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import { Confirm } from "@/components/common/confirm";
import { DataTable } from "@/components/common/data-table";
import { Field, errorFor } from "@/components/common/field";
import { EmptyState, ErrorState, LoadingBlock, Page, PageHeader } from "@/components/common/page";
import { SimpleSelect } from "@/components/common/select";
import { AdminService, type API } from "@/lib/api";
import { formatDateTime } from "@/lib/format";
import { useKeysetList } from "@/lib/list";
import { useAction, useApi } from "@/lib/query";

const roleOptions = [
  { value: "user", label: "User" },
  { value: "super_admin", label: "Super Admin" },
];

export default function Users() {
  const [q, setQ] = useState("");
  const [status, setStatus] = useState("");
  const [open, setOpen] = useState<string | null>(null);
  const [creating, setCreating] = useState(false);
  const list = useKeysetList(["admin-users"], (lq) => AdminService.Users(lq), { q, filters: { is_active: status }, sort: "" }, 50);
  const cols = useMemo<ColumnDef<API.AdminUser, unknown>[]>(
    () => [
      { header: "Name", accessorKey: "name", cell: ({ row }) => <span className="font-medium">{row.original.name}</span> },
      { header: "Username", accessorKey: "username", cell: ({ row }) => <span className="font-mono text-xs">{row.original.username ?? "—"}</span> },
      { header: "Phone", accessorKey: "phone", cell: ({ row }) => <span className="tabular text-xs">{row.original.phone ?? "—"}</span> },
      { header: "Role", id: "role", cell: ({ row }) => (row.original.roles?.includes("super_admin") ? <Badge>Super Admin</Badge> : <Badge variant="outline">User</Badge>) },
      {
        header: "Status",
        id: "status",
        cell: ({ row }) =>
          row.original.is_active ? (
            <span className="flex items-center gap-1 text-xs text-emerald-700 dark:text-emerald-400">
              <UserCheck className="size-3.5" /> Active{row.original.must_change_password ? " · must change password" : ""}
            </span>
          ) : (
            <span className="flex items-center gap-1 text-xs text-muted-foreground">
              <UserX className="size-3.5" /> Deactivated
            </span>
          ),
      },
      { header: "Last sign-in", accessorKey: "last_login_at", cell: ({ row }) => <span className="tabular text-xs">{row.original.last_login_at ? formatDateTime(row.original.last_login_at) : "Never"}</span> },
    ],
    [],
  );
  return (
    <Page>
      <PageHeader
        title="Users & devices"
        description="Accounts, roles, passwords, two-step verification and signed-in devices. Changes apply on the server at once."
        actions={
          <Button size="sm" onClick={() => setCreating(true)}>
            <Plus /> New user
          </Button>
        }
      />
      <Card className="py-4">
        <CardContent className="space-y-3 px-4">
          <div className="flex flex-wrap gap-2">
            <Input className="max-w-xs" placeholder="Search name, username or phone" value={q} onChange={(e) => setQ(e.target.value)} />
            <SimpleSelect
              className="w-44"
              value={status}
              onChange={(v) => setStatus(v ?? "")}
              placeholder="All statuses"
              noneLabel="All statuses"
              options={[
                { value: "1", label: "Active" },
                { value: "0", label: "Deactivated" },
              ]}
            />
          </div>
          <DataTable
            columns={cols}
            data={list.items}
            loading={list.isLoading}
            error={list.error}
            hasMore={list.hasNextPage}
            onLoadMore={() => list.fetchNextPage()}
            loadingMore={list.isFetchingNextPage}
            onRowClick={(u) => setOpen(u.id)}
            dense
            empty={<EmptyState title="No users match." />}
          />
        </CardContent>
      </Card>
      {open && <UserSheet id={open} onClose={() => setOpen(null)} />}
      <UserDialog open={creating} onClose={() => setCreating(false)} />
    </Page>
  );
}

function UserDialog({ open, onClose, user }: { open: boolean; onClose: () => void; user?: API.AdminUser }) {
  const [form, setForm] = useState<API.AdminUserInput>({
    name: user?.name ?? "",
    username: user?.username ?? "",
    phone: user?.phone ?? "",
    role: user?.roles?.includes("super_admin") ? "super_admin" : "user",
    password: "",
  });
  const save = useAction(() => (user ? AdminService.UpdateUser(user.id, { ...form, password: "" }) : AdminService.CreateUser(form)), {
    success: user ? "User updated" : "User created",
    onSuccess: onClose,
  });
  const set = (k: keyof API.AdminUserInput) => (e: React.ChangeEvent<HTMLInputElement>) => setForm((f) => ({ ...f, [k]: e.target.value }));
  return (
    <Dialog open={open} onOpenChange={(o) => !o && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{user ? "Edit user" : "New user"}</DialogTitle>
          <DialogDescription>{user ? "Change the profile or role." : "The user signs in with the username or phone and this password, then can change it."}</DialogDescription>
        </DialogHeader>
        <div className="grid gap-3">
          <Field label="Name" htmlFor="un" error={errorFor(save.error, "name")} required>
            <Input id="un" value={form.name} onChange={set("name")} />
          </Field>
          <div className="grid grid-cols-2 gap-3">
            <Field label="Username" htmlFor="uu" hint="3–30 lowercase letters, digits, . or _" error={errorFor(save.error, "username")} required>
              <Input id="uu" value={form.username} onChange={(e) => setForm((f) => ({ ...f, username: e.target.value.toLowerCase() }))} />
            </Field>
            <Field label="Phone" htmlFor="up" hint="10 digits" error={errorFor(save.error, "phone")} required>
              <Input id="up" inputMode="numeric" value={form.phone} onChange={(e) => setForm((f) => ({ ...f, phone: e.target.value.replace(/\D/g, "").slice(0, 10) }))} />
            </Field>
          </div>
          <Field label="Role" htmlFor="ur">
            <SimpleSelect id="ur" value={form.role ?? "user"} onChange={(v) => setForm((f) => ({ ...f, role: v ?? "user" }))} options={roleOptions} placeholder="Role" />
          </Field>
          {!user && (
            <Field label="Password" htmlFor="upw" hint="At least 8 characters with letters and digits." error={errorFor(save.error, "password")} required>
              <Input id="upw" type="password" autoComplete="new-password" value={form.password} onChange={set("password")} />
            </Field>
          )}
          {save.error && !save.error.details && <p className="text-sm text-destructive">{save.error.message}</p>}
        </div>
        <DialogFooter>
          <Button onClick={() => save.mutate(undefined)} disabled={save.isPending}>
            {user ? "Save" : "Create user"}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

function UserSheet({ id, onClose }: { id: string; onClose: () => void }) {
  const u = useApi(["admin-user", id], () => AdminService.User(id));
  const [editing, setEditing] = useState(false);
  const [reason, setReason] = useState("");
  const [wipe, setWipe] = useState(false);
  const [deactivating, setDeactivating] = useState(false);
  const [tempPw, setTempPw] = useState<string | null>(null);
  const [twoFAReason, setTwoFAReason] = useState("");
  const activate = useAction(() => AdminService.SetUserActive(id, true, "", false), { success: "User activated" });
  const deactivate = useAction(() => AdminService.SetUserActive(id, false, reason, wipe), { success: "User deactivated and signed out", onSuccess: () => setDeactivating(false) });
  const resetPw = useAction(() => AdminService.ResetPassword(id), { onSuccess: (r) => setTempPw(r.temporary_password) });
  const reset2fa = useAction(() => AdminService.ResetTwoFactor(id, twoFAReason), { success: "Two-step verification reset" });
  const revokeAll = useAction((w: boolean) => AdminService.RevokeAllSessions(id, w), { success: "Every device signed out" });
  const revokeDev = useAction((v: { id: string; wipe: boolean }) => AdminService.RevokeDevice(v.id, v.wipe, v.wipe ? "Wipe ordered by the Super Admin" : "Signed out by the Super Admin"), {
    success: "Device signed out",
  });
  const user = u.data;
  return (
    <Sheet open onOpenChange={(o) => !o && onClose()}>
      <SheetContent className="w-full overflow-y-auto sm:max-w-xl">
        <SheetHeader>
          <SheetTitle>{user?.name ?? "User"}</SheetTitle>
          <SheetDescription>{user ? `@${user.username ?? ""} · ${user.phone ?? ""}` : ""}</SheetDescription>
        </SheetHeader>
        <div className="space-y-5 px-4 pb-6">
          {u.isLoading && <LoadingBlock rows={4} />}
          {u.error && <ErrorState error={u.error} retry={() => u.refetch()} />}
          {user && (
            <>
              <div className="flex flex-wrap gap-2">
                <Button size="sm" variant="outline" onClick={() => setEditing(true)}>
                  Edit
                </Button>
                {user.is_active ? (
                  <Button size="sm" variant="outline" onClick={() => setDeactivating(true)}>
                    Deactivate
                  </Button>
                ) : (
                  <Button size="sm" variant="outline" onClick={() => activate.mutate(undefined)}>
                    Activate
                  </Button>
                )}
                <Confirm
                  trigger={
                    <Button size="sm" variant="outline">
                      Reset password
                    </Button>
                  }
                  title="Reset the password?"
                  description="A temporary password is created and every session is signed out. The user must choose a new password at the next sign-in."
                  action="Reset"
                  onConfirm={() => resetPw.mutate(undefined)}
                />
                <Confirm
                  trigger={
                    <Button size="sm" variant="outline">
                      Sign out all devices
                    </Button>
                  }
                  title="Sign out every device?"
                  description="Each device must sign in again. Their local data is kept."
                  action="Sign out all"
                  onConfirm={() => revokeAll.mutate(false)}
                />
              </div>
              {tempPw && (
                <Alert>
                  <AlertDescription>
                    Temporary password (shown once): <code className="font-mono font-semibold">{tempPw}</code>
                  </AlertDescription>
                </Alert>
              )}
              <section className="space-y-2">
                <h3 className="text-sm font-semibold">Two-step verification</h3>
                <div className="flex gap-2">
                  <Input placeholder="Reason (e.g. lost phone)" value={twoFAReason} onChange={(e) => setTwoFAReason(e.target.value)} />
                  <Button size="sm" variant="outline" disabled={!twoFAReason.trim() || reset2fa.isPending} onClick={() => reset2fa.mutate(undefined)}>
                    Reset
                  </Button>
                </div>
              </section>
              <section className="space-y-2">
                <h3 className="text-sm font-semibold">Devices</h3>
                <ul className="divide-y rounded-md border">
                  {(user.devices ?? []).length === 0 && <li className="px-3 py-2 text-sm text-muted-foreground">No devices.</li>}
                  {(user.devices ?? []).map((d) => (
                    <li key={d.id} className="flex flex-wrap items-center gap-2 px-3 py-2 text-sm">
                      <Laptop className="size-4 text-muted-foreground" />
                      <div className="min-w-0 flex-1">
                        <div className="font-medium">
                          {d.name ?? "Unnamed"} {d.revoked_at && <Badge variant="outline">Signed out</Badge>} {d.wipe_requested_at && <Badge variant="destructive">Wipe ordered</Badge>}
                        </div>
                        <div className="text-xs text-muted-foreground">{d.last_seen_at ? `Last seen ${formatDateTime(d.last_seen_at)}` : "Never seen"}</div>
                      </div>
                      {!d.revoked_at && (
                        <>
                          <Confirm
                            trigger={
                              <Button size="sm" variant="ghost">
                                Sign out
                              </Button>
                            }
                            title="Sign out this device?"
                            description="Its local data is kept."
                            action="Sign out"
                            onConfirm={() => revokeDev.mutate({ id: d.id, wipe: false })}
                          />
                          <Confirm
                            trigger={
                              <Button size="sm" variant="ghost" className="text-destructive">
                                Wipe
                              </Button>
                            }
                            title="Sign out and wipe this device?"
                            description="The next time it connects, the app deletes this user's local data and secrets on that computer. Unsent changes on it are lost."
                            action="Wipe device"
                            onConfirm={() => revokeDev.mutate({ id: d.id, wipe: true })}
                          />
                        </>
                      )}
                    </li>
                  ))}
                </ul>
              </section>
              <UserDialog open={editing} onClose={() => setEditing(false)} user={user} />
              <Dialog open={deactivating} onOpenChange={setDeactivating}>
                <DialogContent>
                  <DialogHeader>
                    <DialogTitle>Deactivate {user.name}?</DialogTitle>
                    <DialogDescription>The user is signed out everywhere and cannot sign in. Their records stay.</DialogDescription>
                  </DialogHeader>
                  <Field label="Reason" htmlFor="dr" error={errorFor(deactivate.error, "reason")}>
                    <Input id="dr" value={reason} onChange={(e) => setReason(e.target.value)} />
                  </Field>
                  <label className="flex items-center gap-2 text-sm">
                    <Checkbox checked={wipe} onCheckedChange={(v) => setWipe(v === true)} /> Also wipe their devices
                  </label>
                  <DialogFooter>
                    <Button variant="destructive" disabled={!reason.trim() || deactivate.isPending} onClick={() => deactivate.mutate(undefined)}>
                      Deactivate
                    </Button>
                  </DialogFooter>
                </DialogContent>
              </Dialog>
            </>
          )}
        </div>
      </SheetContent>
    </Sheet>
  );
}
