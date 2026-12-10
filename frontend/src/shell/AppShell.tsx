import { Link, NavLink, Outlet, useLocation } from "react-router";
import { ChevronsUpDown, CloudOff, LogOut, Moon, Sun, type LucideIcon } from "lucide-react";
import { BrandMark } from "@/components/brand";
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
import { useTheme } from "@/lib/theme";
import { navMain, navRecords, navSystem, type NavItem } from "./nav";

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

function SyncIndicator() {
  const st = useApi(["sync-status"], () => SyncService.Status(), { refetchInterval: 60_000 });
  const pending = st.data?.pending_count ?? 0;
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <Button variant="ghost" size="sm" asChild className="gap-2 text-muted-foreground">
          <Link to="/sync">
            <CloudOff className="size-4" />
            <span className="hidden sm:inline">Offline</span>
            {pending > 0 && (
              <Badge variant="secondary" className="tabular font-mono">
                {pending} unsynced
              </Badge>
            )}
          </Link>
        </Button>
      </TooltipTrigger>
      <TooltipContent>
        {pending > 0 ? `${pending} changes are saved on this computer and waiting for the server.` : "All changes are saved on this computer."}
      </TooltipContent>
    </Tooltip>
  );
}

function ThemeToggle() {
  const { resolved, setTheme } = useTheme();
  const next = resolved === "dark" ? "light" : "dark";
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <Button variant="ghost" size="icon" onClick={() => setTheme(next)} aria-label={`Switch to ${next} theme`}>
          {resolved === "dark" ? <Sun /> : <Moon />}
        </Button>
      </TooltipTrigger>
      <TooltipContent>Switch to {next} theme</TooltipContent>
    </Tooltip>
  );
}

function UserMenu() {
  const { session } = useAuth();
  const initials = session?.developer_profile ? "OF" : "U";
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <SidebarMenuButton size="lg" className="data-[state=open]:bg-sidebar-accent">
          <div className="flex size-8 items-center justify-center rounded-md bg-sidebar-primary text-xs font-semibold text-sidebar-primary-foreground">
            {initials}
          </div>
          <div className="grid flex-1 text-left text-sm leading-tight">
            <span className="truncate font-medium">{session?.developer_profile ? "Offline profile" : "Signed in"}</span>
            <span className="truncate text-xs opacity-70">{session?.super_admin ? "Super Admin" : "User"}</span>
          </div>
          <ChevronsUpDown className="ml-auto size-4" />
        </SidebarMenuButton>
      </DropdownMenuTrigger>
      <DropdownMenuContent side="right" align="end" className="w-56">
        <DropdownMenuLabel className="text-xs font-normal text-muted-foreground">
          {session?.developer_profile ? "Local profile. Data stays on this computer." : "Signed in"}
        </DropdownMenuLabel>
        <DropdownMenuSeparator />
        <DropdownMenuItem asChild>
          <Link to="/settings">Settings</Link>
        </DropdownMenuItem>
        <DropdownMenuItem onClick={() => AuthService.Logout()}>
          <LogOut /> Sign out
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

function SectionTitle() {
  const { pathname } = useLocation();
  const all = [...navMain, ...navRecords, ...navSystem];
  const hit = all.find((n) => (n.to === "/" ? pathname === "/" : pathname.startsWith(n.to)));
  return <div className="min-w-0 flex-1 truncate text-sm font-medium text-muted-foreground">{hit?.label ?? ""}</div>;
}

export function AppShell() {
  return (
    <SidebarProvider>
      <Sidebar collapsible="icon">
        <SidebarHeader>
          <SidebarMenu>
            <SidebarMenuItem>
              <SidebarMenuButton size="lg" asChild className="hover:bg-transparent">
                <Link to="/">
                  <BrandMark className="size-8" />
                  <div className="grid text-left leading-tight">
                    <span className="font-semibold text-white">UPCA Cricket</span>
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
        <header className="sticky top-0 z-20 flex h-12 shrink-0 items-center gap-2 border-b bg-background/95 px-3 backdrop-blur">
          <SidebarTrigger />
          <Separator orientation="vertical" className="mx-1 h-5" />
          <SectionTitle />
          <SyncIndicator />
          <ThemeToggle />
        </header>
        <div className="min-h-0 flex-1">
          <Outlet />
        </div>
      </SidebarInset>
    </SidebarProvider>
  );
}
