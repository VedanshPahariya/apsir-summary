// Startup and sign-in state, driven by Go's app:startup / auth:state /
// db:health events (Section 3.5). Events are hints; the initial state is read
// through AppService.StartupState so a late-attaching UI never misses one.
import { createContext, useContext, useEffect, useState, type ReactNode } from "react";
import { AppService, AuthService, type A, type BM } from "./api";
import { on } from "./events";

export interface AuthSnapshot {
  loaded: boolean;
  // STARTING | LOGIN_REQUIRED | READY | READY_OFFLINE | RECOVERY | TOTP_REQUIRED |
  // TOTP_SETUP_REQUIRED | PASSWORD_CHANGE_REQUIRED | CONNECT_TO_CONTINUE
  state: string;
  reason?: string;
  health: A.DBHealthEvent;
  steps: A.StartupEvent[];
  session: BM.SessionInfo | null;
  refresh: (retryStartup?: boolean) => Promise<void> | void;
}

const Ctx = createContext<AuthSnapshot | null>(null);

export function AuthProvider({ children }: { children: ReactNode }) {
  const [state, setState] = useState("STARTING");
  const [reason, setReason] = useState<string | undefined>();
  const [loaded, setLoaded] = useState(false);
  const [health, setHealth] = useState<A.DBHealthEvent>({ state: "ok", detail: "" });
  const [steps, setSteps] = useState<A.StartupEvent[]>([]);
  const [session, setSession] = useState<BM.SessionInfo | null>(null);

  const refreshSession = () => {
    AuthService.Session()
      .then(setSession)
      .catch(() => setSession(null));
  };

  const refresh = async (retryStartup = false) => {
    if (retryStartup) await AuthService.RetryStartup().catch(() => {});
    AppService.StartupState()
      .then((s) => {
        setState(s.auth.state);
        setReason(s.auth.reason);
        setHealth(s.db_health);
        setSteps(s.steps ?? []);
        setLoaded(true);
      })
      .catch(() => setLoaded(true));
    refreshSession();
  };

  useEffect(() => {
    refresh();
    const offs = [
      on<A.StartupEvent>("app:startup", (e) => setSteps((s) => [...s, e])),
      on<A.AuthStateEvent>("auth:state", (e) => {
        setState(e.state);
        setReason(e.reason);
        refreshSession();
      }),
      on<A.DBHealthEvent>("db:health", setHealth),
    ];
    return () => offs.forEach((off) => off());
  }, []);

  return <Ctx.Provider value={{ loaded, state, reason, health, steps, session, refresh }}>{children}</Ctx.Provider>;
}

export function useAuth(): AuthSnapshot {
  const v = useContext(Ctx);
  if (!v) throw new Error("useAuth outside AuthProvider");
  return v;
}
