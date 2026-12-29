import { type ReactNode } from "react";
import { Plus } from "lucide-react";
import { Button } from "@/components/ui/button";
import { cellError } from "../grid";
import { errorFor } from "@/components/common/field";
import { SimpleSelect } from "@/components/common/select";
import { PlayerService, type Q } from "@/lib/api";
import { useReference } from "@/lib/refdata";
import { cn } from "@/lib/utils";
import { BAT_ROWS, blankBat, blankBowl, type BatRow, type BowlRow, type InningsDraft, type MB, milestoneColumns, milestoneOpen, type PickedPlayer, TEAM_MILESTONES } from "./draft";
import { PlayerCell } from "./PlayerCell";
import type { SaveFailure } from "./save";
import { Computed, LineField, LineInput, lineControl, NumCell, SelectCell } from "./ui";

const MAX_ROWS = 20;

export interface InningsBlockProps {
  index: 0 | 1;
  inn: InningsDraft;
  onChange: (fn: (inn: InningsDraft) => InningsDraft) => void;
  teams: { id: string; name: string }[];
  battingTeamName: string;
  bowlingTeamId: string;
  bowlingTeamName: string;
  /** Everyone the sheet names for each side, in either innings: offered first. */
  battingSide: PickedPlayer[];
  bowlingSide: PickedPlayer[];
  /** Go's saved view of this innings, for the computed figures. */
  view?: Q.InningsView;
  stale: boolean;
  failures: Record<string, SaveFailure>;
  locked?: boolean;
}

/** rowError finds Go's message for a sheet row in a failed section save. */
function rowError(f: SaveFailure | undefined, row: number, ...fields: string[]): string | undefined {
  if (!f?.rows) return undefined;
  const k = f.rows.indexOf(row);
  return k < 0 ? undefined : cellError(f.error.details, "entries", k, ...fields);
}

/** looseErrors lists a section's messages that no cell shows. */
function looseErrors(f: SaveFailure | undefined): string[] {
  if (!f) return [];
  const d = f.error.details;
  if (!d) return [f.error.message];
  return Object.entries(d)
    .filter(([k]) => !(f.rows && /^entries\.\d+\./.test(k)))
    .map(([, v]) => v.join(" "));
}

const ordinal = (n: number) => (n === 1 ? "1st" : n === 2 ? "2nd" : n === 3 ? "3rd" : `${n}th`);

