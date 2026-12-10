// Display formatting only — never cricket arithmetic (that lives in Go).
const dateFmt = new Intl.DateTimeFormat("en-IN", { day: "2-digit", month: "short", year: "numeric" });
const dateTimeFmt = new Intl.DateTimeFormat("en-IN", { day: "2-digit", month: "short", year: "numeric", hour: "2-digit", minute: "2-digit" });

export function formatDate(iso?: string | null): string {
  if (!iso) return "—";
  const d = new Date(iso.length === 10 ? iso + "T00:00:00" : iso);
  return Number.isNaN(d.getTime()) ? iso : dateFmt.format(d);
}

export function formatDateTime(iso?: string | null): string {
  if (!iso) return "—";
  const d = new Date(iso);
  return Number.isNaN(d.getTime()) ? iso : dateTimeFmt.format(d);
}

export function formatMonth(ym: string): string {
  const d = new Date(ym + "-01T00:00:00");
  return Number.isNaN(d.getTime()) ? ym : d.toLocaleDateString("en-IN", { month: "short", year: "2-digit" });
}

export const statusLabel: Record<string, string> = {
  draft: "Draft",
  in_progress: "In progress",
  completed: "Completed",
  finalized: "Finalized",
};

export function plural(n: number, one: string, many = one + "s"): string {
  return `${n.toLocaleString("en-IN")} ${n === 1 ? one : many}`;
}
