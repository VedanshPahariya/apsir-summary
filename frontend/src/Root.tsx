import { lazy, Suspense, useEffect, useState } from "react";
import { createHashRouter, Navigate, RouterProvider, useLocation } from "react-router";
import { AppShell } from "@/shell/AppShell";
import { LoadingBlock, Page } from "@/components/common/page";
import { useAuth } from "@/lib/auth";
import { Login } from "@/screens/Login";
import { Recovery } from "@/screens/Recovery";
import { Splash } from "@/screens/Splash";
import { ChangePasswordRequired, ConnectToContinue, SetupOfflineTOTP, UnlockTOTP } from "@/screens/Unlock";

const Dashboard = lazy(() => import("@/pages/dashboard/Dashboard"));
const Matches = lazy(() => import("@/pages/matches/Matches"));
const MatchDetail = lazy(() => import("@/pages/matches/MatchDetail"));
const NewMatchPage = lazy(() => import("@/pages/matches/MatchDetail").then((m) => ({ default: m.NewMatch })));
const Players = lazy(() => import("@/pages/records/Players"));
const Teams = lazy(() => import("@/pages/records/Teams"));
const TeamDetail = lazy(() => import("@/pages/records/TeamDetail"));
const Tournaments = lazy(() => import("@/pages/records/Tournaments"));
const Masters = lazy(() => import("@/pages/records/Masters"));
const Leaderboard = lazy(() => import("@/pages/leaderboard/Leaderboard"));
const Sync = lazy(() => import("@/pages/system/Sync"));
const Settings = lazy(() => import("@/pages/system/Settings"));
const Account = lazy(() => import("@/pages/system/Account"));
const AdminUsers = lazy(() => import("@/pages/admin/Users"));
const AdminAccess = lazy(() => import("@/pages/admin/Access"));
const AdminReview = lazy(() => import("@/pages/admin/Review"));
const AdminReference = lazy(() => import("@/pages/admin/Reference"));

/** Reports is now Leaderboard; old links keep their tab and filters. */
function ReportsMoved() {
  const { search } = useLocation();
  return <Navigate to={{ pathname: "/leaderboard", search }} replace />;
}

const fallback = (
  <Page>
    <LoadingBlock rows={8} />
  </Page>
);
const s = (el: React.ReactNode) => <Suspense fallback={fallback}>{el}</Suspense>;

const router = createHashRouter([
  {
    element: <AppShell />,
    children: [
      { index: true, element: s(<Dashboard />) },
      { path: "matches", element: s(<Matches />) },
      { path: "matches/new", element: s(<NewMatchPage />) },
      { path: "matches/:id", element: s(<MatchDetail />) },
      { path: "players", element: s(<Players />) },
      { path: "teams", element: s(<Teams />) },
      { path: "teams/:id", element: s(<TeamDetail />) },
      { path: "tournaments", element: s(<Tournaments />) },
      { path: "masters", element: s(<Masters />) },
      { path: "leaderboard", element: s(<Leaderboard />) },
      { path: "reports", element: <ReportsMoved /> },
      { path: "sync", element: s(<Sync />) },
      { path: "settings", element: s(<Settings />) },
      { path: "account", element: s(<Account />) },
      { path: "admin/users", element: s(<AdminUsers />) },
      { path: "admin/access", element: s(<AdminAccess />) },
      { path: "admin/review", element: s(<AdminReview />) },
      { path: "admin/reference", element: s(<AdminReference />) },
      { path: "*", element: s(<Dashboard />) },
    ],
  },
]);

/**
 * Root routes by Go's auth state (Section 3.5). The splash stays for at
 * least 700 ms so it never flickers, and longer while Go is still starting.
 */
export function Root() {
  const { loaded, state } = useAuth();
  const [minDone, setMinDone] = useState(false);
  useEffect(() => {
    const t = setTimeout(() => setMinDone(true), 700);
    return () => clearTimeout(t);
  }, []);
  if (!loaded || !minDone || state === "STARTING") return <Splash />;
  switch (state) {
    case "READY":
    case "READY_OFFLINE":
      return <RouterProvider router={router} />;
    case "RECOVERY":
      return <Recovery />;
    case "CONNECT_TO_CONTINUE":
      return <ConnectToContinue />;
    case "TOTP_REQUIRED":
      return <UnlockTOTP />;
    case "TOTP_SETUP_REQUIRED":
      return <SetupOfflineTOTP />;
    case "PASSWORD_CHANGE_REQUIRED":
      return <ChangePasswordRequired />;
    default:
      return <Login />;
  }
}