export function InningsBlock(p: InningsBlockProps) {
  const { index, inn, onChange, teams, battingTeamName, bowlingTeamId, bowlingTeamName, view, stale, failures, locked } = p;
  const ref = useReference(true);
  const k = (part: string) => failures[`inn${index}.${part}`];
  const metaErr = k("meta")?.error;
  const setMeta = <K extends keyof InningsDraft["meta"]>(key: K, v: InningsDraft["meta"][K]) => onChange((x) => ({ ...x, meta: { ...x.meta, [key]: v } }));
  const setExtra = (key: keyof InningsDraft["extras"], v: string) => onChange((x) => ({ ...x, extras: { ...x.extras, [key]: v } }));
  const { battingSide: batSheetPlayers, bowlingSide: bowlSheetPlayers } = p;
  const teamReady = !!inn.battingTeamId && !!bowlingTeamId;
  const messages = ["meta", "extras", "batting", "bowling", "fow", "teamMilestones"].flatMap((s) => looseErrors(k(s)));

  return (
    <section aria-label={`${ordinal(inn.number)} innings`} className="@container border-t-2 border-brand">
      {/* Innings bar: the dark strip on the paper card. */}
      <div className="flex flex-wrap items-center gap-x-5 gap-y-2 bg-brand px-4 py-2 text-brand-foreground">
        <h2 className="font-display text-xl font-bold">{ordinal(inn.number)} innings</h2>
        <div className="flex items-center gap-2 text-sm">
          <span className="opacity-75">Innings of</span>
          <SimpleSelect
            className="h-8 w-56 border-brand-line bg-transparent text-brand-foreground [&_svg]:text-brand-foreground/70"
            options={teams.map((t) => ({ value: t.id, label: t.name }))}
            value={inn.battingTeamId || null}
            onChange={(v) => onChange((x) => ({ ...x, battingTeamId: v ?? "" }))}
            placeholder="Batting team"
            disabled={locked || teams.length < 2}
          />
        </div>
        {view && (
          <div className="ml-auto font-display text-lg font-semibold tabular-nums" aria-label="Saved score">
            <Computed value={view.summary.grand_total.display} stale={stale} />/<Computed value={view.summary.computed_wickets.display} stale={stale} />
            <span className="ml-1.5 text-sm font-medium opacity-75">({view.summary.overs_for_rate.overs} ov)</span>
          </div>
        )}
      </div>

      <div className="grid gap-x-6 gap-y-2 bg-card px-4 py-2.5 [grid-template-columns:repeat(auto-fit,minmax(12.5rem,1fr))]">
        <LineField label="Started at" htmlFor={`st-${index}`} error={errorFor(metaErr, "started_at")}>
          <LineInput id={`st-${index}`} type="time" disabled={locked} value={inn.meta.startedAt} onChange={(e) => setMeta("startedAt", e.target.value)} />
        </LineField>
        <LineField label="Finished at" htmlFor={`fi-${index}`} error={errorFor(metaErr, "finished_at")}>
          <LineInput id={`fi-${index}`} type="time" disabled={locked} value={inn.meta.finishedAt} onChange={(e) => setMeta("finishedAt", e.target.value)} />
        </LineField>
        <LineField label="Captain" error={errorFor(metaErr, "captain_player_id")}>
          <PlayerCell
            line
            teamId={inn.battingTeamId}
            teamName={battingTeamName}
            value={inn.meta.captain}
            onChange={(v) => setMeta("captain", v)}
            sheetPlayers={batSheetPlayers}
            disabled={locked || !teamReady}
            aria-label="Captain"
          />
        </LineField>
        <LineField label="Wicket keeper" error={errorFor(metaErr, "wicketkeeper_player_id")}>
          <PlayerCell
            line
            teamId={inn.battingTeamId}
            teamName={battingTeamName}
            value={inn.meta.keeper}
            onChange={(v) => setMeta("keeper", v)}
            sheetPlayers={batSheetPlayers}
            disabled={locked || !teamReady}
            aria-label="Wicket keeper"
          />
        </LineField>
        <LineField label="Innings" error={errorFor(metaErr, "status", "closure")}>
          <SimpleSelect
            className={lineControl}
            options={[
              { value: "in_progress", label: "In progress" },
              { value: "all_out", label: "Closed: all out" },
              { value: "overs_complete", label: "Closed: overs complete" },
              { value: "declared", label: "Closed: declared" },
              { value: "target_reached", label: "Closed: target reached" },
              { value: "abandoned", label: "Closed: abandoned" },
              { value: "other", label: "Closed: other" },
            ]}
            value={inn.meta.status === "closed" ? inn.meta.closure || "other" : inn.meta.status === "in_progress" ? "in_progress" : null}
            onChange={(v) =>
              onChange((x) => ({
                ...x,
                meta: { ...x.meta, status: !v ? "not_started" : v === "in_progress" ? "in_progress" : "closed", closure: v && v !== "in_progress" ? v : "" },
              }))
            }
            placeholder="Not started"
            noneLabel="Not started"
            disabled={locked}
          />
        </LineField>
      </div>

      {!teamReady && (
        <p className="border-t bg-muted/60 px-4 py-2 text-sm text-muted-foreground">Choose both teams and the toss in the match details to start this innings.</p>
      )}
      {messages.length > 0 && (
        <div role="alert" className="border-t border-destructive/40 bg-destructive/8 px-4 py-2 text-sm text-destructive">
          {messages.map((m, i) => (
            <div key={i}>{m}</div>
          ))}
        </div>
      )}

      {/* Batting and bowling, side by side when there is room, as on the card. */}
      <div className="grid gap-4 border-t px-4 py-3 @[78rem]:grid-cols-[minmax(0,1.62fr)_minmax(0,1fr)]">
        <BattingTable {...p} bowlSheetPlayers={bowlSheetPlayers} batSheetPlayers={batSheetPlayers} disabled={locked || !teamReady} failure={k("batting")} dismissals={ref.data?.dismissal_types ?? []} />
        <BowlingTable {...p} bowlSheetPlayers={bowlSheetPlayers} disabled={locked || !teamReady} failure={k("bowling")} bowlingTypes={ref.data?.bowling_types ?? []} />
      </div>

      {/* Lower band of the card. */}
      <div className="grid gap-x-6 gap-y-4 border-t px-4 py-3 @[60rem]:grid-cols-2 @[104rem]:grid-cols-[minmax(0,1.2fr)_17rem_minmax(0,1.3fr)_minmax(0,0.75fr)]">
        <div className="space-y-3">
          <BatterMilestones inn={inn} onChange={onChange} disabled={locked} failure={k("batting")} />
          <div>
            <BandTitle>Extras</BandTitle>
            <table className="sheet-grid">
              <thead>
                <tr>
                  <th className="num">Byes</th>
                  <th className="num">Leg byes</th>
                  <th className="num">Wides</th>
                  <th className="num">No balls</th>
                </tr>
              </thead>
              <tbody>
                <tr>
                  {(["byes", "legByes", "wides", "noBalls"] as const).map((key) => (
                    <td key={key}>
                      <NumCell aria-label={key} value={inn.extras[key]} onValue={(v) => setExtra(key, v)} disabled={locked} invalid={!!errorFor(k("extras")?.error, snake(key))} title={errorFor(k("extras")?.error, snake(key))} />
                    </td>
                  ))}
                </tr>
              </tbody>
            </table>
          </div>
          <TeamMilestones inn={inn} onChange={onChange} disabled={locked} error={k("teamMilestones")} />
        </div>

        <div className="space-y-4 @[104rem]:contents">
        <TotalsPanel inn={inn} view={view} stale={stale} disabled={locked} onPenalty={(v) => setExtra("penalty", v)} onDuration={(v) => setMeta("duration", v)} penaltyError={errorFor(k("extras")?.error, "penalty_runs")} />

        <div className="space-y-3">
          <FowGrid inn={inn} onChange={onChange} disabled={locked} failure={k("fow")} />
          <div className="grid grid-cols-2 gap-x-5 gap-y-2 text-sm">
            <LineField label="In" htmlFor={`ov-${index}`} error={errorFor(metaErr, "overs")}>
              <div className="flex items-end gap-2">
                <LineInput id={`ov-${index}`} inputMode="decimal" className="text-right tabular" placeholder="19.4" disabled={locked} value={inn.meta.overs} onChange={(e) => setMeta("overs", e.target.value.replace(/[^\d.]/g, ""))} />
                <span className="pb-1.5 text-muted-foreground">overs</span>
              </div>
            </LineField>
            <LineField label="For" htmlFor={`wk-${index}`} error={errorFor(metaErr, "wickets")}>
              <div className="flex items-end gap-2">
                <LineInput id={`wk-${index}`} inputMode="numeric" className="text-right tabular" disabled={locked} value={inn.meta.wickets} onChange={(e) => setMeta("wickets", e.target.value.replace(/\D/g, ""))} />
                <span className="pb-1.5 text-muted-foreground">wkts</span>
              </div>
            </LineField>
            <div className="flex justify-between border-b border-dashed py-1.5">
              <span className="text-muted-foreground">Runs per wicket</span>
              <Computed className="font-semibold" value={view?.summary.runs_per_wicket.display} stale={stale} />
            </div>
            <div className="flex justify-between border-b border-dashed py-1.5">
              <span className="text-muted-foreground">Run rate</span>
              <Computed className="font-semibold" value={view?.summary.run_rate.display} stale={stale} />
            </div>
          </div>
        </div>

        </div>

        <div className="flex flex-col @[60rem]:col-span-2 @[104rem]:col-span-1">
          <BandTitle>Comments</BandTitle>
          <textarea
            aria-label="Comments"
            className="min-h-28 flex-1 resize-y rounded-sm border bg-card p-2 text-sm outline-none focus:border-ring focus:ring-2 focus:ring-ring/30"
            disabled={locked}
            value={inn.meta.comments}
            onChange={(e) => setMeta("comments", e.target.value)}
          />
        </div>
      </div>
      <span className="sr-only">
        Batting {battingTeamName}, bowling {bowlingTeamName}
      </span>
    </section>
  );
}

