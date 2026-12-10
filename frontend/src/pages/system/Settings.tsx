import { useState } from "react";
import { DatabaseBackup, FlaskConical, FolderOpen, HardDriveDownload, Monitor, Moon, RotateCcw, Sun } from "lucide-react";
import { toast } from "sonner";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group";
import { Confirm } from "@/components/common/confirm";
import { Page, PageHeader, Spinner } from "@/components/common/page";
import { AppService, DevService, ExportService, SettingsService } from "@/lib/api";
import { toAppError } from "@/lib/apperror";
import { useAuth } from "@/lib/auth";
import { formatDateTime } from "@/lib/format";
import { useAction, useApi } from "@/lib/query";
import { useTheme, type Theme } from "@/lib/theme";

const mb = (b: number) => `${(b / 1024 / 1024).toFixed(1)} MB`;
const kindLabel: Record<string, string> = { hourly: "Hourly", daily: "Daily", pre_migration: "Before update", manual: "Manual", pre_restore: "Before restore" };

export default function Settings() {
  const { theme, setTheme } = useTheme();
  const { session } = useAuth();
  const info = useApi(["dbinfo"], () => SettingsService.DatabaseInfo());
  const backups = useApi(["backups"], () => SettingsService.Backups());
  const version = useApi(["version"], () => AppService.VersionInfo());
  const backupNow = useAction(() => SettingsService.BackupNow(), { success: "Backup created and verified" });
  const restore = useAction((id: string) => SettingsService.RestoreBackup(id), { success: "Backup restored. Your previous data was kept in quarantine." });
  const seed = useAction(() => DevService.SeedFakeData(), { success: "Sample tournament, teams and a completed match added" });
  const [exporting, setExporting] = useState<string | null>(null);

  async function exportBackup(id: string) {
    setExporting(id);
    try {
      const dir = await ExportService.PickFolder("Export backup to…");
      if (!dir) return;
      const p = await SettingsService.ExportBackup(id, dir);
      toast.success("Backup copied", { description: p });
    } catch (e) {
      toast.error(toAppError(e).message);
    } finally {
      setExporting(null);
    }
  }

  return (
    <Page className="max-w-5xl">
      <PageHeader title="Settings" />
      <Card>
        <CardHeader>
          <CardTitle className="text-base">Appearance</CardTitle>
          <CardDescription>Remembered on this computer.</CardDescription>
        </CardHeader>
        <CardContent>
          <ToggleGroup type="single" variant="outline" value={theme} onValueChange={(v) => v && setTheme(v as Theme)}>
            <ToggleGroupItem value="light" className="gap-2 px-3"><Sun className="size-4" /> Light</ToggleGroupItem>
            <ToggleGroupItem value="dark" className="gap-2 px-3"><Moon className="size-4" /> Dark</ToggleGroupItem>
            <ToggleGroupItem value="system" className="gap-2 px-3"><Monitor className="size-4" /> Match Windows</ToggleGroupItem>
          </ToggleGroup>
        </CardContent>
      </Card>

      <Card>
        <CardHeader className="flex flex-row items-start justify-between gap-4">
          <div>
            <CardTitle className="text-base">Backups</CardTitle>
            <CardDescription>Taken automatically every hour while data changes and once a day, and before every update. Each one is verified before it counts.</CardDescription>
          </div>
          <Button size="sm" onClick={() => backupNow.mutate(undefined)} disabled={backupNow.isPending}>
            {backupNow.isPending ? <Spinner /> : <DatabaseBackup />} Back up now
          </Button>
        </CardHeader>
        <CardContent>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Created</TableHead>
                <TableHead>Type</TableHead>
                <TableHead className="text-right">Size</TableHead>
                <TableHead className="w-56" />
              </TableRow>
            </TableHeader>
            <TableBody>
              {(backups.data ?? []).slice(0, 12).map((b) => (
                <TableRow key={b.id}>
                  <TableCell className="tabular">{formatDateTime(b.created_at)}</TableCell>
                  <TableCell>
                    <Badge variant="outline">{kindLabel[b.kind] ?? b.kind}</Badge>
                  </TableCell>
                  <TableCell className="tabular text-right">{mb(b.size_bytes)}</TableCell>
                  <TableCell className="text-right">
                    <Button variant="ghost" size="sm" onClick={() => exportBackup(b.id)} disabled={exporting === b.id}>
                      {exporting === b.id ? <Spinner /> : <HardDriveDownload />} Copy to…
                    </Button>
                    <Confirm
                      trigger={
                        <Button variant="ghost" size="sm">
                          <RotateCcw /> Restore
                        </Button>
                      }
                      title="Restore this backup?"
                      description={`Your data returns to ${formatDateTime(b.created_at)}. The current data is kept in a quarantine folder first, so nothing is lost.`}
                      action="Restore"
                      destructive={false}
                      onConfirm={() => restore.mutate(b.id)}
                    />
                  </TableCell>
                </TableRow>
              ))}
              {(backups.data ?? []).length === 0 && (
                <TableRow>
                  <TableCell colSpan={4} className="py-6 text-center text-muted-foreground">
                    No backups yet.
                  </TableCell>
                </TableRow>
              )}
            </TableBody>
          </Table>
        </CardContent>
      </Card>

      <div className="grid gap-4 md:grid-cols-2">
        <Card>
          <CardHeader>
            <CardTitle className="text-base">Local data</CardTitle>
          </CardHeader>
          <CardContent className="space-y-2 text-sm">
            <Row label="Data file" value={<span className="break-all font-mono text-xs">{info.data?.path}</span>} />
            <Row label="Size" value={info.data ? `${mb(info.data.size_bytes)} (+ ${mb(info.data.wal_size_bytes)} journal)` : "—"} />
            <Row label="Schema version" value={info.data?.schema_version ?? "—"} />
            <Row label="Health" value={<Badge variant="outline" className="capitalize">{info.data?.health ?? "—"}</Badge>} />
            <Button variant="outline" size="sm" onClick={() => AppService.OpenLogsFolder()}>
              <FolderOpen /> Open logs folder
            </Button>
          </CardContent>
        </Card>
        <Card>
          <CardHeader>
            <CardTitle className="text-base">About</CardTitle>
          </CardHeader>
          <CardContent className="space-y-2 text-sm">
            <Row label="App" value="UPCA Cricket Summary by AP Sir" />
            <Row label="Version" value={version.data?.version ?? "—"} />
            <Row label="Formula set" value={<span>{version.data?.formula_set} <Badge variant="outline">provisional</Badge></span>} />
            <Row label="Signed in as" value={session?.developer_profile ? "Offline profile" : session?.user_id ?? "—"} />
          </CardContent>
        </Card>
      </div>

      {version.data?.dev_mode && (
        <Card className="border-dashed">
          <CardHeader>
            <CardTitle className="flex items-center gap-2 text-base">
              <FlaskConical className="size-4" /> Developer tools
            </CardTitle>
            <CardDescription>Only in development builds. Sample data stays on this computer and is never synced.</CardDescription>
          </CardHeader>
          <CardContent>
            <Button variant="outline" onClick={() => seed.mutate(undefined)} disabled={seed.isPending}>
              {seed.isPending && <Spinner />} Load sample data (tournament, 2 teams, completed T20)
            </Button>
          </CardContent>
        </Card>
      )}
    </Page>
  );
}

function Row({ label, value }: { label: string; value: React.ReactNode }) {
  return (
    <div className="grid grid-cols-[130px_1fr] gap-2">
      <span className="text-muted-foreground">{label}</span>
      <span>{value}</span>
    </div>
  );
}
