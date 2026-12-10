import { useState } from "react";
import { AlertTriangle, DatabaseBackup, FolderOpen, Loader2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { AppService, RecoveryService } from "@/lib/api";
import { useApi } from "@/lib/query";
import { toAppError } from "@/lib/apperror";
import { formatDateTime } from "@/lib/format";

/** Recovery never runs anything without the user's choice (spec §5.6). */
export function Recovery() {
  const st = useApi(["recovery"], () => RecoveryService.State());
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const latest = st.data?.backups?.[0];

  async function restore() {
    setBusy(true);
    setError(null);
    try {
      await RecoveryService.RestoreLatestBackup();
    } catch (e) {
      setError(toAppError(e).message);
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="flex h-full items-center justify-center bg-muted/40 p-8">
      <Card className="w-full max-w-lg">
        <CardHeader>
          <div className="mb-2 flex size-10 items-center justify-center rounded-md bg-destructive/10 text-destructive">
            <AlertTriangle className="size-5" />
          </div>
          <CardTitle>Your local data needs attention</CardTitle>
          <CardDescription>{st.data?.health.detail || "The local data file could not be opened safely."} Nothing has been deleted.</CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          {latest ? (
            <div className="rounded-md border p-3 text-sm">
              <div className="font-medium">Latest verified backup</div>
              <div className="text-muted-foreground">
                {formatDateTime(latest.created_at)} · {latest.kind.replace("_", " ")} · {(latest.size_bytes / 1024 / 1024).toFixed(1)} MB
              </div>
            </div>
          ) : (
            <p className="text-sm text-muted-foreground">No verified backup is available on this computer.</p>
          )}
          {error && <p className="text-sm text-destructive">{error}</p>}
          <div className="flex flex-wrap gap-2">
            <Button onClick={restore} disabled={!latest || busy}>
              {busy ? <Loader2 className="animate-spin" /> : <DatabaseBackup />} Restore latest backup
            </Button>
            <Button variant="outline" onClick={() => AppService.OpenLogsFolder()}>
              <FolderOpen /> Open logs folder
            </Button>
          </div>
          <p className="text-xs text-muted-foreground">The damaged files are kept in a quarantine folder before anything is restored.</p>
        </CardContent>
      </Card>
    </div>
  );
}
