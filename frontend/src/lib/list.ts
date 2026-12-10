import { useInfiniteQuery } from "@tanstack/react-query";
import { toAppError, type AppError } from "./apperror";

export interface ListQuery {
  q: string;
  filters: Record<string, string>;
  sort: string;
  cursor: string;
  limit: number;
}

interface Page<T> {
  items: T[] | null;
  next_cursor: string;
  has_more: boolean;
}

/** useKeysetList pages through a ListQuery binding with keyset cursors. */
export function useKeysetList<T>(key: unknown[], fetch: (q: ListQuery) => Promise<Page<T>>, base: Omit<ListQuery, "cursor" | "limit">, limit = 100) {
  const filters = Object.fromEntries(Object.entries(base.filters).filter(([, v]) => v));
  const q = useInfiniteQuery<Page<T>, AppError>({
    queryKey: [...key, base.q, filters, base.sort, limit],
    initialPageParam: "",
    queryFn: async ({ pageParam }) => {
      try {
        return await fetch({ ...base, filters, cursor: pageParam as string, limit });
      } catch (e) {
        throw toAppError(e);
      }
    },
    getNextPageParam: (last) => (last.has_more ? last.next_cursor : undefined),
  });
  const items = q.data?.pages.flatMap((p) => p.items ?? []) ?? [];
  return { ...q, items };
}
