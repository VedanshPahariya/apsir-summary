import { Progress } from "@/components/ui/progress";
import { BrandMark } from "@/components/brand";
import { useAuth } from "@/lib/auth";

/** Splash shows real startup progress from Go (app:startup). */
export function Splash() {
  const { steps } = useAuth();
  const last = steps[steps.length - 1];
  const pct = last?.progress ?? 5;
  return (
    <div className="flex h-full flex-col items-center justify-center gap-6 bg-sidebar text-sidebar-foreground">
      <BrandMark className="size-32 rounded-2xl p-2" />
      <div className="text-center">
        <h1 className="text-2xl font-semibold tracking-tight text-white">UPCA Cricket Summary</h1>
        <p className="mt-1 text-sm opacity-70">Uttar Pradesh Cricket Association</p>
      </div>
      <div className="w-72 space-y-2">
        <Progress value={pct} className="h-1.5 bg-sidebar-accent [&>div]:bg-sidebar-primary" />
        <p className="text-center text-xs opacity-70" aria-live="polite">
          {last?.message ?? "Starting…"}
        </p>
      </div>
    </div>
  );
}
