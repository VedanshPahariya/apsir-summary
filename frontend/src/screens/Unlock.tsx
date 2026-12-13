import { useEffect, useState } from "react";
import { Loader2, LogOut, Wifi } from "lucide-react";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { AuthService } from "@/lib/api";
import { toAppError, type AppError } from "@/lib/apperror";
import { useAuth } from "@/lib/auth";
import { AuthFrame, CodeInput, ErrorAlert } from "./Login";

function useRun() {
  const [error, setError] = useState<AppError | null>(null);
  const [busy, setBusy] = useState(false);
  const run = async (fn: () => Promise<unknown>) => {
    setError(null);
    setBusy(true);
    try {
      await fn();
    } catch (e) {
      setError(toAppError(e));
    } finally {
      setBusy(false);
    }
  };
  return { error, busy, run };
}

function SignOutLink() {
  return (
    <Button variant="ghost" size="sm" className="w-full" onClick={() => AuthService.Logout()}>
      <LogOut /> Sign out
    </Button>
  );
}

/** TOTP on every launch when 2FA is on (owner rule), checked on this device. */
export function UnlockTOTP() {
  const { session } = useAuth();
  const [code, setCode] = useState("");
  const [lockedUntil, setLockedUntil] = useState<string>("");
  const { error, busy, run } = useRun();
  const loadStatus = () =>
    AuthService.UnlockStatus()
      .then((s) => setLockedUntil(s.locked_until))
      .catch(() => {});
  useEffect(() => {
    loadStatus();
  }, []);
  useEffect(() => {
    if (!lockedUntil) return;
    const ms = new Date(lockedUntil).getTime() - Date.now();
    const t = setTimeout(() => setLockedUntil(""), Math.max(ms, 0) + 200);
    return () => clearTimeout(t);
  }, [lockedUntil]);
  return (
    <AuthFrame
      title="Unlock"
      subtitle={<>Enter the 6-digit code from your authenticator app{session?.name ? <> to continue as <b>{session.name}</b></> : null}.</>}
    >
      <ErrorAlert error={error} />
      {lockedUntil && (
        <Alert>
          <AlertDescription>Too many wrong codes. Try again after {new Date(lockedUntil).toLocaleTimeString()}.</AlertDescription>
        </Alert>
      )}
      <form
        className="space-y-4"
        onSubmit={(e) => {
          e.preventDefault();
          run(async () => {
            try {
              await AuthService.UnlockOffline(code);
            } finally {
              setCode("");
              loadStatus();
            }
          });
        }}
      >
        <CodeInput value={code} onChange={setCode} />
        <Button type="submit" className="w-full" disabled={busy || code.length !== 6 || !!lockedUntil}>
          {busy && <Loader2 className="animate-spin" />} Unlock
        </Button>
      </form>
      <p className="text-xs text-muted-foreground">Recovery codes need a connection: sign out and sign in again online to use one.</p>
      <SignOutLink />
    </AuthFrame>
  );
}

/** Offline TOTP provisioning: a fresh code from a later 30-second step. */
export function SetupOfflineTOTP() {
  const [code, setCode] = useState("");
  const { error, busy, run } = useRun();
  return (
    <AuthFrame title="Set up offline unlock" subtitle="Wait for the next code in your authenticator app, then enter it. It must differ from the code you just used.">
      <ErrorAlert error={error} />
      <form
        className="space-y-4"
        onSubmit={(e) => {
          e.preventDefault();
          run(() => AuthService.ProvisionOfflineTOTP(code).finally(() => setCode("")));
        }}
      >
        <CodeInput value={code} onChange={setCode} />
        <Button type="submit" className="w-full" disabled={busy || code.length !== 6}>
          {busy && <Loader2 className="animate-spin" />} Continue
        </Button>
      </form>
      <SignOutLink />
    </AuthFrame>
  );
}

/** The server requires a new password before anything else (BE §5.6). */
export function ChangePasswordRequired() {
  const [current, setCurrent] = useState("");
  const [next, setNext] = useState("");
  const [confirm, setConfirm] = useState("");
  const { error, busy, run } = useRun();
  return (
    <AuthFrame title="Choose a new password" subtitle="Your administrator asked you to change your password before continuing.">
      <ErrorAlert error={error} />
      <form
        className="space-y-4"
        onSubmit={(e) => {
          e.preventDefault();
          run(() => AuthService.ChangePassword(current, next, confirm));
        }}
      >
        <div className="space-y-2">
          <Label htmlFor="cur">Current password</Label>
          <Input id="cur" type="password" autoComplete="current-password" value={current} onChange={(e) => setCurrent(e.target.value)} />
        </div>
        <div className="space-y-2">
          <Label htmlFor="new">New password</Label>
          <Input id="new" type="password" autoComplete="new-password" value={next} onChange={(e) => setNext(e.target.value)} />
          <p className="text-xs text-muted-foreground">At least 8 characters with letters and digits.</p>
        </div>
        <div className="space-y-2">
          <Label htmlFor="conf">Repeat the new password</Label>
          <Input id="conf" type="password" autoComplete="new-password" value={confirm} onChange={(e) => setConfirm(e.target.value)} />
        </div>
        <Button type="submit" className="w-full" disabled={busy || !current || next.length < 8 || next !== confirm}>
          {busy && <Loader2 className="animate-spin" />} Change password
        </Button>
      </form>
      <SignOutLink />
    </AuthFrame>
  );
}

const connectReasons: Record<string, string> = {
  clock_rollback: "This computer's clock was moved back, so offline access is paused. Connect to the internet once to continue.",
  totp_setup_needed: "Connect once to refresh your authenticator setup on this computer.",
};

/** Offline access is paused until the server confirms it (BE §5.4). */
export function ConnectToContinue() {
  const { reason, refresh } = useAuth();
  const { busy, run } = useRun();
  return (
    <AuthFrame title="Connect to continue" subtitle={connectReasons[reason ?? ""] ?? "Connect to the internet once so the server can confirm your access. Your data on this computer is safe."}>
      <Button className="w-full" disabled={busy} onClick={() => run(async () => refresh(true))}>
        {busy ? <Loader2 className="animate-spin" /> : <Wifi />} Try again
      </Button>
      <SignOutLink />
    </AuthFrame>
  );
}
