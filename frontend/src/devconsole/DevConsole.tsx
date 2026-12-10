// Developer console (Section 12.1): every binding method with a JSON input
// pre-filled with an example, a Run button, the JSON result or AppError and
// the call time, plus a live event log. It uses only the public bindings.
import { useEffect, useMemo, useState } from "react";
import * as Services from "../../bindings/github.com/upca/cricketsummary/internal/bindings/index";
import { call, type Outcome } from "../lib/client";
import { EventNames, on } from "../lib/events";
import catalog from "./catalog.json";
import { exampleArgs, idsIn } from "./defaults";

type Fn = (...args: unknown[]) => Promise<unknown>;
type Method = (typeof catalog)[number];

interface LogLine {
  at: string;
  name: string;
  data: unknown;
}

function resolve(m: Method): Fn | undefined {
  const svc = (Services as unknown as Record<string, Record<string, Fn>>)[m.service];
  return svc?.[m.name];
}

export function DevConsole() {
  const [selected, setSelected] = useState<Method>(catalog[0]);
  const [args, setArgs] = useState("[]");
  const [filter, setFilter] = useState("");
  const [outcome, setOutcome] = useState<Outcome<unknown> | null>(null);
  const [running, setRunning] = useState(false);
  const [log, setLog] = useState<LogLine[]>([]);

  useEffect(() => {
    setArgs(JSON.stringify(exampleArgs(selected.service, selected.name, selected.params), null, 2));
    setOutcome(null);
  }, [selected]);

  useEffect(() => {
    const offs = EventNames.map((name) =>
      on(name, (data) => setLog((l) => [{ at: new Date().toLocaleTimeString(), name, data }, ...l].slice(0, 200))),
    );
    return () => offs.forEach((off) => off());
  }, []);

  const groups = useMemo(() => {
    const f = filter.trim().toLowerCase();
    const out = new Map<string, Method[]>();
    for (const m of catalog) {
      if (f && !`${m.service}.${m.name}`.toLowerCase().includes(f)) continue;
      out.set(m.service, [...(out.get(m.service) ?? []), m]);
    }
    return out;
  }, [filter]);

  async function run() {
    let parsed: unknown;
    try {
      parsed = JSON.parse(args);
    } catch {
      setOutcome({ ok: false, ms: 0, error: { code: "BAD_JSON", message: "The arguments are not valid JSON.", retryable: false, needs_connection: false } });
      return;
    }
    if (!Array.isArray(parsed)) {
      setOutcome({ ok: false, ms: 0, error: { code: "BAD_JSON", message: "Arguments must be a JSON array.", retryable: false, needs_connection: false } });
      return;
    }
    const fn = resolve(selected);
    if (!fn) return;
    setRunning(true);
    setOutcome(await call(() => fn(...parsed)));
    setRunning(false);
  }

  const result = outcome ? (outcome.ok ? outcome.value : outcome.error) : undefined;

  return (
    <div className="console">
      <aside className="methods">
        <input placeholder="Filter methods" value={filter} onChange={(e) => setFilter(e.target.value)} />
        {[...groups.entries()].map(([svc, ms]) => (
          <section key={svc}>
            <h3>{svc}</h3>
            {ms.map((m) => (
              <button
                key={m.name}
                className={m === selected ? "method active" : "method"}
                onClick={() => setSelected(m)}
                title={m.doc}
              >
                {m.name}
              </button>
            ))}
          </section>
        ))}
      </aside>
      <main className="call">
        <h2>
          {selected.service}.{selected.name}({selected.params.map((p) => `${p.name}: ${p.type}`).join(", ")})
        </h2>
        <p className="doc">{selected.doc}</p>
        <p className="example">Example: {selected.example}</p>
        <label htmlFor="args">Arguments (JSON array)</label>
        <textarea id="args" spellCheck={false} value={args} onChange={(e) => setArgs(e.target.value)} rows={10} />
        <div className="actions">
          <button onClick={run} disabled={running}>
            {running ? "Running…" : "Run"}
          </button>
          {outcome && (
            <span className={outcome.ok ? "ok" : "err"}>
              {outcome.ok ? "OK" : `${outcome.error.code}: ${outcome.error.message}`} · {outcome.ms} ms
            </span>
          )}
        </div>
        {result !== undefined && (
          <>
            {idsIn(result).length > 0 && (
              <p className="ids">
                IDs: {idsIn(result).map((id) => (
                  <code key={id}>{id}</code>
                ))}
              </p>
            )}
            <pre className="result">{JSON.stringify(result, null, 2)}</pre>
          </>
        )}
      </main>
      <aside className="events">
        <h3>Events</h3>
        <button onClick={() => setLog([])}>Clear</button>
        <ol>
          {log.map((l, i) => (
            <li key={i}>
              <span className="at">{l.at}</span> <strong>{l.name}</strong>
              <pre>{JSON.stringify(l.data)}</pre>
            </li>
          ))}
        </ol>
      </aside>
    </div>
  );
}
