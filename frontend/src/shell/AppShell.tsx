import { Link, NavLink, Outlet, useLocation } from "react-router";
import { useEffect, useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { AlertTriangle, ChevronsUpDown, Cloud, CloudOff, CloudUpload, LogOut, Palette, RefreshCw, type LucideIcon } from "lucide-react";
import { BrandMark } from "@/components/brand";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarGroupContent,
  SidebarGroupLabel,
  SidebarHeader,
  SidebarInset,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarProvider,
  SidebarRail,
  SidebarTrigger,
} from "@/components/ui/sidebar";
import { Separator } from "@/components/ui/separator";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { AuthService, SyncService } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { useApi } from "@/lib/query";
import { on } from "@/lib/events";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";
import { ThemePicker } from "@/components/common/theme-picker";
import { navAdmin, navMain, navRecords, navSystem, type NavItem } from "./nav";

function NavGroup({ label, items }: { label: string; items: NavItem[] }) {
  const { pathname } = useLocation();
  return (
    <SidebarGroup>
      <SidebarGroupLabel>{label}</SidebarGroupLabel>
      <SidebarGroupContent>
        <SidebarMenu>
          {items.map((it) => {
            const active = it.to === "/" ? pathname === "/" : pathname.startsWith(it.to);
            const Icon: LucideIcon = it.icon;
            return (
              <SidebarMenuItem key={it.to}>
                <SidebarMenuButton asChild isActive={active} tooltip={it.label}>
                  <NavLink to={it.to}>
                    <Icon />
                    <span>{it.label}</span>
                  </NavLink>
                </SidebarMenuButton>
              </SidebarMenuItem>
            );
          })}
        </SidebarMenu>
      </SidebarGroupContent>
    </SidebarGroup>
  );
}

const syncLook: Record<string, { label: string; icon: LucideIcon; tone: string }> = {
  synced: { label: "Synced", icon: Cloud, tone: "text-success" },
  syncing: { label: "Syncing", icon: RefreshCw, tone: "text-primary" },
  pending: { label: "Not yet synced", icon: CloudUpload, tone: "text-warning" },
  offline: { label: "Offline", icon: CloudOff, tone: "text-muted-foreground" },
  conflict: { label: "Needs attention", icon: AlertTriangle, tone: "text-warning" },
  failed: { label: "Sync failed", icon: AlertTriangle, tone: "text-destructive" },
  upgrade_required: { label: "Update required", icon: AlertTriangle, tone: "text-destructive" },
};

function SyncIndicator() {
  const st = useApi(["sync-status"], () => SyncService.Status(), { refetchInterval: 60_000 });
  const qc = useQueryClient();
  useEffect(() => on("sync:state", () => qc.invalidateQueries({ queryKey: ["sync-status"] })), [qc]);
  const state = st.data?.state ?? "offline";
  const look = syncLook[state] ?? syncLook.offline;
  const Icon = look.icon;
  const pending = st.data?.pending_count ?? 0;
  const snap = st.data?.snapshot_progress;
  const tip =
    state === "syncing" && snap
      ? `Downloading ${snap.type ?? "data"}: ${snap.rows_done} of ${snap.rows_total} rows`
      : state === "offline"
        ? `The server cannot be reached. ${pending} changes are saved on this computer.`
        : state === "upgrade_required"
          ? st.data?.upgrade_message || "A newer version of the app is required to sync."
          : pending > 0
            ? `${pending} changes are saved on this computer and waiting for the server.`
            : "Everything is up to date.";
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <Button variant="ghost" size="sm" asChild className={`gap-2 ${look.tone}`}>
          <Link to="/sync">
            <Icon className={`size-4 ${state === "syncing" ? "animate-spin" : ""}`} />
            <span className="hidden sm:inline">{look.label}</span>
            {pending > 0 && (
              <Badge variant="secondary" className="tabular font-mono">
                {pending}
              </Badge>
            )}
          </Link>
        </Button>
      </TooltipTrigger>
      <TooltipContent>{tip}</TooltipContent>
    </Tooltip>
  );
}

function ThemeMenu() {
  return (
    <Popover>
      <Tooltip>
        <TooltipTrigger asChild>
          <PopoverTrigger asChild>
            <Button variant="ghost" size="icon" aria-label="Colour theme">
              <Palette />
            </Button>
          </PopoverTrigger>
        </TooltipTrigger>
        <TooltipContent>Colour theme</TooltipContent>
      </Tooltip>
      <PopoverContent align="end" className="w-80 p-3">
        <div className="mb-2 text-sm font-semibold">Colour theme</div>
        <ThemePicker compact />
      </PopoverContent>
    </Popover>
  );
}

