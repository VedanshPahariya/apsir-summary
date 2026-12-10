// Data layer: TanStack Query over the bindings. Any committed change in Go
// (data:changed) invalidates cached reads, so screens re-read after edits.
import { QueryClient, useMutation, useQuery, useQueryClient, type UseQueryOptions } from "@tanstack/react-query";
import { toast } from "sonner";
import { toAppError, type AppError } from "./apperror";
import { on } from "./events";

export const queryClient = new QueryClient({
  defaultOptions: {
    queries: { staleTime: 30_000, refetchOnWindowFocus: false, retry: (n, e) => n < 1 && toAppError(e).code === "DB_BUSY" },
  },
});

let wired = false;
/** wireInvalidation re-reads data after every committed change. */
export function wireInvalidation() {
  if (wired) return;
  wired = true;
  on("data:changed", () => queryClient.invalidateQueries());
  on("auth:state", () => queryClient.invalidateQueries());
}

/** useApi runs a binding read with a cache key; errors are AppErrors. */
export function useApi<T>(key: unknown[], fn: () => Promise<T>, opts?: Partial<UseQueryOptions<T, AppError>>) {
  return useQuery<T, AppError>({
    queryKey: key,
    queryFn: async () => {
      try {
        return await fn();
      } catch (e) {
        throw toAppError(e);
      }
    },
    ...opts,
  });
}

/**
 * useAction runs a binding write, toasts success or the plain-English error,
 * and invalidates reads. A REVIEW_REQUIRED error is passed to onReview so the
 * screen can ask the user to confirm review mode and retry.
 */
export function useAction<V, T>(
  fn: (v: V) => Promise<T>,
  opts: { success?: string | ((r: T) => string); onSuccess?: (r: T) => void; onError?: (e: AppError) => void; silent?: boolean } = {},
) {
  const qc = useQueryClient();
  return useMutation<T, AppError, V>({
    mutationFn: async (v) => {
      try {
        return await fn(v);
      } catch (e) {
        throw toAppError(e);
      }
    },
    onSuccess: (r) => {
      qc.invalidateQueries();
      if (opts.success) toast.success(typeof opts.success === "function" ? opts.success(r) : opts.success);
      opts.onSuccess?.(r);
    },
    onError: (e) => {
      opts.onError?.(e);
      if (!opts.silent && e.code !== "LOCAL_VALIDATION") toast.error(e.message);
    },
  });
}
