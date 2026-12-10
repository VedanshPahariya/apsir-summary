import { useState, type ReactNode } from "react";
import {
  flexRender,
  getCoreRowModel,
  getSortedRowModel,
  useReactTable,
  type ColumnDef,
  type SortingState,
  type VisibilityState,
} from "@tanstack/react-table";
import { ArrowDown, ArrowUp, ArrowUpDown, Columns3 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { DropdownMenu, DropdownMenuCheckboxItem, DropdownMenuContent, DropdownMenuLabel, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { cn } from "@/lib/utils";
import { EmptyState, ErrorState, LoadingBlock, Spinner } from "./page";
import type { AppError } from "@/lib/apperror";

export interface DataTableProps<T> {
  columns: ColumnDef<T, unknown>[];
  data: T[];
  loading?: boolean;
  error?: AppError | null;
  onRetry?: () => void;
  onRowClick?: (row: T) => void;
  empty?: ReactNode;
  hasMore?: boolean;
  loadingMore?: boolean;
  onLoadMore?: () => void;
  initialSort?: SortingState;
  toolbar?: ReactNode;
  footer?: ReactNode;
  dense?: boolean;
  rowClassName?: (row: T) => string | undefined;
}

/**
 * DataTable: sortable columns (on the loaded rows), column visibility,
 * keyboard-reachable rows, and keyset "Load more" for long lists.
 */
export function DataTable<T>(p: DataTableProps<T>) {
  const [sorting, setSorting] = useState<SortingState>(p.initialSort ?? []);
  const [visibility, setVisibility] = useState<VisibilityState>({});
  const table = useReactTable({
    data: p.data,
    columns: p.columns,
    state: { sorting, columnVisibility: visibility },
    onSortingChange: setSorting,
    onColumnVisibilityChange: setVisibility,
    getCoreRowModel: getCoreRowModel(),
    getSortedRowModel: getSortedRowModel(),
  });
  const hideable = table.getAllLeafColumns().filter((c) => c.getCanHide() && typeof c.columnDef.header === "string");

  return (
    <div className="space-y-2">
      {(p.toolbar || hideable.length > 0) && (
        <div className="flex flex-wrap items-center gap-2">
          <div className="flex min-w-0 flex-1 flex-wrap items-center gap-2">{p.toolbar}</div>
          {hideable.length > 3 && (
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <Button variant="outline" size="sm">
                  <Columns3 /> Columns
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end">
                <DropdownMenuLabel>Show columns</DropdownMenuLabel>
                {hideable.map((c) => (
                  <DropdownMenuCheckboxItem key={c.id} checked={c.getIsVisible()} onCheckedChange={(v) => c.toggleVisibility(!!v)}>
                    {c.columnDef.header as string}
                  </DropdownMenuCheckboxItem>
                ))}
              </DropdownMenuContent>
            </DropdownMenu>
          )}
        </div>
      )}
      <div className="overflow-hidden rounded-lg border bg-card">
        <div className="max-w-full overflow-x-auto">
          <Table>
            <TableHeader className="bg-muted/50">
              {table.getHeaderGroups().map((hg) => (
                <TableRow key={hg.id} className="hover:bg-transparent">
                  {hg.headers.map((h) => {
                    const meta = h.column.columnDef.meta as { align?: "right" | "center"; width?: string } | undefined;
                    const sorted = h.column.getIsSorted();
                    return (
                      <TableHead
                        key={h.id}
                        style={{ width: meta?.width }}
                        className={cn("h-9 text-xs font-semibold uppercase tracking-wide text-muted-foreground", meta?.align === "right" && "text-right")}
                        aria-sort={sorted ? (sorted === "asc" ? "ascending" : "descending") : undefined}
                      >
                        {h.isPlaceholder ? null : h.column.getCanSort() ? (
                          <button
                            className={cn("inline-flex items-center gap-1 hover:text-foreground", meta?.align === "right" && "flex-row-reverse")}
                            onClick={h.column.getToggleSortingHandler()}
                          >
                            {flexRender(h.column.columnDef.header, h.getContext())}
                            {sorted === "asc" ? <ArrowUp className="size-3" /> : sorted === "desc" ? <ArrowDown className="size-3" /> : <ArrowUpDown className="size-3 opacity-40" />}
                          </button>
                        ) : (
                          flexRender(h.column.columnDef.header, h.getContext())
                        )}
                      </TableHead>
                    );
                  })}
                </TableRow>
              ))}
            </TableHeader>
            <TableBody>
              {table.getRowModel().rows.map((row) => (
                <TableRow
                  key={row.id}
                  tabIndex={p.onRowClick ? 0 : undefined}
                  onClick={p.onRowClick ? () => p.onRowClick?.(row.original) : undefined}
                  onKeyDown={p.onRowClick ? (e) => e.key === "Enter" && p.onRowClick?.(row.original) : undefined}
                  className={cn(p.onRowClick && "cursor-pointer", p.rowClassName?.(row.original))}
                >
                  {row.getVisibleCells().map((cell) => {
                    const meta = cell.column.columnDef.meta as { align?: "right" | "center" } | undefined;
                    return (
                      <TableCell key={cell.id} className={cn(p.dense ? "py-1.5" : "py-2", meta?.align === "right" && "tabular text-right")}>
                        {flexRender(cell.column.columnDef.cell, cell.getContext())}
                      </TableCell>
                    );
                  })}
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </div>
        {p.loading && (
          <div className="px-4">
            <LoadingBlock rows={6} />
          </div>
        )}
        {!p.loading && p.error && <ErrorState error={p.error} retry={p.onRetry} />}
        {!p.loading && !p.error && p.data.length === 0 && (p.empty ?? <EmptyState title="Nothing here yet" />)}
      </div>
      <div className="flex items-center justify-between gap-2 text-xs text-muted-foreground">
        <span>{p.footer ?? (p.data.length > 0 ? `${p.data.length.toLocaleString("en-IN")} shown` : "")}</span>
        {p.hasMore && (
          <Button variant="outline" size="sm" onClick={p.onLoadMore} disabled={p.loadingMore}>
            {p.loadingMore && <Spinner />} Load more
          </Button>
        )}
      </div>
    </div>
  );
}