function SignOutDialog({ open, onOpenChange }: { open: boolean; onOpenChange: (v: boolean) => void }) {
  const st = useApi(["sync-status"], () => SyncService.Status());
  const pending = st.data?.pending_count ?? 0;
  return (
    <AlertDialog open={open} onOpenChange={onOpenChange}>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>Sign out?</AlertDialogTitle>
          <AlertDialogDescription>
            {pending > 0
              ? `${pending} changes have not reached the server yet. They stay on this computer and are sent the next time you sign in here.`
              : "Your data stays on this computer. You need a connection to sign in again."}
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>Cancel</AlertDialogCancel>
          <AlertDialogAction onClick={() => AuthService.Logout()}>Sign out</AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );
}

function UserMenu() {
  const { session } = useAuth();
  const [confirmOut, setConfirmOut] = useState(false);
  const name = session?.name || session?.username || "Signed in";
  const initials =
    name
      .split(/\s+/)
      .map((w) => w[0])
      .join("")
      .slice(0, 2)
      .toUpperCase() || "U";
  const until = session?.offline_until ? new Date(session.offline_until) : null;
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <SidebarMenuButton size="lg" className="data-[state=open]:bg-sidebar-accent">
          <div className="flex size-8 items-center justify-center rounded-md bg-sidebar-primary text-xs font-semibold text-sidebar-primary-foreground">
            {initials}
          </div>
          <div className="grid flex-1 text-left text-sm leading-tight">
            <span className="truncate font-medium">{name}</span>
            <span className="truncate text-xs opacity-70">
              {session?.super_admin ? "Super Admin" : "User"}, {session?.online ? "online" : "offline"}
            </span>
          </div>
          <ChevronsUpDown className="ml-auto size-4" />
        </SidebarMenuButton>
      </DropdownMenuTrigger>
      <DropdownMenuContent side="right" align="end" className="w-64">
        <DropdownMenuLabel className="space-y-1 text-xs font-normal text-muted-foreground">
          <div>{session?.username ? `@${session.username}` : name}</div>
          {until && <div>Offline access until {until.toLocaleDateString()}</div>}
          {session?.clock_warning && <div className="text-warning">This computer's clock differs from the server's. Fix the Windows time.</div>}
        </DropdownMenuLabel>
        <DropdownMenuSeparator />
        <DropdownMenuItem asChild>
          <Link to="/account">Account & security</Link>
        </DropdownMenuItem>
        <DropdownMenuItem asChild>
          <Link to="/settings">Settings</Link>
        </DropdownMenuItem>
        <DropdownMenuItem onClick={() => setConfirmOut(true)}>
          <LogOut /> Sign out
        </DropdownMenuItem>
      </DropdownMenuContent>
      <SignOutDialog open={confirmOut} onOpenChange={setConfirmOut} />
    </DropdownMenu>
  );
}

function SectionTitle() {
  const { pathname } = useLocation();
  const all = [...navMain, ...navRecords, ...navSystem, ...navAdmin];
  const hit = all.find((n) => (n.to === "/" ? pathname === "/" : pathname.startsWith(n.to)));
  return <div className="min-w-0 flex-1 truncate text-sm font-medium text-muted-foreground">{hit?.label ?? ""}</div>;
}

export function AppShell() {
  const { session } = useAuth();
  return (
    <SidebarProvider>
      <Sidebar collapsible="icon">
        <SidebarHeader>
          <SidebarMenu>
            <SidebarMenuItem>
              <SidebarMenuButton size="lg" asChild className="hover:bg-transparent">
                <Link to="/">
                  <BrandMark className="size-8" />
                  <div className="grid text-left leading-tight group-data-[collapsible=icon]:hidden">
                    <span className="font-display text-lg font-bold tracking-wide text-sidebar-accent-foreground">UPCA Cricket</span>
                    <span className="text-xs opacity-70">Summary by AP Sir</span>
                  </div>
                </Link>
              </SidebarMenuButton>
            </SidebarMenuItem>
          </SidebarMenu>
        </SidebarHeader>
        <SidebarContent>
          <NavGroup label="Analyse" items={navMain} />
          <NavGroup label="Records" items={navRecords} />
          <NavGroup label="System" items={navSystem} />
          {session?.super_admin && <NavGroup label="Super Admin" items={navAdmin} />}
        </SidebarContent>
        <SidebarFooter>
          <SidebarMenu>
            <SidebarMenuItem>
              <UserMenu />
            </SidebarMenuItem>
          </SidebarMenu>
        </SidebarFooter>
        <SidebarRail />
      </Sidebar>
      <SidebarInset className="min-w-0">
        <header className="sticky top-0 z-20 flex h-12 shrink-0 items-center gap-2 border-b bg-card px-3">
          <SidebarTrigger />
          <Separator orientation="vertical" className="mx-1 h-5" />
          <SectionTitle />
          <SyncIndicator />
          <ThemeMenu />
        </header>
        <div className="min-h-0 flex-1">
          <Outlet />
        </div>
      </SidebarInset>
    </SidebarProvider>
  );
}
