import type { ReactNode } from "react";
import { Card } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";

/** Kpi is a restrained metric tile: label, value, and the context it needs. */
export function Kpi({ label, value, context, loading }: { label: string; value: ReactNode; context?: ReactNode; loading?: boolean }) {
  return (
    <Card className="gap-1 border-t-[3px] border-t-brand px-4 py-3">
      <div className="text-sm font-medium text-muted-foreground">{label}</div>
      {loading ? <Skeleton className="h-8 w-20" /> : <div className="font-display text-[2rem] leading-none font-bold tabular-nums">{value}</div>}
      {context && <div className="truncate text-xs text-muted-foreground">{context}</div>}
    </Card>
  );
}
