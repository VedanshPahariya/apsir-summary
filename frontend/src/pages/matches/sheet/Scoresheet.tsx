import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useNavigate } from "react-router";
import { Save, Undo2 } from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { useSidebar } from "@/components/ui/sidebar";
import { UpcaLogo } from "@/components/brand";
import { Spinner } from "@/components/common/page";
import type { Q } from "@/lib/api";
import type { C } from "@/lib/api";
import { useReference, useTeamOptions } from "@/lib/refdata";
import { cn } from "@/lib/utils";
import { useMatchEdit } from "../edit";
import { adoptSaved, blankSheet, creditKeeper, describeDirt, diff, firstBattingTeam, followMatchTime, fromScorecard, type InningsDraft, isDirty, otherTeam, type PickedPlayer, playersNeeded, type SheetDraft } from "./draft";
import { FooterBlock } from "./FooterBlock";
import { HeaderBlock, missingError, missingHeaderFields } from "./HeaderBlock";
import { InningsBlock } from "./InningsBlock";
import { saveSheet, type SaveFailure } from "./save";
import { TeamCheckProvider } from "./TeamCheck";
import { skipUnsavedCheck, UnsavedGuard } from "./UnsavedGuard";

const nobody: PickedPlayer[] = [];

/** A new match's draft and any save failure survive the move from
 *  /matches/new to /matches/<id> once the match is created. */
const handover = new Map<string, { draft: SheetDraft; failures: Record<string, SaveFailure> }>();

export interface ScoresheetProps {
  /** Go's scorecard; undefined for a new match. */
  sc?: Q.Scorecard;
  refetch?: () => Promise<Q.Scorecard | undefined>;
  locked?: boolean;
}

/**
 * Scoresheet is the UPCA paper card as one editable page: match details,
 * both innings (batting, bowling, milestones, extras, totals, fall of
 * wickets, comments) and the result and officials. One Save writes
 * everything through Go's commands; squads are built from the players the
 * sheet names.
 */
