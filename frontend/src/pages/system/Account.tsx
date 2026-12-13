import { useState } from "react";
import { KeyRound, Laptop, Loader2, LogOut, ShieldCheck, ShieldOff, Smartphone } from "lucide-react";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Confirm } from "@/components/common/confirm";
import { Field, errorFor } from "@/components/common/field";
import { ErrorState, LoadingBlock, Page, PageHeader } from "@/components/common/page";
import { AuthService, DeviceService, TwoFactorService, type BM } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { formatDateTime } from "@/lib/format";
import { useAction, useApi } from "@/lib/query";
import { CodeInput } from "@/screens/Login";

/** Account & security: online-only operations (desktop §3.9). */
export default function Account() {
  const { session } = useAuth();
  return (
    <Page className="max-w-5xl">
      <PageHeader title="Account & security" description="Password, two-step verification and the devices signed in to your account. These need a connection." />
      <div className="grid gap-4 md:grid-cols-2">
        <Card>
          <CardHeader>
            <CardTitle className="text-base">Profile</CardTitle>
            <CardDescription>Managed by the Super Admin.</CardDescription>
          </CardHeader>
          <CardContent className="space-y-2 text-sm">
            <Row label="Name" value={session?.name || "—"} />
            <Row label="Username" value={session?.username || "—"} />
            <Row label="Phone" value={session?.phone || "—"} />
            <Row label="Role" value={session?.super_admin ? "Super Admin" : "User"} />
            <Row label="Offline access" value={session?.offline_until ? `until ${formatDateTime(session.offline_until)}` : "—"} />
          </CardContent>
        </Card>
        <ChangePasswordCard />
      </div>
      <TwoFactorCard />
      <DevicesCard />
      <SignOutEverywhereCard />
    </Page>
  );
}

function Row({ label, value }: { label: string; value: React.ReactNode }) {
  return (
    <div className="grid grid-cols-[130px_1fr] gap-2">
      <span className="text-muted-foreground">{label}</span>
      <span>{value}</span>
    </div>
  );
}

function ChangePasswordCard() {
  const [cur, setCur] = useState("");
  const [next, setNext] = useState("");
  const [conf, setConf] = useState("");
  const change = useAction(() => AuthService.ChangePassword(cur, next, conf), {
    success: "Password changed. Other devices were signed out.",
    onSuccess: () => {
      setCur("");
      setNext("");
      setConf("");
    },
  });
  return (
    <Card>
      <CardHeader>
        <CardTitle className="text-base">Change password</CardTitle>
        <CardDescription>Your other devices are signed out afterwards.</CardDescription>
      </CardHeader>
      <CardContent>
        <form
          className="space-y-3"
          onSubmit={(e) => {
            e.preventDefault();
            change.mutate(undefined);
          }}
        >
          <Field label="Current password" htmlFor="cp" error={errorFor(change.error, "current_password")}>
            <Input id="cp" type="password" autoComplete="current-password" value={cur} onChange={(e) => setCur(e.target.value)} />
          </Field>
          <Field label="New password" htmlFor="np" hint="At least 8 characters with letters and digits." error={errorFor(change.error, "new_password")}>
            <Input id="np" type="password" autoComplete="new-password" value={next} onChange={(e) => setNext(e.target.value)} />
          </Field>
          <Field label="Repeat new password" htmlFor="np2" error={errorFor(change.error, "new_password_confirmation")}>
            <Input id="np2" type="password" autoComplete="new-password" value={conf} onChange={(e) => setConf(e.target.value)} />
          </Field>
          <Button type="submit" disabled={change.isPending || !cur || next.length < 8 || next !== conf}>
            {change.isPending && <Loader2 className="animate-spin" />} Change password
          </Button>
        </form>
      </CardContent>
    </Card>
  );
}

type Setup = { info: BM.SetupInfo; step: "scan" | "codes" | "offline"; codes: string[] };

function svgSrc(svg: string) {
  return `data:image/svg+xml;base64,${btoa(unescape(encodeURIComponent(svg)))}`;
}