const snake = (s: string) => s.replace(/[A-Z]/g, (m) => "_" + m.toLowerCase());

function BandTitle({ children, aside }: { children: ReactNode; aside?: ReactNode }) {
  return (
    <div className="mb-1 flex items-baseline justify-between gap-2">
      <h3 className="font-display text-[15px] font-semibold">{children}</h3>
      {aside && <span className="text-xs text-muted-foreground">{aside}</span>}
    </div>
  );
}

// ── Batting ────────────────────────────────────────────────────────────

function BattingTable({ inn, onChange, battingTeamName, bowlingTeamId, bowlingTeamName, disabled, failure, dismissals, bowlSheetPlayers, batSheetPlayers }: InningsBlockProps & {
  disabled?: boolean;
  failure?: SaveFailure;
  dismissals: Q.RefItem[];
  bowlSheetPlayers: PickedPlayer[];
  batSheetPlayers: PickedPlayer[];
}) {
  const upd = (i: number, patch: Partial<BatRow>) => onChange((x) => ({ ...x, batting: x.batting.map((r, j) => (j === i ? { ...r, ...patch } : r)) }));
  const flags = (id: string) => dismissals.find((d) => d.id === id)?.flags as Record<string, unknown> | undefined;
  const used = new Set(inn.batting.map((r) => r.player?.id).filter(Boolean));
  return (
    <div className="min-w-0">
      <BandTitle aside={`${battingTeamName || "Batting side"}`}>Batting</BandTitle>
      <div className="overflow-x-auto" data-grid>
        <table className="sheet-grid min-w-[46rem]">
          <colgroup>
            <col className="w-8" />
            <col />
            <col className="w-[8.5rem]" />
            <col className="w-[18%]" />
            <col className="w-[18%]" />
            <col className="w-14" />
            <col className="w-12" />
            <col className="w-12" />
            <col className="w-10" />
            <col className="w-10" />
          </colgroup>
          <thead>
            <tr>
              <th />
              <th>Batter</th>
              <th>How out</th>
              <th>Fielder</th>
              <th>Bowler</th>
              <th className="num">Runs</th>
              <th className="num">Min</th>
              <th className="num">Balls</th>
              <th className="num">4s</th>
              <th className="num">6s</th>
            </tr>
          </thead>
          <tbody>
            {inn.batting.map((r, i) => {
              const fl = flags(r.how);
              const noBowler = !r.how || fl?.bowler_rule === "forbidden";
              const noFielder = !r.how || fl?.fielder_rule === "forbidden";
              const e = (...f: string[]) => rowError(failure, i, ...f);
              return (
                <tr key={i}>
                  <td className="rowno">{i + 1})</td>
                  <td>
                    <PlayerCell
                      r={i}
                      c="bat"
                      aria-label={`Batter ${i + 1}`}
                      teamId={inn.battingTeamId}
                      teamName={battingTeamName}
                      value={r.player}
                      onChange={(v) => upd(i, { player: v })}
                      sheetPlayers={batSheetPlayers.filter((p) => !used.has(p.id) || p.id === r.player?.id)}
                      disabled={disabled}
                      invalid={!!e("player_id", "batting_position")}
                      title={e("player_id", "batting_position")}
                    />
                  </td>
                  <td>
                    <SelectCell r={i} c="how" aria-label={`How out, batter ${i + 1}`} value={r.how} onValue={(v) => upd(i, { how: v })} disabled={disabled || !r.player} invalid={!!e("dismissal_type_id")} title={e("dismissal_type_id")}>
                      <option value="">{r.player ? "Did not bat" : ""}</option>
                      {dismissals.map((d) => (
                        <option key={d.id} value={d.id} disabled={!d.is_active && d.id !== r.how}>
                          {d.name}
                        </option>
                      ))}
                    </SelectCell>
                  </td>
                  <td>
                    <PlayerCell
                      r={i}
                      c="fielder"
                      aria-label={`Fielder, batter ${i + 1}`}
                      teamId={bowlingTeamId}
                      teamName={bowlingTeamName}
                      value={r.fielder}
                      onChange={(v) => upd(i, { fielder: v })}
                      substitute={{ name: r.fielderName, onChange: (n) => upd(i, { fielderName: n }) }}
                      sheetPlayers={bowlSheetPlayers}
                      disabled={disabled || noFielder}
                      invalid={!!e("fielder_player_id", "fielder_name")}
                      title={e("fielder_player_id", "fielder_name")}
                    />
                  </td>
                  <td>
                    <PlayerCell
                      r={i}
                      c="bowler"
                      aria-label={`Bowler, batter ${i + 1}`}
                      teamId={bowlingTeamId}
                      teamName={bowlingTeamName}
                      value={r.bowler}
                      onChange={(v) => upd(i, { bowler: v })}
                      sheetPlayers={bowlSheetPlayers}
                      disabled={disabled || noBowler}
                      invalid={!!e("bowler_player_id")}
                      title={e("bowler_player_id")}
                    />
                  </td>
                  {(["runs", "minutes", "balls", "fours", "sixes"] as const).map((key) => (
                    <td key={key}>
                      <NumCell r={i} c={key} aria-label={`${key}, batter ${i + 1}`} value={r[key]} onValue={(v) => upd(i, { [key]: v })} disabled={disabled || !r.player} invalid={!!e(key)} title={e(key)} />
                    </td>
                  ))}
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
      {inn.batting.length < MAX_ROWS && (
        <Button variant="ghost" size="sm" className="mt-1 text-muted-foreground" disabled={disabled} onClick={() => onChange((x) => ({ ...x, batting: [...x.batting, blankBat()] }))}>
          <Plus /> Add a batter row
        </Button>
      )}
    </div>
  );
}

// ── Bowling ────────────────────────────────────────────────────────────

function BowlingTable({ inn, onChange, view, stale, bowlingTeamId, bowlingTeamName, disabled, failure, bowlingTypes, bowlSheetPlayers }: InningsBlockProps & {
  disabled?: boolean;
  failure?: SaveFailure;
  bowlingTypes: Q.RefItem[];
  bowlSheetPlayers: PickedPlayer[];
}) {
  const upd = (i: number, patch: Partial<BowlRow>) => onChange((x) => ({ ...x, bowling: x.bowling.map((r, j) => (j === i ? { ...r, ...patch } : r)) }));

  /** Choosing a bowler fills in their main bowling type; it stays editable,
   *  and a type the scorer picks meanwhile is kept. */
  async function chooseBowler(i: number, player: PickedPlayer | null) {
    if (player && player.id === inn.bowling[i]?.player?.id) return;
    upd(i, { player, type: "" });
    if (!player) return;
    const type = await PlayerService.Get(player.id).then((d) => d?.bowling_types?.[0]?.id, () => undefined);
    if (!type || !bowlingTypes.some((t) => t.id === type && t.is_active)) return;
    onChange((x) => ({ ...x, bowling: x.bowling.map((r, j) => (j === i && r.player?.id === player.id && !r.type ? { ...r, type } : r)) }));
  }
  const used = new Set(inn.bowling.map((r) => r.player?.id).filter(Boolean));
  const keys = ["overs", "maidens", "runs", "wickets", "wides", "noBalls"] as const;
  const goField: Record<(typeof keys)[number], string> = { overs: "overs", maidens: "maidens", runs: "runs_conceded", wickets: "wickets", wides: "wides", noBalls: "no_balls" };
  return (
    <div className="min-w-0">
      <BandTitle aside={bowlingTeamName || "Bowling side"}>Bowlers</BandTitle>
      <div className="overflow-x-auto" data-grid>
        <table className="sheet-grid min-w-[31rem]">
          <colgroup>
            <col className="w-8" />
            <col />
            <col className="w-12" />
            <col className="w-10" />
            <col className="w-11" />
            <col className="w-10" />
            <col className="w-10" />
            <col className="w-10" />
            <col className="w-[7.5rem]" />
          </colgroup>
          <thead>
            <tr>
              <th />
              <th>Bowler</th>
              <th className="num">O</th>
              <th className="num">M</th>
              <th className="num">R</th>
              <th className="num">W</th>
              <th className="num">WD</th>
              <th className="num">NB</th>
              <th>Bowler type</th>
            </tr>
          </thead>
          <tbody>
            {inn.bowling.map((r, i) => {
              const e = (...f: string[]) => rowError(failure, i, ...f);
              return (
                <tr key={i}>
                  <td className="rowno">{i + 1})</td>
                  <td>
                    <PlayerCell
                      r={i}
                      c="bowler"
                      aria-label={`Bowler ${i + 1}`}
                      teamId={bowlingTeamId}
                      teamName={bowlingTeamName}
                      value={r.player}
                      onChange={(v) => void chooseBowler(i, v)}
                      sheetPlayers={bowlSheetPlayers.filter((p) => !used.has(p.id) || p.id === r.player?.id)}
                      disabled={disabled}
                      invalid={!!e("player_id")}
                      title={e("player_id")}
                    />
                  </td>
                  {keys.map((key) => (
                    <td key={key}>
                      <NumCell
                        r={i}
                        c={key}
                        aria-label={`${key}, bowler ${i + 1}`}
                        overs={key === "overs"}
                        value={r[key]}
                        onValue={(v) => upd(i, { [key]: v })}
                        disabled={disabled || !r.player}
                        invalid={!!e(goField[key])}
                        title={e(goField[key])}
                      />
                    </td>
                  ))}
                  <td>
                    <SelectCell r={i} c="type" aria-label={`Bowler type ${i + 1}`} value={r.type} onValue={(v) => upd(i, { type: v })} disabled={disabled || !r.player} invalid={!!e("bowling_type_id")} title={e("bowling_type_id")}>
                      <option value="" />
                      {bowlingTypes.map((t) => (
                        <option key={t.id} value={t.id} disabled={!t.is_active && t.id !== r.type}>
                          {t.name}
                        </option>
                      ))}
                    </SelectCell>
                  </td>
                </tr>
              );
            })}
          </tbody>
          <tfoot>
            <tr>
              <td />
              <td className="px-2 text-sm text-muted-foreground" colSpan={3}>
                Bowling extras &amp; other dismissals
              </td>
              <td className="px-2 text-right text-sm">
                <Computed value={view?.bowling_extras.runs.display} stale={stale} />
              </td>
              <td className="px-2 text-right text-sm">
                <Computed value={view?.bowling_extras.wickets.display} stale={stale} />
              </td>
              <td colSpan={3} />
            </tr>
            <tr className="font-semibold">
              <td />
              <td className="px-2 font-display">Totals</td>
              <td className="px-2 text-right">
                <Computed value={view?.bowling_totals.overs?.overs} stale={stale} />
              </td>
              <td />
              <td className="px-2 text-right">
                <Computed value={view?.bowling_totals.runs.display} stale={stale} />
              </td>
              <td className="px-2 text-right">
                <Computed value={view?.bowling_totals.wickets.display} stale={stale} />
              </td>
              <td colSpan={3} />
            </tr>
          </tfoot>
        </table>
      </div>
      {inn.bowling.length < MAX_ROWS && (
        <Button variant="ghost" size="sm" className="mt-1 text-muted-foreground" disabled={disabled} onClick={() => onChange((x) => ({ ...x, bowling: [...x.bowling, blankBowl()] }))}>
          <Plus /> Add a bowler row
        </Button>
      )}
    </div>
  );
}

// ── Lower band ─────────────────────────────────────────────────────────

/** BatterMilestones lists each batter who reached 50, with the minutes and
 *  balls taken to 50 and 100, as on the card, and to 150, 200… when reached. */
function BatterMilestones({ inn, onChange, disabled, failure }: { inn: InningsDraft; onChange: InningsBlockProps["onChange"]; disabled?: boolean; failure?: SaveFailure }) {
  const marks = milestoneColumns(inn.batting);
  const rows = inn.batting.map((r, i) => ({ r, i })).filter(({ r }) => r.player && marks.some((m) => milestoneOpen(r, m)));
  const upd = (i: number, runs: number, key: keyof MB, v: string) =>
    onChange((x) => ({
      ...x,
      batting: x.batting.map((r, j) => (j === i ? { ...r, milestones: { ...r.milestones, [runs]: { ...(r.milestones[runs] ?? { minutes: "", balls: "" }), [key]: v } } } : r)),
    }));
  const errorFields = marks.flatMap((_, n) => ["milestone_runs", "minutes", "balls"].map((f) => `milestones.${n}.${f}`));
  return (
    <div className="min-w-0">
      <BandTitle>Batter milestones</BandTitle>
      <div className="overflow-x-auto">
        <table className="sheet-grid" style={{ minWidth: `${8 + marks.length * 7}rem` }}>
          <colgroup>
            <col />
            {marks.map((m) => [<col key={m + "m"} className="w-14" />, <col key={m + "b"} className="w-14" />])}
          </colgroup>
          <thead>
            <tr>
              <th rowSpan={2}>Batter</th>
              {marks.map((m) => (
                <th key={m} colSpan={2} className="text-center!">
                  {m}
                </th>
              ))}
            </tr>
            <tr>
              {marks.map((m) => [
                <th key={m + "m"} className="num">
                  Min
                </th>,
                <th key={m + "b"} className="num">
                  Balls
                </th>,
              ])}
            </tr>
          </thead>
          <tbody>
            {rows.length === 0 && (
              <tr>
                <td colSpan={1 + marks.length * 2} className="px-2 text-sm text-muted-foreground">
                  Batters who score 50 or more appear here.
                </td>
              </tr>
            )}
            {rows.map(({ r, i }) => {
              const err = rowError(failure, i, ...errorFields);
              return (
                <tr key={i} title={err}>
                  <td className={cn("truncate px-2 text-sm", err && "text-destructive")}>{r.player?.name}</td>
                  {marks.flatMap((m) =>
                    (["minutes", "balls"] as const).map((key) => (
                      <td key={`${m}${key}`}>
                        <NumCell
                          aria-label={`${r.player?.name} ${m} ${key}`}
                          value={r.milestones[m]?.[key] ?? ""}
                          onValue={(v) => upd(i, m, key, v)}
                          disabled={disabled || !milestoneOpen(r, m)}
                          invalid={!!err && milestoneOpen(r, m)}
                        />
                      </td>
                    )),
                  )}
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
    </div>
  );
}

function TeamMilestones({ inn, onChange, disabled, error }: { inn: InningsDraft; onChange: InningsBlockProps["onChange"]; disabled?: boolean; error?: SaveFailure }) {
  const upd = (i: number, key: keyof MB, v: string) => onChange((x) => ({ ...x, teamMilestones: x.teamMilestones.map((m, j) => (j === i ? { ...m, [key]: v } : m)) }));
  return (
    <div>
      <BandTitle>Team milestones</BandTitle>
      <div className="overflow-x-auto">
        <table className="sheet-grid min-w-[30rem]">
          <thead>
            <tr>
              {TEAM_MILESTONES.map((r) => (
                <th key={r} colSpan={2} className="text-center!">
                  {r} runs in
                </th>
              ))}
            </tr>
            <tr>
              {TEAM_MILESTONES.map((r) => [
                <th key={r + "m"} className="num text-xs! font-medium!">
                  Min
                </th>,
                <th key={r + "b"} className="num text-xs! font-medium!">
                  Balls
                </th>,
              ])}
            </tr>
          </thead>
          <tbody>
            <tr>
              {TEAM_MILESTONES.map((r, i) => [
                <td key={r + "m"}>
                  <NumCell aria-label={`Team ${r} minutes`} value={inn.teamMilestones[i].minutes} onValue={(v) => upd(i, "minutes", v)} disabled={disabled} invalid={!!error} />
                </td>,
                <td key={r + "b"}>
                  <NumCell aria-label={`Team ${r} balls`} value={inn.teamMilestones[i].balls} onValue={(v) => upd(i, "balls", v)} disabled={disabled} invalid={!!error} />
                </td>,
              ])}
            </tr>
          </tbody>
        </table>
      </div>
    </div>
  );
}

/** TotalsPanel is the card's inverted totals box, the sheet's focal point. */
function TotalsPanel({ inn, view, stale, disabled, onPenalty, onDuration, penaltyError }: {
  inn: InningsDraft;
  view?: Q.InningsView;
  stale: boolean;
  disabled?: boolean;
  onPenalty: (v: string) => void;
  onDuration: (v: string) => void;
  penaltyError?: string;
}) {
  const s = view?.summary;
  const line = "flex items-center justify-between gap-3 border-b border-brand-line py-1.5";
  return (
    <div className="flex flex-col gap-2">
      <div className="rounded-md bg-brand px-4 pt-2 pb-3 text-brand-foreground" aria-label="Innings totals">
        <div className={line}>
          <span className="font-display text-[15px] font-semibold">Runs scored by bat</span>
          <Computed className="font-display text-lg font-semibold" value={s?.runs_by_bat.display} stale={stale} />
        </div>
        <div className={line}>
          <span className="font-display text-[15px] font-semibold">Extra total</span>
          <Computed className="font-display text-lg font-semibold" value={s?.extras_total.display} stale={stale} />
        </div>
        <div className={line}>
          <label htmlFor={`pen-${inn.number}`} className="font-display text-[15px] font-semibold">
            Penalty runs
          </label>
          <input
            id={`pen-${inn.number}`}
            inputMode="numeric"
            disabled={disabled}
            value={inn.extras.penalty}
            title={penaltyError}
            aria-invalid={!!penaltyError || undefined}
            onChange={(e) => onPenalty(e.target.value.replace(/\D/g, ""))}
            className="h-8 w-16 rounded-sm border border-brand-line bg-transparent px-2 text-right font-display text-lg font-semibold tabular-nums text-brand-foreground outline-none focus:border-primary focus:ring-2 focus:ring-primary/50 aria-invalid:border-destructive"
          />
        </div>
        <div className="mt-2 flex items-end justify-between gap-3 border-l-4 border-primary pl-3">
          <span className="font-display text-xl leading-tight font-bold">Grand total</span>
          <span className="font-display text-[2.75rem] leading-none font-bold tabular-nums">
            <Computed value={s?.grand_total.display} stale={stale} />
            <span className="text-2xl opacity-70">
              /<Computed value={s?.computed_wickets.display} stale={stale} />
            </span>
          </span>
        </div>
      </div>
      <LineField label="Total innings time" htmlFor={`dur-${inn.number}`}>
        <div className="flex items-end gap-2">
          <LineInput id={`dur-${inn.number}`} inputMode="numeric" className="text-right tabular" disabled={disabled} value={inn.meta.duration} placeholder={s?.duration_from_times.null ? "" : s?.duration_from_times.display} onChange={(e) => onDuration(e.target.value.replace(/\D/g, ""))} />
          <span className="pb-1.5 text-sm text-muted-foreground">mins</span>
        </div>
      </LineField>
      {stale && <p className="text-xs text-muted-foreground">Totals update when you save the sheet.</p>}
    </div>
  );
}

/** FowGrid is the card's fall-of-wickets grid: score, the outgoing batter's
 *  number on the card (OG Bat) and the over, for wickets 1 to 10. */
function FowGrid({ inn, onChange, disabled, failure }: { inn: InningsDraft; onChange: InningsBlockProps["onChange"]; disabled?: boolean; failure?: SaveFailure }) {
  const upd = (i: number, key: "score" | "ogBat" | "over", v: string) => onChange((x) => ({ ...x, fow: x.fow.map((f, j) => (j === i ? { ...f, [key]: v } : f)) }));
  const rows: { key: "score" | "ogBat" | "over"; label: string; go: string }[] = [
    { key: "score", label: "Score", go: "score" },
    { key: "ogBat", label: "OG Bat", go: "outgoing_batting_entry_id" },
    { key: "over", label: "Over", go: "over" },
  ];
  const ogMax = Math.max(BAT_ROWS, inn.batting.length);
  return (
    <div>
      <BandTitle aside="OG Bat is the outgoing batter's number on the card">Fall of wickets</BandTitle>
      <div className="overflow-x-auto" data-grid>
        <table className="sheet-grid min-w-[28rem]">
          <colgroup>
            <col className="w-[4.5rem]" />
          </colgroup>
          <thead>
            <tr>
              <th className="bg-brand! text-brand-foreground!">FOW</th>
              {inn.fow.map((_, i) => (
                <th key={i} className="text-center!">
                  {i + 1}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {rows.map((row, ri) => (
              <tr key={row.key}>
                <th scope="row" className="bg-brand px-2 text-left font-display text-[13.5px] font-semibold text-brand-foreground">
                  {row.label}
                </th>
                {inn.fow.map((f, i) => {
                  const e = rowError(failure, i, row.go, "wicket_number");
                  const og = row.key === "ogBat" && f.ogBat && Number(f.ogBat) > ogMax;
                  return (
                    <td key={i}>
                      <NumCell
                        r={ri}
                        c={`w${i}`}
                        aria-label={`Wicket ${i + 1} ${row.label}`}
                        overs={row.key === "over"}
                        value={f[row.key]}
                        onValue={(v) => upd(i, row.key, v)}
                        disabled={disabled}
                        invalid={!!e || !!og}
                        title={e ?? (og ? `There is no batter ${f.ogBat} on the card.` : undefined)}
                        className="px-1 text-center"
                      />
                    </td>
                  );
                })}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}
