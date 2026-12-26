import { useState } from "react";
import { Link, useNavigate, useParams, useSearchParams } from "react-router";
import { ArrowLeft, Eye, FileDown, Lock, MoreHorizontal, Pencil, Trash2 } from "lucide-react";
import { toast } from "sonner";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { Confirm } from "@/components/common/confirm";
import { ErrorState, LoadingBlock, Page, Spinner } from "@/components/common/page";
import { MatchStatus } from "@/components/common/status";
import { ExportService, MatchService, type Q } from "@/lib/api";
import { toAppError } from "@/lib/apperror";
import { formatDate } from "@/lib/format";
import { useAction, useApi } from "@/lib/query";
import { MatchEditProvider } from "./edit";
import { History } from "./History";
import { ScorecardView } from "./ScorecardView";
import { NewPlayerProvider } from "./sheet/NewPlayer";
import { Scoresheet } from "./sheet/Scoresheet";
import { skipUnsavedCheck } from "./sheet/UnsavedGuard";

const modeText: Record<string, { label: string; hint: string; icon: typeof Lock }> = {
  direct: { label: "You are scoring", hint: "This computer holds the scoring lock; changes apply directly when synced.", icon: Pencil },
  review: { label: "Review mode", hint: "Another device holds the lock or the match is finalized. Your changes go to the Super Admin for review.", icon: Eye },
  read_only: { label: "View only", hint: "You can view this match but not change it.", icon: Lock },
};

function BackLink() {
  return (
    <Button variant="ghost" size="sm" asChild className="-ml-2 text-muted-foreground">
      <Link to="/matches">
        <ArrowLeft /> Match summaries
      </Link>
    </Button>
  );
}

function Header({ sc, mode }: { sc: Q.Scorecard; mode: string }) {
  const nav = useNavigate();
  const m = sc.match;
  const [pdfBusy, setPdfBusy] = useState(false);
  const del = useAction(() => MatchService.Delete(m.id), { success: "Match deleted", onSuccess: () => nav("/matches", { state: skipUnsavedCheck }) });
  const mt = modeText[mode] ?? modeText.direct;
  const MIcon = mt.icon;

  async function pdf() {
    setPdfBusy(true);
    try {
      const r = await ExportService.ExportMatchPDF(m.id);
      if (!r.cancelled) toast.success("Scorecard PDF saved", { description: r.path, action: { label: "Open", onClick: () => ExportService.OpenFile(r.path) } });
    } catch (e) {
      toast.error(toAppError(e).message);
    } finally {
      setPdfBusy(false);
    }
  }

  return (
    <div className="flex flex-wrap items-end justify-between gap-4">
      <div className="min-w-0 space-y-1.5">
        <BackLink />
        <h1 className="font-display text-[2rem] leading-none font-bold">
          {m.team_a.name} <span className="font-medium text-muted-foreground">vs</span> {m.team_b.name}
        </h1>
        <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-sm text-muted-foreground">
          <MatchStatus status={m.status} />
          <Tooltip>
            <TooltipTrigger asChild>
              <Badge variant="outline" className="gap-1">
                <MIcon className="size-3" /> {mt.label}
              </Badge>
            </TooltipTrigger>
            <TooltipContent className="max-w-xs">{mt.hint}</TooltipContent>
          </Tooltip>
          {sc.has_unsynced_changes && <Badge variant="outline" className="border-warning/50 text-warning">Not synced yet</Badge>}
          <span>{m.tournament.name}</span>
          <span>{formatDate(m.match_date)}</span>
          {m.ground && <span>{m.ground.name}</span>}
        </div>
      </div>
      <div className="flex items-center gap-2">
        <Button variant="outline" onClick={pdf} disabled={pdfBusy}>
          {pdfBusy ? <Spinner /> : <FileDown />} Scorecard PDF
        </Button>
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button variant="outline" size="icon" aria-label="More actions">
              <MoreHorizontal />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end">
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
  );
}

/** NewMatch is /matches/new: a blank scoresheet. Saving creates the match. */
export function NewMatch() {
  return (
    <MatchEditProvider matchId="">
      <NewPlayerProvider>
        <Page className="max-w-[1880px]">
          <div className="space-y-1.5">
            <BackLink />
            <h1 className="font-display text-[2rem] leading-none font-bold">New match summary</h1>
          </div>
          <Scoresheet />
        </Page>
      </NewPlayerProvider>
    </MatchEditProvider>
  );
}

export default function MatchDetail() {
  const { id = "" } = useParams();
  const [sp, setSp] = useSearchParams();
  const tab = sp.get("tab") || "sheet";
  const sc = useApi(["scorecard", id], () => MatchService.Get(id), { enabled: id !== "new" });
  const mode = useApi(["can-edit", id], () => MatchService.CanEdit(id), { enabled: id !== "new" });
  if (id === "new") return <NewMatch />;
  if (sc.isLoading) return <Page><LoadingBlock rows={10} /></Page>;
  if (sc.error || !sc.data) return <Page><ErrorState error={sc.error ?? toAppError(null)} retry={() => sc.refetch()} /></Page>;
  const data = sc.data;
  const m = mode.data?.mode ?? "direct";
  return (
    <MatchEditProvider matchId={id}>
      <NewPlayerProvider>
        <Page className="max-w-[1880px]">
          <Header sc={data} mode={m} />
          <Tabs value={tab} onValueChange={(t) => setSp({ tab: t }, { replace: true })}>
            <TabsList>
              <TabsTrigger value="sheet">Scoresheet</TabsTrigger>
              <TabsTrigger value="scorecard">Scorecard</TabsTrigger>
              <TabsTrigger value="history">History</TabsTrigger>
            </TabsList>
            {/* Stays mounted, so unsaved edits survive a look at the other tabs. */}
            <TabsContent value="sheet" forceMount className="mt-4 data-[state=inactive]:hidden">
              <Scoresheet key={id} sc={data} refetch={async () => (await sc.refetch()).data ?? undefined} locked={m === "read_only"} />
            </TabsContent>
            <TabsContent value="scorecard" className="mt-4">
              <ScorecardView sc={data} />
            </TabsContent>
            <TabsContent value="history" className="mt-4">
              <History matchId={id} />
            </TabsContent>
          </Tabs>
        </Page>
      </NewPlayerProvider>
    </MatchEditProvider>
  );
}