function TwoFactorCard() {
  const status = useApi(["2fa"], () => TwoFactorService.Status(), { retry: false });
  const [password, setPassword] = useState("");
  const [code, setCode] = useState("");
  const [setup, setSetup] = useState<Setup | null>(null);
  const [codes, setCodes] = useState<string[] | null>(null);
  const [disableOpen, setDisableOpen] = useState(false);
  const begin = useAction(() => TwoFactorService.BeginSetup(password), {
    onSuccess: (info) => {
      setSetup({ info, step: "scan", codes: [] });
      setPassword("");
    },
  });
  const confirm = useAction(() => TwoFactorService.Confirm(code), {
    onSuccess: (r) => {
      setSetup((s) => (s ? { ...s, step: "codes", codes: r.codes ?? [] } : s));
      setCode("");
    },
  });
  const provision = useAction(() => AuthService.ProvisionOfflineTOTP(code), {
    success: "Offline unlock is ready on this computer",
    onSuccess: () => {
      setSetup(null);
      setCode("");
    },
  });
  const disable = useAction(() => TwoFactorService.Disable(password, code), {
    success: "Two-step verification turned off",
    onSuccess: () => {
      setDisableOpen(false);
      setPassword("");
      setCode("");
    },
  });
  const regen = useAction(() => TwoFactorService.RegenerateRecoveryCodes(password, code), {
    onSuccess: (r) => {
      setCodes(r.codes ?? []);
      setPassword("");
      setCode("");
    },
  });
  const st = status.data;
  return (
    <Card>
      <CardHeader>
        <CardTitle className="flex items-center gap-2 text-base">
          {st?.enabled ? <ShieldCheck className="size-4 text-emerald-600" /> : <ShieldOff className="size-4 text-muted-foreground" />} Two-step verification
        </CardTitle>
        <CardDescription>When it is on, the app asks for a code from your authenticator app every time it starts, also offline.</CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        {status.isLoading && <LoadingBlock rows={2} />}
        {status.error && <ErrorState error={status.error} retry={() => status.refetch()} />}
        {st && !st.enabled && !setup && (
          <form
            className="flex max-w-md items-end gap-2"
            onSubmit={(e) => {
              e.preventDefault();
              begin.mutate(undefined);
            }}
          >
            <Field label="Confirm with your password" htmlFor="2fp" className="flex-1" error={errorFor(begin.error, "password")}>
              <Input id="2fp" type="password" value={password} onChange={(e) => setPassword(e.target.value)} />
            </Field>
            <Button type="submit" disabled={!password || begin.isPending}>
              {begin.isPending && <Loader2 className="animate-spin" />} Turn on
            </Button>
          </form>
        )}
        {setup?.step === "scan" && (
          <div className="grid gap-4 md:grid-cols-[200px_1fr]">
            <img src={svgSrc(setup.info.qr_svg)} alt="QR code for your authenticator app" className="size-48 rounded-md border bg-white p-2" />
            <div className="space-y-3 text-sm">
              <p>Scan the code with Google Authenticator, Microsoft Authenticator or a similar app. Or type this key:</p>
              <code className="block break-all rounded bg-muted px-2 py-1 font-mono text-xs">{setup.info.manual_key}</code>
              <p>Then enter the 6-digit code it shows.</p>
              <div className="flex max-w-xs gap-2">
                <CodeInput value={code} onChange={setCode} />
                <Button onClick={() => confirm.mutate(undefined)} disabled={code.length !== 6 || confirm.isPending}>
                  Confirm
                </Button>
              </div>
              {confirm.error && <p className="text-sm text-destructive">{confirm.error.message}</p>}
            </div>
          </div>
        )}
        {setup?.step === "codes" && (
          <div className="space-y-3">
            <Alert>
              <AlertDescription>Save these recovery codes somewhere safe. Each works once if you lose your phone. They are shown only now.</AlertDescription>
            </Alert>
            <RecoveryList codes={setup.codes} />
            <Button onClick={() => setSetup((s) => (s ? { ...s, step: "offline" } : s))}>I saved them</Button>
          </div>
        )}
        {setup?.step === "offline" && (
          <div className="max-w-sm space-y-3 text-sm">
            <p>Last step: wait for the next code in your authenticator app and enter it. This lets the app unlock without a connection.</p>
            <CodeInput value={code} onChange={setCode} />
            <Button onClick={() => provision.mutate(undefined)} disabled={code.length !== 6 || provision.isPending}>
              Finish
            </Button>
            {provision.error && <p className="text-sm text-destructive">{provision.error.message}</p>}
          </div>
        )}
        {st?.enabled && !setup && (
          <div className="space-y-3 text-sm">
            <div className="flex flex-wrap items-center gap-2">
              <Badge variant="secondary">On</Badge>
              {st.confirmed_at && <span className="text-muted-foreground">since {formatDateTime(st.confirmed_at)}</span>}
              <span className="text-muted-foreground">· {st.backup_codes_left} recovery codes left</span>
              <Badge variant={st.authenticator_ready ? "outline" : "destructive"}>{st.authenticator_ready ? "Offline unlock ready" : "Offline unlock not set up"}</Badge>
            </div>
            {!st.authenticator_ready && (
              <div className="flex max-w-xs gap-2">
                <CodeInput value={code} onChange={setCode} label="Code to set up offline unlock" />
                <Button onClick={() => provision.mutate(undefined)} disabled={code.length !== 6 || provision.isPending}>
                  Set up
                </Button>
              </div>
            )}
            <div className="flex gap-2">
              <Button variant="outline" size="sm" onClick={() => setDisableOpen(true)}>
                Manage
              </Button>
            </div>
          </div>
        )}
        {codes && (
          <Dialog open onOpenChange={() => setCodes(null)}>
            <DialogContent>
              <DialogHeader>
                <DialogTitle>New recovery codes</DialogTitle>
                <DialogDescription>The old codes no longer work. Save these now; they are shown only once.</DialogDescription>
              </DialogHeader>
              <RecoveryList codes={codes} />
              <DialogFooter>
                <Button onClick={() => setCodes(null)}>I saved them</Button>
              </DialogFooter>
            </DialogContent>
          </Dialog>
        )}
        <Dialog open={disableOpen} onOpenChange={setDisableOpen}>
          <DialogContent>
            <DialogHeader>
              <DialogTitle>Two-step verification</DialogTitle>
              <DialogDescription>Confirm with your password and a current code.</DialogDescription>
            </DialogHeader>
            <div className="space-y-3">
              <Field label="Password" htmlFor="dp">
                <Input id="dp" type="password" value={password} onChange={(e) => setPassword(e.target.value)} />
              </Field>
              <Field label="Authenticator code" htmlFor="dc">
                <CodeInput value={code} onChange={setCode} />
              </Field>
              {(disable.error || regen.error) && <p className="text-sm text-destructive">{(disable.error ?? regen.error)?.message}</p>}
            </div>
            <DialogFooter className="gap-2">
              <Button variant="outline" disabled={!password || code.length !== 6 || regen.isPending} onClick={() => regen.mutate(undefined)}>
                New recovery codes
              </Button>
              <Button variant="destructive" disabled={!password || code.length !== 6 || disable.isPending} onClick={() => disable.mutate(undefined)}>
                Turn off
              </Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>
      </CardContent>
    </Card>
  );
}

