import { useEffect, useState, type ReactNode } from "react";
import { CloudOff, KeyRound, Loader2, Server, ShieldCheck, WifiOff } from "lucide-react";
import { BrandMark } from "@/components/brand";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { AuthService, type API, type BM } from "@/lib/api";
import { toAppError, type AppError } from "@/lib/apperror";
import { useAuth } from "@/lib/auth";

/** Two-column frame shared by every sign-in screen. */
export function AuthFrame({ title, subtitle, children }: { title: string; subtitle: ReactNode; children: ReactNode }) {
  return (
    <div className="grid h-full lg:grid-cols-[minmax(380px,44%)_1fr]">
      <aside className="relative hidden flex-col justify-between overflow-hidden bg-sidebar p-10 text-sidebar-foreground lg:flex">
        <div className="flex items-center gap-3">
          <BrandMark />
          <div>
            <div className="font-semibold text-white">UPCA Cricket Summary</div>
            <div className="text-xs opacity-70">Uttar Pradesh Cricket Association</div>
          </div>
        </div>
        <div className="space-y-6">
          <h2 className="max-w-md text-3xl font-semibold leading-tight text-white">Scorecards, statistics and reports — online or offline.</h2>
          <ul className="space-y-3 text-sm opacity-85">
            <li className="flex gap-3">
              <CloudOff className="size-4 shrink-0 text-sidebar-primary" /> Everything you enter is saved on this computer first and synced when connected.
            </li>
            <li className="flex gap-3">
              <ShieldCheck className="size-4 shrink-0 text-sidebar-primary" /> Verified local backups, and your data stays yours.
            </li>
            <li className="flex gap-3">
              <KeyRound className="size-4 shrink-0 text-sidebar-primary" /> Sign in once per device; unlock with your authenticator on every start.
            </li>
          </ul>
        </div>
        <p className="text-xs opacity-50">by AP Sir</p>
      </aside>
      <main className="flex items-center justify-center overflow-auto p-8">
        <div className="w-full max-w-sm space-y-6">
          <div className="space-y-1 lg:hidden">
            <BrandMark />
          </div>
          <div className="space-y-1">
            <h1 className="text-2xl font-semibold tracking-tight">{title}</h1>
            <p className="text-sm text-muted-foreground">{subtitle}</p>
          </div>
          {children}
        </div>
      </main>
    </div>
  );
}

export function ErrorAlert({ error }: { error: AppError | null }) {
  if (!error) return null;
  return (
    <Alert variant="destructive" role="alert">
      <AlertDescription>{error.message}</AlertDescription>
    </Alert>
  );
}

/** CodeInput is a 6-digit authenticator code field. */
export function CodeInput({ value, onChange, label = "Authenticator code" }: { value: string; onChange: (v: string) => void; label?: string }) {
  return (
    <Input
      inputMode="numeric"
      autoFocus
      autoComplete="one-time-code"
      maxLength={6}
      className="text-center font-mono text-2xl tracking-[0.5em]"
      value={value}
      onChange={(e) => onChange(e.target.value.replace(/\D/g, ""))}
      aria-label={label}
    />
  );
}

const reasons: Record<string, string> = {
  signed_out: "You signed out. Your data on this computer is kept.",
  session_revoked: "This device was signed out. Sign in again; your data on this computer is kept.",
  wiped: "This device was signed out and its data was removed by the administrator.",
  account_disabled: "This account has been disabled. Contact your administrator.",
  offline_expired: "You have been offline for more than 30 days. Sign in again to continue; your data on this computer is kept.",
  grant_invalid: "Your offline access could not be verified. Sign in again to continue.",
  refresh_outcome_unknown: "The last sign-in refresh did not finish. Sign in again; your data is kept.",
  secure_storage: "Windows secure storage is not available, so sign-in cannot be saved.",
};

type Step = "password" | "two_factor" | "device_limit";

/**
 * Login follows the backend contract (BE §5): identifier + password, then a
 * 2FA code when required. Data is never opened without a server session.
 */
