import { useEffect, useState } from "react";
import { useSearchParams } from "react-router";
import { FilterX, Search } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { cn } from "@/lib/utils";

/**
 * useUrlFilters keeps filter state in the URL query, so filters survive
 * navigation and the back button, and screens can link to a filtered view.
 */
export function useUrlFilters<K extends string>(keys: readonly K[]) {
  const [sp, setSp] = useSearchParams();
  const values = Object.fromEntries(keys.map((k) => [k, sp.get(k) ?? ""])) as Record<K, string>;
  const set = (k: K, v: string | null) =>
    setSp(
      (prev) => {
        const n = new URLSearchParams(prev);
        if (v) n.set(k, v);
        else n.delete(k);
        return n;
      },
      { replace: true },
    );
  const clear = () =>
    setSp(
      (prev) => {
        const n = new URLSearchParams(prev);
        keys.forEach((k) => n.delete(k));
        return n;
      },
      { replace: true },
    );
  const active = keys.filter((k) => values[k]).length;
  return { values, set, clear, active };
}

/** SearchBox debounces typing by 250 ms. */
export function SearchBox({ value, onChange, placeholder, className }: { value: string; onChange: (v: string) => void; placeholder: string; className?: string }) {
  const [v, setV] = useState(value);
  useEffect(() => setV(value), [value]);
  useEffect(() => {
    const t = setTimeout(() => v !== value && onChange(v), 250);
    return () => clearTimeout(t);
  }, [v]);
  return (
    <div className={cn("relative", className)}>
      <Search className="pointer-events-none absolute left-2.5 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" />
      <Input value={v} onChange={(e) => setV(e.target.value)} placeholder={placeholder} className="h-9 w-64 pl-8" aria-label={placeholder} />
    </div>
  );
}

/** DateRange is two native date inputs (keyboard friendly, locale aware). */
export function DateRange({ from, to, onChange }: { from: string; to: string; onChange: (from: string, to: string) => void }) {
  return (
    <div className="flex items-center gap-1">
      <Input type="date" value={from} max={to || undefined} onChange={(e) => onChange(e.target.value, to)} className="h-9 w-[9.5rem]" aria-label="From date" />
      <span className="text-xs text-muted-foreground">to</span>
      <Input type="date" value={to} min={from || undefined} onChange={(e) => onChange(from, e.target.value)} className="h-9 w-[9.5rem]" aria-label="To date" />
    </div>
  );
}

export function ClearFilters({ active, onClear }: { active: number; onClear: () => void }) {
  if (!active) return null;
  return (
    <Button variant="ghost" size="sm" onClick={onClear} className="text-muted-foreground">
      <FilterX /> Clear {active > 1 ? `${active} filters` : "filter"}
    </Button>
  );
}
