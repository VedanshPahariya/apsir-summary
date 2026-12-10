import { CheckCircle2, CircleDashed, CircleDot, CloudUpload, Lock, TriangleAlert, XCircle } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { statusLabel } from "@/lib/format";
import { cn } from "@/lib/utils";

const statusStyle: Record<string, { cls: string; icon: typeof CircleDot }> = {
  draft: { cls: "bg-muted text-muted-foreground", icon: CircleDashed },
  in_progress: { cls: "bg-chart-4/15 text-chart-4 dark:text-chart-4", icon: CircleDot },
  completed: { cls: "bg-success/15 text-success", icon: CheckCircle2 },
  finalized: { cls: "bg-primary/10 text-primary", icon: Lock },
};

/** MatchStatus never relies on color alone: icon + label. */
export function MatchStatus({ status }: { status: string }) {
  const s = statusStyle[status] ?? statusStyle.draft;
  const Icon = s.icon;
  return (
    <Badge variant="outline" className={cn("gap-1 border-transparent font-medium", s.cls)}>
      <Icon className="size-3" />
      {statusLabel[status] ?? status}
    </Badge>
  );
}

const syncStyle: Record<string, { label: string; cls: string; icon: typeof CircleDot }> = {
  pending: { label: "Not synced", cls: "text-warning", icon: CloudUpload },
  in_flight: { label: "Sending", cls: "text-chart-4", icon: CloudUpload },
  conflict: { label: "Awaiting review", cls: "text-warning", icon: TriangleAlert },
  rejected: { label: "Rejected", cls: "text-destructive", icon: XCircle },
};

/** SyncMark shows nothing for synced rows; otherwise an icon + label. */
export function SyncMark({ state, compact }: { state: string; compact?: boolean }) {
  const s = syncStyle[state];
  if (!s) return null;
  const Icon = s.icon;
  return (
    <span className={cn("inline-flex items-center gap-1 text-xs", s.cls)} title={s.label}>
      <Icon className="size-3.5" />
      {!compact && s.label}
    </span>
  );
}