export function Login() {
  const { reason } = useAuth();
  const [step, setStep] = useState<Step>("password");
  const [identifier, setIdentifier] = useState("");
  const [password, setPassword] = useState("");
  const [code, setCode] = useState("");
  const [useRecovery, setUseRecovery] = useState(false);
  const [recovery, setRecovery] = useState("");
  const [devices, setDevices] = useState<API.Device[]>([]);
  const [error, setError] = useState<AppError | null>(null);
  const [busy, setBusy] = useState(false);
  const [server, setServer] = useState<BM.ServerStatus | null>(null);
  const [editServer, setEditServer] = useState(false);
  const [serverURL, setServerURL] = useState("");

  const probe = () =>
    AuthService.ServerStatus()
      .then((s) => {
        setServer(s);
        setServerURL(s.server_url);
      })
      .catch(() => {});
  useEffect(() => {
    probe();
  }, []);

  async function run(fn: () => Promise<void>) {
    setError(null);
    setBusy(true);
    try {
      await fn();
    } catch (err) {
      setError(toAppError(err));
    } finally {
      setBusy(false);
    }
  }

  function signIn(e: React.FormEvent) {
    e.preventDefault();
    if (!identifier.trim() || !password) {
      setError({ code: "LOCAL_VALIDATION", message: "Enter your phone number or username and your password.", retryable: false, needs_connection: false });
      return;
    }
    run(async () => {
      const r = await AuthService.Login(identifier.trim(), password);
      if (r.result === "two_factor_required") {
        setStep("two_factor");
        setCode("");
      } else if (r.result === "device_limit") {
        setDevices(r.devices ?? []);
        setStep("device_limit");
      }
      setPassword("");
    });
  }

  function verify(e: React.FormEvent) {
    e.preventDefault();
    run(async () => {
      try {
        await AuthService.SubmitTwoFactor(useRecovery ? "" : code, useRecovery ? recovery.trim() : "");
      } catch (err) {
        const ae = toAppError(err);
        if (ae.code === "CHALLENGE_EXPIRED") setStep("password");
        throw err;
      }
    });
  }

  function saveServer(e: React.FormEvent) {
    e.preventDefault();
    switchServer(serverURL.trim());
  }

  /** An empty address goes back to the main server. */
  function switchServer(address: string) {
    run(async () => {
      await AuthService.SetServerURL(address);
      setEditServer(false);
      await probe();
    });
  }

  const titles: Record<Step, [string, string]> = {
    password: ["Sign in", "Use your UPCA phone number or username."],
    two_factor: ["Two-step verification", useRecovery ? "Enter one of your recovery codes." : "Enter the 6-digit code from your authenticator app."],
    device_limit: ["Too many devices", "This account is signed in on the maximum number of devices."],
  };

  return (
    <AuthFrame title={titles[step][0]} subtitle={titles[step][1]}>
      {reason && reasons[reason] && step === "password" && (
        <Alert>
          <AlertDescription>{reasons[reason]}</AlertDescription>
        </Alert>
      )}
      {server && server.state !== "online" && (
        <Alert>
          <WifiOff className="size-4" />
          <AlertTitle>Server not reachable</AlertTitle>
          <AlertDescription>{server.message}</AlertDescription>
        </Alert>
      )}
      <ErrorAlert error={error} />

      {step === "password" && (
        <form className="space-y-4" onSubmit={signIn} noValidate>
          <div className="space-y-2">
            <Label htmlFor="identifier">Phone number or username</Label>
            <Input id="identifier" autoFocus autoComplete="username" value={identifier} onChange={(e) => setIdentifier(e.target.value)} placeholder="98765 43210" />
          </div>
          <div className="space-y-2">
            <Label htmlFor="password">Password</Label>
            <Input id="password" type="password" autoComplete="current-password" value={password} onChange={(e) => setPassword(e.target.value)} />
          </div>
          <Button type="submit" className="w-full" disabled={busy}>
            {busy && <Loader2 className="animate-spin" />} Sign in
          </Button>
          <p className="text-xs text-muted-foreground">Forgot your password? Ask your administrator to reset it.</p>
        </form>
      )}

      {step === "two_factor" && (
        <form className="space-y-4" onSubmit={verify}>
          {useRecovery ? (
            <Input autoFocus value={recovery} onChange={(e) => setRecovery(e.target.value)} placeholder="XXXX-XXXX" aria-label="Recovery code" className="font-mono" />
          ) : (
            <CodeInput value={code} onChange={setCode} />
          )}
          <Button type="submit" className="w-full" disabled={busy || (useRecovery ? recovery.trim().length < 6 : code.length !== 6)}>
            {busy && <Loader2 className="animate-spin" />} Verify
          </Button>
          <div className="flex justify-between">
            <Button type="button" variant="ghost" size="sm" onClick={() => setStep("password")}>
              Back
            </Button>
            <Button type="button" variant="link" size="sm" onClick={() => setUseRecovery((v) => !v)}>
              {useRecovery ? "Use authenticator code" : "Use a recovery code"}
            </Button>
          </div>
        </form>
      )}

      {step === "device_limit" && (
        <div className="space-y-4">
          <p className="text-sm">Remove one of these devices from another signed-in device, or ask the Super Admin to remove it. Then sign in again.</p>
          <ul className="divide-y rounded-md border text-sm">
            {devices.map((d) => (
              <li key={d.id} className="flex items-center justify-between px-3 py-2">
                <span className="font-medium">{d.name ?? "Unnamed device"}</span>
                <span className="text-xs text-muted-foreground">{d.last_seen_at ? `Last seen ${new Date(d.last_seen_at).toLocaleDateString()}` : "Never seen"}</span>
              </li>
            ))}
          </ul>
          <Button variant="outline" className="w-full" onClick={() => setStep("password")}>
            Back to sign in
          </Button>
        </div>
      )}

      <div className="border-t pt-4">
        {editServer ? (
          <form className="space-y-2" onSubmit={saveServer}>
            <Label htmlFor="server">Server address</Label>
            <Input id="server" value={serverURL} onChange={(e) => setServerURL(e.target.value)} placeholder="http://apsir.cricweb.in/api/v1" />
            <div className="flex gap-2">
              <Button type="submit" size="sm" disabled={busy}>
                Save
              </Button>
              <Button type="button" size="sm" variant="outline" disabled={busy} onClick={() => switchServer("")}>
                Use main server
              </Button>
              <Button type="button" size="sm" variant="ghost" onClick={() => setEditServer(false)}>
                Cancel
              </Button>
            </div>
          </form>
        ) : (
          <button type="button" className="flex w-full items-center gap-2 text-xs text-muted-foreground hover:text-foreground" onClick={() => setEditServer(true)}>
            <Server className="size-3.5" />
            <span className="truncate">{server?.server_url ?? "Server"}</span>
            <span className={server?.state === "online" ? "text-success" : "text-warning"}>{server?.state === "online" ? "● online" : "○ unreachable"}</span>
            <span className="ml-auto underline">Change</span>
          </button>
        )}
      </div>
    </AuthFrame>
  );
}