export function Scoresheet({ sc, refetch, locked }: ScoresheetProps) {
  const nav = useNavigate();
  const run = useMatchEdit();
  const matchId = sc?.match.id ?? null;
  const base = useMemo(() => (sc ? fromScorecard(sc) : blankSheet()), [sc]);
  const pending = matchId ? handover.get(matchId) : undefined;
  const [draft, setDraft] = useState<SheetDraft>(() => (pending ? adoptSaved(pending.draft, base) : base));
  const [failures, setFailures] = useState<Record<string, SaveFailure>>(() => pending?.failures ?? {});
  const [saving, setSaving] = useState(false);
  useEffect(() => {
    if (matchId) handover.delete(matchId);
  }, [matchId]);

  // Pick up changes from sync while the scorer has nothing unsaved.
  const lastBase = useRef(base);
  useEffect(() => {
    if (lastBase.current === base) return;
    const prev = lastBase.current;
    lastBase.current = base;
    setDraft((d) => {
      if (!saving && !isDirty(diff(prev, d))) return base;
      // Keep the edits, but adopt what a partial save created, so a retry
      // updates it instead of creating it twice.
      return adoptSaved(d, base);
    });
  }, [base, saving]);

  const dirt = useMemo(() => diff(base, draft), [base, draft]);
  const dirty = !sc || isDirty(dirt);
  const changes = sc ? describeDirt(dirt) : [];

  // The card is wide: give it the whole window while it is open.
  const { open, setOpen } = useSidebar();
  const wasOpen = useRef(open);
  useEffect(() => {
    const prev = wasOpen.current;
    setOpen(false);
    return () => setOpen(prev);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const reference = useReference(true);
  const keeperOnly = useMemo(() => new Set((reference.data?.dismissal_types ?? []).filter((t) => t.flags?.fielder_must_be_keeper).map((t) => t.id)), [reference.data]);
  const wicketTypes = useMemo(() => (reference.data ? new Set((reference.data.dismissal_types ?? []).filter((t) => t.flags?.counts_as_wicket).map((t) => t.id)) : undefined), [reference.data]);
  const teamOptions = useTeamOptions();
  const teamName = useCallback(
    (id: string) => {
      if (!id) return "";
      if (sc?.match.team_a.id === id) return sc.match.team_a.name;
      if (sc?.match.team_b.id === id) return sc.match.team_b.name;
      return teamOptions.data?.find((t) => t.value === id)?.label ?? "";
    },
    [sc, teamOptions.data],
  );
  const h = draft.header;
  const teams = [h.team_a_id, h.team_b_id].filter(Boolean).map((id) => ({ id, name: teamName(id) }));

  function setHeader(next: C.MatchHeaderInput) {
    setDraft((d) => {
      const out: SheetDraft = { ...d, header: next, innings: [followMatchTime(d.innings[0], d.header.match_time, next.match_time), d.innings[1]] };
      const teamsOrToss = next.team_a_id !== d.header.team_a_id || next.team_b_id !== d.header.team_b_id || next.toss_winner_team_id !== d.header.toss_winner_team_id || next.toss_decision !== d.header.toss_decision;
      if (teamsOrToss && !d.innings[0].id && !d.innings[1].id && next.team_a_id && next.team_b_id) {
        const first = firstBattingTeam(next);
        out.innings = [
          { ...out.innings[0], battingTeamId: first },
          { ...out.innings[1], battingTeamId: otherTeam(next, first) },
        ];
      }
      return out;
    });
  }

  function setInnings(i: 0 | 1, fn: (inn: InningsDraft) => InningsDraft) {
    setDraft((d) => {
      const next = fn(d.innings[i]);
      const innings: [InningsDraft, InningsDraft] = i === 0 ? [next, d.innings[1]] : [d.innings[0], next];
      // The other innings bats the other side, until it has been saved.
      if (next.battingTeamId !== d.innings[i].battingTeamId) {
        const o = i === 0 ? 1 : 0;
        if (!innings[o].id) innings[o] = { ...innings[o], battingTeamId: otherTeam(d.header, next.battingTeamId) };
      }
      // The keeper is often written after the stumping, on the other innings.
      if (next.meta.keeper && next.meta.keeper.id !== d.innings[i].meta.keeper?.id) {
        const o = i === 0 ? 1 : 0;
        if (innings[o].battingTeamId === otherTeam(d.header, next.battingTeamId)) innings[o] = creditKeeper(innings[o], next.meta.keeper, keeperOnly);
      }
      return { ...d, innings };
    });
  }

  // Everyone the sheet names, by side. A side's bowlers and fielders are
  // offered first when it bats, and its batters when it bowls.
  const named = useMemo(() => playersNeeded(draft), [draft]);

  // Man of the match: anyone named on the sheet or already in a squad.
  const motmOptions = useMemo(() => {
    const out = new Map<string, { value: string; label: string; hint?: string }>();
    for (const sq of sc?.squads ?? []) for (const p of sq.players ?? []) out.set(p.player.id, { value: p.player.id, label: p.player.name, hint: sq.team.name });
    for (const [teamId, players] of named) for (const p of players) out.set(p.id, { value: p.id, label: p.name, hint: teamName(teamId) });
    return [...out.values()].sort((a, b) => a.label.localeCompare(b.label));
  }, [sc, named, teamName]);

  async function save() {
    if (saving || locked) return;
    const missing = missingHeaderFields(draft.header);
    if (missing.length) {
      setFailures({ header: { key: "header", error: missingError(missing) } });
      toast.error(missingError(missing).message);
      window.scrollTo({ top: 0, behavior: "smooth" });
      return;
    }
    setSaving(true);
    setFailures({});
    const res = await saveSheet({
      run,
      matchId,
      draft,
      dirt,
      squads: sc?.squads ?? [],
      teamName,
      keeperOnly,
      wicketTypes,
      onCreated: (id) => handover.set(id, { draft, failures: {} }),
    });
    setSaving(false);
    if (res.failure) {
      const f = res.failures;
      setFailures(f);
      if (!matchId && res.id) {
        handover.set(res.id, { draft, failures: f });
        nav(`/matches/${res.id}`, { replace: true, state: skipUnsavedCheck });
      }
      requestAnimationFrame(() => document.querySelector("[aria-invalid=true], [role=alert]")?.scrollIntoView({ block: "center", behavior: "smooth" }));
      return;
    }
    toast.success(matchId ? "Sheet saved" : "Match summary saved");
    if (!matchId && res.id) {
      handover.delete(res.id);
      nav(`/matches/${res.id}`, { replace: true, state: skipUnsavedCheck });
      return;
    }
    const fresh = await refetch?.();
    if (fresh) {
      lastBase.current = fromScorecard(fresh);
      setDraft(fromScorecard(fresh));
    }
  }

  // Ctrl+S saves, as scorers expect from a desktop app.
  const saveRef = useRef(save);
  saveRef.current = save;
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "s") {
        e.preventDefault();
        void saveRef.current();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  const views = sc?.innings ?? [];
  const headerFailure = failures.header ?? failures.squads;
  const teamsLocked = !!sc && ((sc.innings ?? []).length > 0 || (sc.squads ?? []).length > 0);

  return (
    <div className="space-y-0">
      <UnsavedGuard when={!locked && isDirty(dirt)} />
      <div className={cn("overflow-hidden rounded-lg border bg-card", locked && "opacity-95")}>
        <div className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1 border-b px-4 pt-3 pb-2">
          <div className="flex items-center gap-3">
            <UpcaLogo />
            <div>
              <div className="font-display text-xl font-bold text-brand dark:text-foreground">Uttar Pradesh Cricket Association</div>
              <div className="text-xs text-muted-foreground">Affiliated to the Board of Control for Cricket in India</div>
            </div>
          </div>
          <div className="text-sm text-muted-foreground">Match summary sheet</div>
        </div>
        {headerFailure && (
          <div role="alert" className="border-b border-destructive/40 bg-destructive/8 px-4 py-2 text-sm text-destructive">
            {headerFailure.error.message}
          </div>
        )}
        <HeaderBlock value={draft.header} onChange={setHeader} err={failures.header?.error ?? null} locked={locked} teamsLocked={teamsLocked} />
        <TeamCheckProvider teams={teams} named={named} squads={sc?.squads ?? []}>
        {([0, 1] as const).map((i) => {
          const inn = draft.innings[i];
          const bowlingTeamId = otherTeam(h, inn.battingTeamId);
          return (
            <InningsBlock
              key={i}
              index={i}
              inn={inn}
              onChange={(fn) => setInnings(i, fn)}
              teams={teams}
              battingTeamName={teamName(inn.battingTeamId)}
              bowlingTeamId={bowlingTeamId}
              bowlingTeamName={teamName(bowlingTeamId)}
              battingSide={named.get(inn.battingTeamId) ?? nobody}
              bowlingSide={named.get(bowlingTeamId) ?? nobody}
              fieldingKeeper={draft.innings[i === 0 ? 1 : 0].battingTeamId === bowlingTeamId ? draft.innings[i === 0 ? 1 : 0].meta.keeper : null}
              view={views.find((v) => v.id === inn.id)}
              stale={dirt.innings[i].size > 0 || dirt.header}
              failures={failures}
              locked={locked}
            />
          );
        })}
        </TeamCheckProvider>
        <FooterBlock
          result={draft.result}
          officials={draft.officials}
          onResult={(r) => setDraft((d) => ({ ...d, result: r }))}
          onOfficials={(o) => setDraft((d) => ({ ...d, officials: o }))}
          teams={teams}
          players={motmOptions}
          resultErr={failures.result?.error}
          officialsErr={failures.officials?.error}
          locked={locked}
        />
      </div>

      {!locked && (
        <div className="sticky bottom-0 z-10 -mx-5 mt-4 border-t bg-card/95 px-5 py-2.5 backdrop-blur lg:-mx-6 lg:px-6">
          <div className="mx-auto flex max-w-[1880px] flex-wrap items-center gap-3">
            <div className="min-w-0 flex-1 text-sm">
              {!sc ? (
                <span className="text-muted-foreground">Fill in the match details, then as much of the card as you have. Save creates the match.</span>
              ) : dirty ? (
                <span>
                  <span className="mr-1.5 inline-block size-2 rounded-full bg-primary align-middle" aria-hidden />
                  Unsaved: <span className="text-muted-foreground">{changes.join("; ")}</span>
                </span>
              ) : (
                <span className="text-muted-foreground">All changes saved on this computer{sc.has_unsynced_changes ? ", waiting to sync" : ""}.</span>
              )}
            </div>
            <span className="hidden text-xs text-muted-foreground md:inline">Ctrl+S</span>
            {sc && (
              <Button variant="ghost" disabled={!dirty || saving} onClick={() => (setDraft(base), setFailures({}))}>
                <Undo2 /> Discard changes
              </Button>
            )}
            <Button onClick={() => void save()} disabled={saving || (!!sc && !dirty)} className="min-w-36">
              {saving ? <Spinner /> : <Save />} {sc ? "Save sheet" : "Save match summary"}
            </Button>
          </div>
        </div>
      )}
    </div>
  );
}
