import { useState } from "react";
import { Download, FileSpreadsheet, FileText } from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuLabel, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import { ExportService } from "@/lib/api";
import { toAppError } from "@/lib/apperror";
import { Spinner } from "./page";

/** cleanParams drops empty values so exports describe only active filters. */
export function cleanParams(p: Record<string, string | number | undefined | null>): Record<string, string> {
  const out: Record<string, string> = {};
  for (const [k, v] of Object.entries(p)) if (v !== undefined && v !== null && v !== "") out[k] = String(v);
  return out;
}

/**
 * ExportMenu exports the whole filtered dataset (not only the visible rows)
 * to PDF or Excel via Go and the native save dialog.
 */
export function ExportMenu({ dataset, params, label = "Export" }: { dataset: string; params: Record<string, string>; label?: string }) {
  const [busy, setBusy] = useState(false);
  async function run(format: "pdf" | "xlsx") {
    setBusy(true);
    try {
      const r = await ExportService.Export({ dataset, params }, format);
      if (r.cancelled) return;
      toast.success(`Saved ${r.rows.toLocaleString("en-IN")} rows`, {
        description: r.path,
        action: { label: "Open", onClick: () => ExportService.OpenFile(r.path).catch(() => {}) },
      });
    } catch (e) {
      toast.error(toAppError(e).message);
    } finally {
      setBusy(false);
    }
  }
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button variant="outline" size="sm" disabled={busy}>
          {busy ? <Spinner /> : <Download />} {label}
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-56">
        <DropdownMenuLabel className="text-xs font-normal text-muted-foreground">All rows matching the filters</DropdownMenuLabel>
        <DropdownMenuItem onClick={() => run("pdf")}>
          <FileText /> PDF document
        </DropdownMenuItem>
        <DropdownMenuItem onClick={() => run("xlsx")}>
          <FileSpreadsheet /> Excel workbook (.xlsx)
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
