import {
  Medal,
  BookMarked,
  GitPullRequest,
  KeyRound,
  UserCog,
  CalendarRange,
  Database,
  Flag,
  LayoutDashboard,
  Settings,
  Shield,
  Trophy,
  Users,
  UserRound,
  type LucideIcon,
} from "lucide-react";

export interface NavItem {
  to: string;
  label: string;
  icon: LucideIcon;
}

export const navMain: NavItem[] = [
  { to: "/", label: "Dashboard", icon: LayoutDashboard },
  { to: "/matches", label: "Match Summary", icon: CalendarRange },
  { to: "/leaderboard", label: "Leaderboard", icon: Medal },
];

export const navRecords: NavItem[] = [
  { to: "/players", label: "Players", icon: UserRound },
  { to: "/teams", label: "Teams", icon: Users },
  { to: "/tournaments", label: "Tournaments", icon: Trophy },
  { to: "/masters", label: "Grounds & officials", icon: Flag },
];

export const navSystem: NavItem[] = [
  { to: "/sync", label: "Sync & data", icon: Database },
  { to: "/settings", label: "Settings", icon: Settings },
];

export const navAdmin: NavItem[] = [
  { to: "/admin/users", label: "Users & devices", icon: UserCog },
  { to: "/admin/access", label: "Access", icon: KeyRound },
  { to: "/admin/review", label: "Review queue", icon: GitPullRequest },
  { to: "/admin/reference", label: "Reference data", icon: BookMarked },
];

export const adminIcon = Shield;
