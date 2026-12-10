// Startup host (Section 12.1): app:startup, auth:state and db:health as
// plain text lines. It proves startup never freezes the window.
import { useEffect, useState } from "react";
import { StartupState } from "../bindings/github.com/upca/cricketsummary/internal/bindings/appservice";
import { on } from "./lib/events";

interface Line {
  at: string;
  text: string;
}

export function StartupHost() {
  const [lines, setLines] = useState<Line[]>([]);
  const add = (text: string) => setLines((l) => [...l, { at: new Date().toLocaleTimeString(), text }].slice(-30));

  useEffect(() => {
    const offs = [
      on<{ step: string; progress: number; message: string }>("app:startup", (d) => add(`startup: ${d.step} ${d.progress}% ${d.message}`)),
      on<{ state: string; reason?: string }>("auth:state", (d) => add(`auth: ${d.state}${d.reason ? ` (${d.reason})` : ""}`)),
      on<{ state: string; detail: string }>("db:health", (d) => add(`database: ${d.state}${d.detail ? ` — ${d.detail}` : ""}`)),
    ];
    StartupState()
      .then((s) => {
        s.steps?.forEach((st) => add(`startup: ${st.step} ${st.progress}% ${st.message}`));
        add(`auth: ${s.auth.state}`);
        add(`database: ${s.db_health.state}`);
      })
      .catch(() => add("startup state unavailable"));
    return () => offs.forEach((off) => off());
  }, []);

  return (
    <section className="startup" aria-live="polite">
      <h1>UPCA Cricket Summary — developer console</h1>
      <ol>
        {lines.map((l, i) => (
          <li key={i}>
            <span className="at">{l.at}</span> {l.text}
          </li>
        ))}
      </ol>
    </section>
  );
}
