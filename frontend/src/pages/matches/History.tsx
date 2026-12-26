import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { EmptyState, LoadingBlock } from "@/components/common/page";
import { MatchService } from "@/lib/api";
import { formatDateTime } from "@/lib/format";
import { useKeysetList } from "@/lib/list";

// ── History ────────────────────────────────────────────────────────────

const entityLabel: Record<string, string> = {
  matches: "Match", match_squads: "Squad", innings: "Innings", batting_entries: "Batting", batting_milestones: "Batter milestone",
  bowling_entries: "Bowling", fall_of_wickets: "Fall of wicket", innings_milestones: "Team milestone", innings_overs: "Over",
};

export function History({ matchId }: { matchId: string }) {
  const list = useKeysetList(["revisions", matchId], (q) => MatchService.Revisions(matchId, q), { q: "", filters: {}, sort: "" }, 50);
  if (list.isLoading) return <LoadingBlock />;
  const fmt = (v: unknown) => (v === null || v === undefined ? "—" : typeof v === "object" ? JSON.stringify(v) : String(v));
  return (
    <Card className="py-0">
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead className="w-44">When</TableHead>
            <TableHead className="w-36">What</TableHead>
            <TableHead className="w-24">Change</TableHead>
            <TableHead>Details</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {list.items.map((r) => {
            const before = (r.before ?? {}) as Record<string, unknown>;
            const after = (r.after ?? {}) as Record<string, unknown>;
            const fields = ((r.changed_fields as unknown as string[]) ?? []).slice(0, 6);
            return (
              <TableRow key={r.id}>
                <TableCell className="tabular text-xs text-muted-foreground">{formatDateTime(r.created_at)}</TableCell>
                <TableCell>{entityLabel[r.entity_type] ?? r.entity_type}</TableCell>
                <TableCell>
                  <Badge variant="outline" className="capitalize">{r.operation}</Badge>
                </TableCell>
                <TableCell className="text-xs">
                  {r.operation === "update"
                    ? fields.map((f) => (
                        <div key={f}>
                          <span className="text-muted-foreground">{f.replaceAll("_", " ")}:</span> {fmt(before[f])} → <span className="font-medium">{fmt(after[f])}</span>
                        </div>
                      ))
                    : <span className="text-muted-foreground">{r.operation === "create" ? "Added" : "Removed"}</span>}
                </TableCell>
              </TableRow>
            );
          })}
        </TableBody>
      </Table>
      {list.items.length === 0 && <EmptyState title="No changes recorded yet" />}
      {list.hasNextPage && (
        <div className="border-t p-2 text-center">
          <Button variant="ghost" size="sm" onClick={() => list.fetchNextPage()}>
            Load older changes
          </Button>
        </div>
      )}
    </Card>
  );
}
