import { useEffect, useState } from "react";
import { Link, useNavigate, useParams, useSearchParams } from "react-router";
import { ArrowLeft, Eye, FileDown, Lock, MapPin, MoreHorizontal, Pencil, Trash2, Trophy, Users } from "lucide-react";
import { toast } from "sonner";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { Confirm } from "@/components/common/confirm";
import { ErrorState, LoadingBlock, Page, Spinner } from "@/components/common/page";
import { MatchStatus } from "@/components/common/status";
import { ExportService, MatchService, type C, type Q } from "@/lib/api";
import { toAppError, type AppError } from "@/lib/apperror";
import { formatDate } from "@/lib/format";
import { useAction, useApi } from "@/lib/query";
import { MatchEditProvider, useMatchEdit } from "./edit";
import { History, OfficialsResult, Squads } from "./MatchSetup";
import { MatchHeaderForm, missingHeaderFields } from "./NewMatch";
import { Scoring } from "./Scoring";
import { ScorecardView } from "./ScorecardView";

const modeText: Record<string, { label: string; hint: string; icon: typeof Lock }> = {
  direct: { label: "You are scoring", hint: "This computer holds the scoring lock; changes apply directly when synced.", icon: Pencil },
  review: { label: "Review mode", hint: "Another device holds the lock or the match is finalized. Your changes go to the Super Admin for review.", icon: Eye },
  read_only: { label: "View only", hint: "You can view this match but not change it.", icon: Lock },
};

function EditHeader({ sc, open, onOpenChange }: { sc: Q.Scorecard; open: boolean; onOpenChange: (o: boolean) => void }) {
  const run = useMatchEdit();
  const m = sc.match;
  const base = (): C.MatchHeaderInput => ({
    tournament_id: m.tournament.id, zone_id: m.zone?.id ?? null, match_number: m.match_number ?? null, team_a_id: m.team_a.id, team_b_id: m.team_b.id,
    overs_per_innings: m.overs_per_innings ?? null, toss_winner_team_id: m.toss_winner?.id ?? null, toss_decision: m.toss_decision ?? null,
    match_date: m.match_date, match_time: m.match_time ?? null, ground_id: m.ground?.id ?? null,
  });
  const [f, setF] = useState(base);
  const [err, setErr] = useState<AppError | null>(null);
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    if (open) {
      setF(base());
      setErr(null);
    }
  }, [open]);
  const missing = missingHeaderFields(f);
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="flex max-h-[calc(100dvh-2rem)] flex-col overflow-hidden sm:max-w-xl">
        <DialogHeader>
          <DialogTitle>Match details</DialogTitle>
          <DialogDescription>Teams cannot change once squads or innings are entered.</DialogDescription>
        </DialogHeader>
        <div className="min-h-0 flex-1 overflow-y-auto pr-1">
          <MatchHeaderForm value={f} onChange={setF} err={err} />
        </div>
        {missing.length > 0 && <p className="shrink-0 pt-3 text-right text-xs text-muted-foreground">Complete: {missing.map((x) => x.label).join(", ")}</p>}
        <DialogFooter>
          <Button
            disabled={busy || missing.length > 0}
            onClick={async () => {
              setBusy(true);
              const e = await run(() => MatchService.UpdateHeader(m.id, f), "Match details saved");
              setErr(e);
              setBusy(false);
              if (!e) onOpenChange(false);
            }}
          >
            {busy && <Spinner />} Save
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

