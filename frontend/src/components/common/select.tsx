import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { cn } from "@/lib/utils";
import type { Option } from "@/lib/refdata";

const NONE = "__none";

/** SimpleSelect for short lists; an empty value maps to the "none" entry. */
export function SimpleSelect({ options, value, onChange, placeholder, noneLabel, className, invalid, id, disabled }: {
  options: Option[];
  value: string | null | undefined;
  onChange: (v: string | null) => void;
  placeholder: string;
  noneLabel?: string;
  className?: string;
  invalid?: boolean;
  id?: string;
  disabled?: boolean;
}) {
  return (
    <Select value={value || (noneLabel ? NONE : "")} onValueChange={(v) => onChange(v === NONE ? null : v)} disabled={disabled}>
      <SelectTrigger id={id} className={cn("h-9 w-full", invalid && "border-destructive", className)} aria-invalid={invalid || undefined}>
        <SelectValue placeholder={placeholder} />
      </SelectTrigger>
      <SelectContent>
        {noneLabel && <SelectItem value={NONE}>{noneLabel}</SelectItem>}
        {options.map((o) => (
          <SelectItem key={o.value} value={o.value}>
            {o.label}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}
