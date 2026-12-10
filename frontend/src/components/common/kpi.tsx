import type { ReactNode } from "react";
import { Card } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";

/** Kpi is a restrained metric tile: label, value, and the context it needs. */
export function Kpi({ label, value, context, loading }: { label: string; value: ReactNode; context?: ReactNode; loading?: boolean }) {
  return (
    <Card className="gap-1 px-4 py-3">
      <div className="text-xs font-medium text-muted-foreground">{label}</div>
      {loading ? <Skeleton className="h-7 w-20" /> : <div className="text-2xl font-semibold tabular-nums tracking-tight">{value}</div>}
      {context && <div className="truncate text-xs text-muted-foreground">{context}</div>}
    </Card>
  );
}
