import { useMemo, useState } from "react";
import { Link, useNavigate, useParams } from "react-router";
import { ArrowLeft, Crown, Hand, Pencil, Trash2, UserMinus, UserPlus } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Command, CommandEmpty, CommandGroup, CommandInput, CommandItem, CommandList } from "@/components/ui/command";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { Confirm } from "@/components/common/confirm";
import { ErrorState, LoadingBlock, Page, PageHeader } from "@/components/common/page";
import { SyncMark } from "@/components/common/status";
import { PlayerService, TeamService } from "@/lib/api";
import { useAction, useApi } from "@/lib/query";
import { cn } from "@/lib/utils";
import { TeamSheet } from "./TeamSheet";

export default function TeamDetail() {
  const { id = "" } = useParams();
  const nav = useNavigate();
  const team = useApi(["team", id], () => TeamService.Get(id));
  const [edit, setEdit] = useState(false);
  const [pickOpen, setPickOpen] = useState(false);
  const [picked, setPicked] = useState<string[]>([]);
  const players = useApi(["players-all"], async () => (await PlayerService.List({ q: "", filters: {}, sort: "name", cursor: "", limit: 200 })).items ?? [], { enabled: pickOpen });
  const add = useAction((ids: string[]) => TeamService.AddPlayers(id, ids), { success: (r) => "Players added", onSuccess: () => (setPicked([]), setPickOpen(false)) });
  const flags = useAction((v: { pid: string; c: boolean; k: boolean }) => TeamService.SetRosterFlags(id, v.pid, v.c, v.k));
  const remove = useAction((pid: string) => TeamService.RemovePlayer(id, pid), { success: "Removed from roster" });
  const del = useAction(() => TeamService.Delete(id), { success: "Team deleted", onSuccess: () => nav("/teams") });

  const roster = team.data?.roster ?? [];
  const onRoster = useMemo(() => new Set(roster.map((r) => r.player.id)), [roster]);
  const free = 20 - roster.length;

  if (team.isLoading) return <Page><LoadingBlock /></Page>;
  if (team.error || !team.data) return <Page><ErrorState error={team.error} retry={() => team.refetch()} /></Page>;
  const t = team.data;

  return (
    <Page>
      <Button variant="ghost" size="sm" asChild className="-ml-2 text-muted-foreground">
        <Link to="/teams">
          <ArrowLeft /> Teams
        </Link>
      </Button>
      <PageHeader
        title={
          <span className="flex items-center gap-2">
            {t.team_name} {t.short_name && <Badge variant="secondary">{t.short_name}</Badge>}
            <SyncMark state={t.sync_state} />
          </span>
        }
        description={[t.zone?.name, t.district?.name].filter(Boolean).join(" · ") || "No zone or district"}
        actions={
          <>
            <Button variant="outline" size="sm" onClick={() => setEdit(true)}>
              <Pencil /> Edit
            </Button>
            <Confirm
              trigger={
                <Button variant="outline" size="sm" className="text-destructive">
                  <Trash2 /> Delete
                </Button>
              }
              title={`Delete ${t.team_name}?`}
              description="A team that has played a match cannot be deleted."
              action="Delete team"
              onConfirm={() => del.mutate(undefined)}
            />
          </>
        }
      />
      <Card>
        <CardHeader className="flex-row items-start justify-between gap-4">
          <div>
            <CardTitle className="text-base">Roster</CardTitle>
            <CardDescription>
              {roster.length} of 20 places used. The default captain and wicketkeeper pre-fill new innings.
            </CardDescription>
          </div>
          <Popover open={pickOpen} onOpenChange={setPickOpen}>
            <PopoverTrigger asChild>
              <Button size="sm" disabled={free === 0}>
                <UserPlus /> Add players
              </Button>
            </PopoverTrigger>
            <PopoverContent align="end" className="w-80 p-0">
              <Command>
                <CommandInput placeholder="Search players…" />
                <CommandList className="max-h-72">
                  <CommandEmpty>No players found.</CommandEmpty>
                  <CommandGroup>
                    {(players.data ?? [])
                      .filter((p) => !onRoster.has(p.id))
                      .map((p) => {
                        const on = picked.includes(p.id);
                        return (
                          <CommandItem
                            key={p.id}
                            value={p.display_name + " " + p.id}
                            disabled={!on && picked.length >= free}
                            onSelect={() => setPicked((x) => (on ? x.filter((y) => y !== p.id) : [...x, p.id]))}
                          >
                            <span className={cn("size-4 rounded-sm border", on && "border-primary bg-primary")} />
                            <span className="truncate">{p.display_name}</span>
                            <span className="ml-auto text-xs text-muted-foreground">{p.district?.name}</span>
                          </CommandItem>
                        );
                      })}
                  </CommandGroup>
                </CommandList>
              </Command>
              <div className="flex items-center justify-between border-t p-2 text-xs text-muted-foreground">
                <span>
                  {picked.length} selected · {free - picked.length} places left
                </span>
                <Button size="sm" disabled={!picked.length || add.isPending} onClick={() => add.mutate(picked)}>
                  Add {picked.length || ""}
                </Button>
              </div>
            </PopoverContent>
          </Popover>
        </CardHeader>
        <CardContent>
          {roster.length === 0 ? (
            <p className="py-6 text-center text-sm text-muted-foreground">No players on the roster yet.</p>
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead className="w-14 text-right">Slot</TableHead>
                  <TableHead>Player</TableHead>
                  <TableHead className="w-48">Default role</TableHead>
                  <TableHead className="w-12" />
                </TableRow>
              </TableHeader>
              <TableBody>
                {roster.map((r) => (
                  <TableRow key={r.id}>
                    <TableCell className="tabular text-right text-muted-foreground">{r.slot}</TableCell>
                    <TableCell className="font-medium">
                      {r.player.name} <SyncMark state={r.sync_state} compact />
                    </TableCell>
                    <TableCell>
                      <div className="flex gap-1">
                        <Button
                          size="sm"
                          variant={r.is_default_captain ? "default" : "ghost"}
                          className="h-7"
                          aria-pressed={r.is_default_captain}
                          onClick={() => flags.mutate({ pid: r.player.id, c: !r.is_default_captain, k: r.is_default_wicketkeeper })}
                        >
                          <Crown className="size-3.5" /> Captain
                        </Button>
                        <Button
                          size="sm"
                          variant={r.is_default_wicketkeeper ? "default" : "ghost"}
                          className="h-7"
                          aria-pressed={r.is_default_wicketkeeper}
                          onClick={() => flags.mutate({ pid: r.player.id, c: r.is_default_captain, k: !r.is_default_wicketkeeper })}
                        >
                          <Hand className="size-3.5" /> Keeper
                        </Button>
                      </div>
                    </TableCell>
                    <TableCell>
                      <Tooltip>
                        <TooltipTrigger asChild>
                          <Button size="icon" variant="ghost" className="size-7" onClick={() => remove.mutate(r.player.id)} aria-label={`Remove ${r.player.name}`}>
                            <UserMinus className="size-4" />
                          </Button>
                        </TooltipTrigger>
                        <TooltipContent>Remove from roster</TooltipContent>
                      </Tooltip>
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          )}
        </CardContent>
      </Card>
      <TeamSheet
        team={{ id, input: { team_name: t.team_name, short_name: t.short_name, zone_id: t.zone?.id ?? null, district_id: t.district?.id ?? null } }}
        open={edit}
        onOpenChange={setEdit}
      />
    </Page>
  );
}
