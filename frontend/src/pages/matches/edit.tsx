import { createContext, useCallback, useContext, useRef, useState, type ReactNode } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";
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
import { MatchService } from "@/lib/api";
import { toAppError, type AppError } from "@/lib/apperror";

/** reviewDeclined is what a write resolves to when the scorer cancels the
 *  review question: nothing was written, so it must not look like success. */
export const reviewDeclined = (): AppError => ({
  code: "REVIEW_DECLINED", message: "Not saved. Your changes are still here; save again to send them for review.", retryable: false, needs_connection: false,
});

type Run = (fn: () => Promise<unknown>, success?: string) => Promise<AppError | null>;

const Ctx = createContext<Run | null>(null);

/**
 * MatchEditProvider runs match writes. When Go answers REVIEW_REQUIRED (this
 * device does not hold the match lock, or the match is finalized) it asks
 * once per match per session, confirms review mode, and retries (spec §6.4).
 */
export function MatchEditProvider({ matchId, children }: { matchId: string; children: ReactNode }) {
  const qc = useQueryClient();
  const [ask, setAsk] = useState(false);
  const pending = useRef<{ fn: () => Promise<unknown>; success?: string; resolve: (e: AppError | null) => void } | null>(null);

  const finish = useCallback(
    async (fn: () => Promise<unknown>, success?: string): Promise<AppError | null> => {
      try {
        await fn();
        qc.invalidateQueries();
        if (success) toast.success(success);
        return null;
      } catch (e) {
        const ae = toAppError(e);
        if (ae.code !== "LOCAL_VALIDATION") toast.error(ae.message);
        else toast.error("Some values need fixing — see the highlighted cells.");
        return ae;
      }
    },
    [qc],
  );

  const run: Run = useCallback(
    async (fn, success) => {
      try {
        await fn();
        qc.invalidateQueries();
        if (success) toast.success(success);
        return null;
      } catch (e) {
        const ae = toAppError(e);
        if (ae.code === "REVIEW_REQUIRED") {
          return new Promise<AppError | null>((resolve) => {
            pending.current = { fn, success, resolve };
            setAsk(true);
          });
        }
        if (ae.code === "LOCAL_VALIDATION") toast.error("Some values need fixing — see the highlighted fields.", { id: "needs-fixing" });
        else toast.error(ae.message);
        return ae;
      }
    },
    [qc],
  );

  return (
    <Ctx.Provider value={run}>
      {children}
      <AlertDialog open={ask} onOpenChange={(o) => !o && (setAsk(false), pending.current?.resolve(reviewDeclined()), (pending.current = null))}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Send changes for review?</AlertDialogTitle>
            <AlertDialogDescription>
              Another device is scoring this match, or it is finalized. Your changes will be saved here and sent to the Super Admin for review when
              you sync.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>Cancel</AlertDialogCancel>
            <AlertDialogAction
              onClick={async () => {
                const p = pending.current;
                pending.current = null;
                setAsk(false);
                if (!p) return;
                p.resolve(
                  await finish(async () => {
                    await MatchService.ConfirmReview(matchId);
                    await p.fn();
                  }, p.success),
                );
              }}
            >
              Continue in review mode
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </Ctx.Provider>
  );
}

export function useMatchEdit(): Run {
  const r = useContext(Ctx);
  if (!r) throw new Error("useMatchEdit outside MatchEditProvider");
  return r;
}
