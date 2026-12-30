import { useState } from "react";
import { Combobox, CreatableCombobox } from "@/components/common/combobox";
import { errorFor } from "@/components/common/field";
import { SimpleSelect } from "@/components/common/select";
import { MasterService, type C } from "@/lib/api";
import type { AppError } from "@/lib/apperror";
import { mergeOptions, toOptions, useMasterOptions, useMasterSearch, useReference, type Option } from "@/lib/refdata";
import { LineField, LineInput, lineControl } from "./ui";

function Official({ kind, label, value, onChange, other, error, disabled }: {
  kind: "umpire" | "referee" | "scorer";
  label: string;
  value: string | null;
  onChange: (v: string | null) => void;
  other?: string | null;
  error?: string;
  disabled?: boolean;
}) {
  const all = useMasterOptions(kind);
  const [q, setQ] = useState("");
  const found = useMasterSearch(kind, q);
  const options = mergeOptions(found.data, all.data).filter((o) => o.value !== other);
  return (
    <LineField label={label} error={error}>
      <CreatableCombobox
        className={lineControl}
        options={options}
        value={value}
        onChange={onChange}
        placeholder="Choose or type"
        allLabel="Not set"
        disabled={disabled}
        invalid={!!error}
        onSearch={setQ}
        createLabel={`Add ${kind}`}
        onCreate={async (name, id) => {
          const r = await MasterService.ResolveOrCreate(kind, { id, name });
          if (other && r.id === other) {
            throw { code: "LOCAL_VALIDATION", message: "The two umpires must be different people.", retryable: false, needs_connection: false } satisfies AppError;
          }
          return r;
        }}
      />
    </LineField>
  );
}

/** FooterBlock is the bottom of the paper card: result, winner and margin,
 *  man of the match, umpires, match referee or observer, and scorer. */
export function FooterBlock({ result, officials, onResult, onOfficials, teams, players, resultErr, officialsErr, locked }: {
  result: C.ResultInput;
  officials: C.OfficialsInput;
  onResult: (r: C.ResultInput) => void;
  onOfficials: (o: C.OfficialsInput) => void;
  teams: { id: string; name: string }[];
  players: Option[];
  resultErr?: AppError;
  officialsErr?: AppError;
  locked?: boolean;
}) {
  const ref = useReference(true);
  const rt = ref.data?.result_types?.find((x) => x.id === result.result_type_id);
  const needsWinner = rt?.flags?.requires_winner === true;
  const allowsMargin = rt?.flags?.allows_margin === true;
  const re = (k: keyof C.ResultInput) => errorFor(resultErr, k);
  const oe = (k: keyof C.OfficialsInput) => errorFor(officialsErr, k);
  const loose = [resultErr, officialsErr].filter((e): e is AppError => !!e && !e.details).map((e) => e.message);

  return (
    <section aria-label="Result and officials" className="@container space-y-3 border-t-2 border-brand px-4 py-3">
      {loose.map((m, i) => (
        <p key={i} role="alert" className="text-sm text-destructive">
          {m}
        </p>
      ))}
      <div className="grid gap-x-6 gap-y-3 @[64rem]:[grid-template-columns:minmax(0,1fr)_minmax(0,1.5fr)_minmax(0,1.1fr)]">
        <LineField label="Result" error={re("result_type_id")}>
          <SimpleSelect
            className={lineControl}
            options={toOptions(ref.data?.result_types?.filter((x) => x.is_active || x.id === result.result_type_id))}
            value={result.result_type_id}
            onChange={(v) => onResult({ ...result, result_type_id: v, ...(v ? {} : { winner_team_id: null, win_margin: null, win_margin_type: null }) })}
            placeholder="No result yet"
            noneLabel="No result yet"
            disabled={locked}
          />
        </LineField>
        <LineField label="Won the match" error={re("winner_team_id") ?? re("win_margin") ?? re("win_margin_type")}>
          <div className="flex items-end gap-2">
            <SimpleSelect
              className={lineControl}
              options={teams.map((t) => ({ value: t.id, label: t.name }))}
              value={result.winner_team_id}
              onChange={(v) => onResult({ ...result, winner_team_id: v })}
              placeholder={needsWinner ? "Winner" : "–"}
              disabled={locked || !needsWinner}
              invalid={!!re("winner_team_id")}
            />
            <span className="pb-1.5 text-sm text-muted-foreground">by</span>
            <LineInput
              aria-label="Margin"
              inputMode="numeric"
              className="w-16 shrink-0 text-center tabular"
              disabled={locked || !allowsMargin}
              value={result.win_margin ?? ""}
              aria-invalid={!!re("win_margin") || undefined}
              onChange={(e) => onResult({ ...result, win_margin: e.target.value ? Number(e.target.value.replace(/\D/g, "")) : null })}
            />
            <SimpleSelect
              className={lineControl + " w-28 shrink-0"}
              options={[{ value: "runs", label: "Runs" }, { value: "wickets", label: "Wickets" }]}
              value={result.win_margin_type}
              onChange={(v) => onResult({ ...result, win_margin_type: v })}
              placeholder="Runs / wkts"
              disabled={locked || !allowsMargin}
              invalid={!!re("win_margin_type")}
            />
          </div>
        </LineField>
        <LineField label="Man of the match" error={re("player_of_match_id")}>
          <Combobox
            className={lineControl}
            options={players}
            value={result.player_of_match_id}
            onChange={(v) => onResult({ ...result, player_of_match_id: v })}
            placeholder={players.length ? "Choose player" : "Name the players first"}
            allLabel="Not chosen"
            disabled={locked || players.length === 0}
          />
        </LineField>
      </div>
      <LineField label="Result note" htmlFor="result-note" error={re("result_text")}>
        <LineInput id="result-note" placeholder="Shown on the scorecard, for example: Lucknow won by 4 wickets" disabled={locked} value={result.result_text ?? ""} onChange={(e) => onResult({ ...result, result_text: e.target.value || null })} />
      </LineField>
      <div className="grid gap-x-6 gap-y-3 [grid-template-columns:repeat(auto-fit,minmax(15rem,1fr))]">
        <Official kind="umpire" label="Umpire 1" value={officials.umpire_1_id} other={officials.umpire_2_id} onChange={(v) => onOfficials({ ...officials, umpire_1_id: v })} error={oe("umpire_1_id")} disabled={locked} />
        <Official kind="umpire" label="Umpire 2" value={officials.umpire_2_id} other={officials.umpire_1_id} onChange={(v) => onOfficials({ ...officials, umpire_2_id: v })} error={oe("umpire_2_id")} disabled={locked} />
        <Official kind="referee" label="Match referee / observer" value={officials.referee_id} onChange={(v) => onOfficials({ ...officials, referee_id: v })} error={oe("referee_id")} disabled={locked} />
        <Official kind="scorer" label="Scorer" value={officials.scorer_id} onChange={(v) => onOfficials({ ...officials, scorer_id: v })} error={oe("scorer_id")} disabled={locked} />
      </div>
    </section>
  );
}