function Header({ sc }: { sc: Q.Scorecard }) {
  const nav = useNavigate();
  const m = sc.match;
  const mode = useApi(["can-edit", m.id], () => MatchService.CanEdit(m.id));
  const [editOpen, setEditOpen] = useState(false);
  const [pdfBusy, setPdfBusy] = useState(false);
  const del = useAction(() => MatchService.Delete(m.id), { success: "Match deleted", onSuccess: () => nav("/matches") });
  const mt = modeText[mode.data?.mode ?? "direct"];
  const MIcon = mt.icon;

  async function pdf() {
    setPdfBusy(true);
    try {
      const r = await ExportService.ExportMatchPDF(m.id);
      if (!r.cancelled) toast.success("Scorecard saved", { description: r.path, action: { label: "Open", onClick: () => ExportService.OpenFile(r.path) } });
    } catch (e) {
      toast.error(toAppError(e).message);
    } finally {
      setPdfBusy(false);
    }
  }

  const innings = sc.innings ?? [];
  return (
    <div className="space-y-3">
      <Button variant="ghost" size="sm" asChild className="-ml-2 text-muted-foreground">
        <Link to="/matches">
          <ArrowLeft /> Matches
        </Link>
      </Button>
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div className="min-w-0 space-y-2">
          <div className="flex flex-wrap items-center gap-2">
            <MatchStatus status={m.status} />
            <Tooltip>
              <TooltipTrigger asChild>
                <Badge variant="outline" className="gap-1">
                  <MIcon className="size-3" /> {mt.label}
                </Badge>
              </TooltipTrigger>
              <TooltipContent className="max-w-xs">{mt.hint}</TooltipContent>
            </Tooltip>
            {sc.has_unsynced_changes && <Badge variant="outline" className="border-warning/50 text-warning">Unsynced changes</Badge>}
          </div>
          <h1 className="text-2xl font-semibold tracking-tight">
            {m.team_a.name} <span className="font-normal text-muted-foreground">vs</span> {m.team_b.name}
          </h1>
          <div className="flex flex-wrap gap-x-4 gap-y-1 text-sm text-muted-foreground">
            <span className="flex items-center gap-1">
              <Trophy className="size-3.5" /> {m.tournament.name}
              {m.match_number ? ` · Match ${m.match_number}` : ""}
            </span>
            <span>
              {formatDate(m.match_date)}
              {m.match_time ? ` · ${m.match_time}` : ""}
            </span>
            {m.ground && (
              <span className="flex items-center gap-1">
                <MapPin className="size-3.5" /> {m.ground.name}
              </span>
            )}
            <span>{m.overs_per_innings ? `${m.overs_per_innings} overs a side` : "Unlimited overs"}</span>
            {m.toss_winner && (
              <span>
                Toss: {m.toss_winner.name}
                {m.toss_decision ? `, chose to ${m.toss_decision}` : ""}
              </span>
            )}
          </div>
        </div>
        <div className="flex items-center gap-2">
          <div className="mr-2 hidden gap-4 text-right md:flex">
            {innings.map((iv) => (
              <div key={iv.id}>
                <div className="text-xs text-muted-foreground">{iv.batting_team.name}</div>
                <div className="text-lg font-semibold tabular-nums">
                  {iv.summary.grand_total.display}/{iv.summary.computed_wickets.display}{" "}
                  <span className="text-xs font-normal text-muted-foreground">({iv.summary.overs_for_rate.overs})</span>
                </div>
              </div>
            ))}
          </div>
          <Button onClick={pdf} disabled={pdfBusy}>
            {pdfBusy ? <Spinner /> : <FileDown />} Scorecard PDF
          </Button>
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button variant="outline" size="icon" aria-label="More actions">
                <MoreHorizontal />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
              <DropdownMenuItem onClick={() => setEditOpen(true)}>
                <Pencil /> Edit match details
              </DropdownMenuItem>
              <Confirm
                trigger={
                  <DropdownMenuItem onSelect={(e) => e.preventDefault()} className="text-destructive">
                    <Trash2 /> Delete match
                  </DropdownMenuItem>
                }
                title="Delete this match?"
                description="The whole scorecard is deleted. Finalized matches cannot be deleted."
                action="Delete match"
                onConfirm={() => del.mutate(undefined)}
              />
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
      </div>
      {m.result_type && (
        <div className="rounded-md border border-success/30 bg-success/5 px-3 py-2 text-sm">
          <span className="font-medium">{m.result_text || (m.winner ? `${m.winner.name} won${m.win_margin != null ? ` by ${m.win_margin} ${m.win_margin_type}` : ""}` : m.result_type.name)}</span>
          {m.player_of_match && <span className="text-muted-foreground"> · Man of the match: {m.player_of_match.name}</span>}
        </div>
      )}
      <EditHeader sc={sc} open={editOpen} onOpenChange={setEditOpen} />
    </div>
  );
}

export default function MatchDetail() {
  const { id = "" } = useParams();
  const [sp, setSp] = useSearchParams();
  const tab = sp.get("tab") || "scorecard";
  const sc = useApi(["scorecard", id], () => MatchService.Get(id));
  if (sc.isLoading) return <Page><LoadingBlock rows={10} /></Page>;
  if (sc.error || !sc.data) return <Page><ErrorState error={sc.error ?? toAppError(null)} retry={() => sc.refetch()} /></Page>;
  const data = sc.data;
  const squadCount = (data.squads ?? []).length;
  return (
    <MatchEditProvider matchId={id}>
      <Page>
        <Header sc={data} />
        <Tabs value={tab} onValueChange={(t) => setSp({ tab: t }, { replace: true })}>
          <TabsList>
            <TabsTrigger value="scorecard">Scorecard</TabsTrigger>
            <TabsTrigger value="scoring">Scoring</TabsTrigger>
            <TabsTrigger value="squads">
              <Users className="size-3.5" /> Squads {squadCount < 2 && <span className="size-1.5 rounded-full bg-warning" aria-label="incomplete" />}
            </TabsTrigger>
            <TabsTrigger value="result">Result &amp; officials</TabsTrigger>
            <TabsTrigger value="history">History</TabsTrigger>
          </TabsList>
          <TabsContent value="scorecard" className="mt-4">
            <ScorecardView sc={data} />
          </TabsContent>
          <TabsContent value="scoring" className="mt-4">
            <Scoring sc={data} />
          </TabsContent>
          <TabsContent value="squads" className="mt-4">
            <Squads sc={data} />
          </TabsContent>
          <TabsContent value="result" className="mt-4">
            <OfficialsResult sc={data} />
          </TabsContent>
          <TabsContent value="history" className="mt-4">
            <History matchId={id} />
          </TabsContent>
        </Tabs>
      </Page>
    </MatchEditProvider>
  );
}