function RecoveryList({ codes }: { codes: string[] }) {
  return (
    <div className="grid max-w-md grid-cols-2 gap-1 rounded-md border bg-muted/40 p-3 font-mono text-sm">
      {codes.map((c) => (
        <span key={c}>{c}</span>
      ))}
    </div>
  );
}

function DevicesCard() {
  const devices = useApi(["my-devices"], () => DeviceService.ListMine(), { retry: false });
  const [rename, setRename] = useState<{ id: string; name: string } | null>(null);
  const save = useAction(() => DeviceService.Rename(rename!.id, rename!.name), { success: "Device renamed", onSuccess: () => setRename(null) });
  const revoke = useAction((v: { id: string; wipe: boolean }) => DeviceService.Revoke(v.id, v.wipe), { success: "Device signed out" });
  return (
    <Card>
      <CardHeader>
        <CardTitle className="text-base">Devices</CardTitle>
        <CardDescription>Computers signed in to your account. Sign out one you no longer use.</CardDescription>
      </CardHeader>
      <CardContent>
        {devices.isLoading && <LoadingBlock rows={3} />}
        {devices.error && <ErrorState error={devices.error} retry={() => devices.refetch()} />}
        <ul className="divide-y rounded-md border">
          {(devices.data ?? []).map((d) => (
            <li key={d.id} className="flex flex-wrap items-center gap-3 px-3 py-2 text-sm">
              {d.platform === "windows" ? <Laptop className="size-4 text-muted-foreground" /> : <Smartphone className="size-4 text-muted-foreground" />}
              <div className="min-w-0 flex-1">
                <div className="font-medium">
                  {d.name ?? "Unnamed"} {d.is_current && <Badge variant="secondary">This computer</Badge>} {d.revoked_at && <Badge variant="outline">Signed out</Badge>}
                </div>
                <div className="text-xs text-muted-foreground">
                  {d.app_version ? `App ${d.app_version} · ` : ""}
                  {d.last_seen_at ? `Last seen ${formatDateTime(d.last_seen_at)}` : "Never seen"}
                </div>
              </div>
              <Button variant="ghost" size="sm" onClick={() => setRename({ id: d.id, name: d.name ?? "" })}>
                Rename
              </Button>
              {!d.is_current && !d.revoked_at && (
                <Confirm
                  trigger={
                    <Button variant="ghost" size="sm">
                      <LogOut /> Sign out
                    </Button>
                  }
                  title={`Sign out ${d.name ?? "this device"}?`}
                  description="It must sign in again to sync. Its data stays on it."
                  action="Sign out"
                  onConfirm={() => revoke.mutate({ id: d.id, wipe: false })}
                />
              )}
            </li>
          ))}
        </ul>
        <Dialog open={!!rename} onOpenChange={(o) => !o && setRename(null)}>
          <DialogContent>
            <DialogHeader>
              <DialogTitle>Rename device</DialogTitle>
            </DialogHeader>
            <Input value={rename?.name ?? ""} onChange={(e) => setRename((r) => (r ? { ...r, name: e.target.value } : r))} />
            <DialogFooter>
              <Button onClick={() => save.mutate(undefined)} disabled={!rename?.name.trim() || save.isPending}>
                Save
              </Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>
      </CardContent>
    </Card>
  );
}

function SignOutEverywhereCard() {
  const [open, setOpen] = useState(false);
  const [password, setPassword] = useState("");
  const all = useAction(() => AuthService.LogoutAll(password), { onSuccess: () => setOpen(false) });
  return (
    <Card>
      <CardHeader>
        <CardTitle className="flex items-center gap-2 text-base">
          <KeyRound className="size-4" /> Sign out everywhere
        </CardTitle>
        <CardDescription>Signs out every device of this account, including this one. Data on each computer is kept.</CardDescription>
      </CardHeader>
      <CardContent>
        <Button variant="outline" onClick={() => setOpen(true)}>
          Sign out everywhere
        </Button>
        <Dialog open={open} onOpenChange={setOpen}>
          <DialogContent>
            <DialogHeader>
              <DialogTitle>Sign out everywhere?</DialogTitle>
              <DialogDescription>Confirm with your password.</DialogDescription>
            </DialogHeader>
            <Input type="password" value={password} onChange={(e) => setPassword(e.target.value)} aria-label="Password" />
            <DialogFooter>
              <Button variant="destructive" disabled={!password || all.isPending} onClick={() => all.mutate(undefined)}>
                Sign out everywhere
              </Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>
      </CardContent>
    </Card>
  );
}
