import { useEffect, useState } from "react";
import { CloudOff, KeyRound, Loader2, ShieldCheck, WifiOff } from "lucide-react";
import { BrandMark } from "@/components/brand";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Separator } from "@/components/ui/separator";
import { AuthService, DevService, type BM } from "@/lib/api";
import { toAppError, type AppError } from "@/lib/apperror";

type Step = "password" | "two_factor";

/**
 * Login follows the backend contract (BE §5): identifier + password, then a
 * 2FA code when required. Until the server is connected, "Continue offline"
 * opens the local profile so the app can be used today.
 */
export function Login() {
  const [step, setStep] = useState<Step>("password");
  const [identifier, setIdentifier] = useState("");
  const [password, setPassword] = useState("");
  const [code, setCode] = useState("");
  const [error, setError] = useState<AppError | null>(null);
  const [busy, setBusy] = useState<"login" | "offline" | null>(null);
  const [admin, setAdmin] = useState(false);
  const [server, setServer] = useState<BM.ServerStatus | null>(null);

  useEffect(() => {
    AuthService.ServerStatus().then(setServer).catch(() => {});
  }, []);

  async function signIn(e: React.FormEvent) {
    e.preventDefault();
    setError(null);
    if (!identifier.trim() || !password) {
      setError({ code: "LOCAL_VALIDATION", message: "Enter your phone number or username and your password.", retryable: false, needs_connection: false });
      return;
    }
    setBusy("login");
    try {
      await AuthService.Login(identifier.trim(), password);
    } catch (err) {
      setError(toAppError(err));
    } finally {
      setBusy(null);
    }
  }

  async function offline() {
    setError(null);
    setBusy("offline");
    try {
      await DevService.StartProfile("Offline user", admin);
    } catch (err) {
      setError(toAppError(err));
      setBusy(null);
    }
  }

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
              <KeyRound className="size-4 shrink-0 text-sidebar-primary" /> Sign in once per device; unlock offline with your authenticator.
            </li>
          </ul>
        </div>
        <p className="text-xs opacity-50">by AP Sir</p>
      </aside>

      <main className="flex items-center justify-center p-8">
        <div className="w-full max-w-sm space-y-6">
          <div className="space-y-1 lg:hidden">
            <BrandMark />
          </div>
          <div className="space-y-1">
            <h1 className="text-2xl font-semibold tracking-tight">{step === "password" ? "Sign in" : "Two-step verification"}</h1>
            <p className="text-sm text-muted-foreground">
              {step === "password" ? "Use your UPCA phone number or username." : "Enter the 6-digit code from your authenticator app."}
            </p>
          </div>

          {server && server.state !== "online" && (
            <Alert>
              <WifiOff className="size-4" />
              <AlertTitle>Server not connected</AlertTitle>
              <AlertDescription>{server.message}</AlertDescription>
            </Alert>
          )}

          {error && (
            <Alert variant="destructive" role="alert">
              <AlertDescription>{error.message}</AlertDescription>
            </Alert>
          )}

          {step === "password" ? (
            <form className="space-y-4" onSubmit={signIn} noValidate>
              <div className="space-y-2">
                <Label htmlFor="identifier">Phone number or username</Label>
                <Input id="identifier" autoFocus autoComplete="username" value={identifier} onChange={(e) => setIdentifier(e.target.value)} placeholder="98765 43210" />
              </div>
              <div className="space-y-2">
                <Label htmlFor="password">Password</Label>
                <Input id="password" type="password" autoComplete="current-password" value={password} onChange={(e) => setPassword(e.target.value)} />
              </div>
              <Button type="submit" className="w-full" disabled={busy !== null}>
                {busy === "login" && <Loader2 className="animate-spin" />} Sign in
              </Button>
            </form>
          ) : (
            <form
              className="space-y-4"
              onSubmit={(e) => {
                e.preventDefault();
                setError({ code: "NEEDS_CONNECTION", message: "Needs a connection.", retryable: false, needs_connection: true });
              }}
            >
              <Input
                inputMode="numeric"
                autoFocus
                maxLength={6}
                className="text-center font-mono text-2xl tracking-[0.5em]"
                value={code}
                onChange={(e) => setCode(e.target.value.replace(/\D/g, ""))}
                aria-label="Authenticator code"
              />
              <Button type="submit" className="w-full" disabled={code.length !== 6}>
                Verify
              </Button>
              <Button type="button" variant="ghost" className="w-full" onClick={() => setStep("password")}>
                Back
              </Button>
            </form>
          )}

          {server?.offline_available && (
            <>
              <div className="flex items-center gap-3 text-xs text-muted-foreground">
                <Separator className="flex-1" /> or <Separator className="flex-1" />
              </div>
              <div className="space-y-3">
                <Button variant="outline" className="w-full" onClick={offline} disabled={busy !== null}>
                  {busy === "offline" ? <Loader2 className="animate-spin" /> : <CloudOff />} Continue offline
                </Button>
                <label className="flex items-center gap-2 text-xs text-muted-foreground">
                  <Checkbox checked={admin} onCheckedChange={(v) => setAdmin(v === true)} /> Open with Super Admin rights (local profile)
                </label>
                <p className="text-xs text-muted-foreground">
                  Offline work is stored on this computer. It is not sent to the server from this local profile.
                </p>
              </div>
            </>
          )}
        </div>
      </main>
    </div>
  );
}
