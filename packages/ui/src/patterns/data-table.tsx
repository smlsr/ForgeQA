import {
  createColumnHelper,
  createSortedRowModel,
  rowSortingFeature,
  sortFn_alphanumeric,
  sortFn_text,
  tableFeatures,
  useTable,
  type RowData,
  type SortingState,
} from "@tanstack/react-table";
import { useMemo, useState, type ReactNode } from "react";
import { cn } from "../lib/cn";
import { Button } from "../primitives/button";
import { Table, TableBody, TableCaption, TableCell, TableHead, TableHeader, TableRow } from "../primitives/table";
import { toCsv } from "./csv";
import { EmptyState } from "./empty-state";

export interface DataTableColumn<T extends RowData> {
  id: string;
  /** Column heading text. */
  header: string;
  /** Raw value: used for sorting and for the CSV export. */
  accessor: (row: T) => string | number | boolean | null | undefined;
  /** Rendered cell. Defaults to the accessor value as text. */
  cell?: (row: T) => ReactNode;
  sortable?: boolean;
  align?: "left" | "right";
}

export interface DataTableLabels {
  /** Accessible name of the sort button, for example (heading) => `Sort by ${heading}`. */
  sortBy: (header: string) => string;
  exportCsv: string;
  emptyTitle: string;
  emptyDescription?: string;
}

export interface DataTableProps<T extends RowData> {
  /** Caption, read by screen readers and shown when `showCaption` is set. */
  caption: string;
  showCaption?: boolean;
  columns: DataTableColumn<T>[];
  rows: T[];
  rowId: (row: T) => string;
  labels: DataTableLabels;
  /** When set, an export button appears. It receives the CSV text of the rows in their current sort order. */
  onExportCsv?: (csv: string, rows: T[]) => void;
  /** Action shown in the empty state. */
  emptyAction?: ReactNode;
  className?: string;
}

const features = tableFeatures({
  rowSortingFeature,
  sortedRowModel: createSortedRowModel(),
  sortFns: { alphanumeric: sortFn_alphanumeric, text: sortFn_text },
});

/** Client-side sorting, CSV export through a callback, and an empty state: the shape every list page needs. */
export function DataTable<T extends RowData>({
  caption,
  showCaption = false,
  columns,
  rows,
  rowId,
  labels,
  onExportCsv,
  emptyAction,
  className,
}: DataTableProps<T>) {
  const [sorting, setSorting] = useState<SortingState>([]);
  const helper = useMemo(() => createColumnHelper<typeof features, T>(), []);
  const defs = useMemo(
    () =>
      columns.map((column) =>
        helper.accessor((row: T): unknown => column.accessor(row), {
          id: column.id,
          header: column.header,
          enableSorting: column.sortable ?? false,
          sortFn: "alphanumeric",
          sortDescFirst: false,
          sortUndefined: "last",
        }),
      ),
    [columns, helper],
  );
  const table = useTable({
    features,
    columns: defs,
    data: rows,
    getRowId: rowId,
    state: { sorting },
    onSortingChange: setSorting,
  });

  const sortedRows = table.getRowModel().rows;
  const byColumn = new Map(columns.map((column) => [column.id, column]));

  const exportCsv = () => {
    const ordered = sortedRows.map((row) => row.original);
    const csv = toCsv(
      columns.map((column) => column.header),
      ordered.map((row) => columns.map((column) => column.accessor(row))),
    );
    onExportCsv?.(csv, ordered);
  };

  if (rows.length === 0) {
    return <EmptyState title={labels.emptyTitle} {...(labels.emptyDescription ? { description: labels.emptyDescription } : {})} action={emptyAction} />;
  }

  return (
    <div className={cn("flex flex-col gap-2", className)}>
      {onExportCsv ? (
        <div className="flex justify-end">
          <Button variant="outline" size="sm" onClick={exportCsv}>
            {labels.exportCsv}
          </Button>
        </div>
      ) : null}
      <Table>
        <TableCaption className={cn(!showCaption && "sr-only")}>{caption}</TableCaption>
        <TableHeader>
          {table.getHeaderGroups().map((group) => (
            <TableRow key={group.id}>
              {group.headers.map((header) => {
                const column = byColumn.get(header.column.id);
                const direction = header.column.getIsSorted();
                const text = column?.header ?? "";
                return (
                  <TableHead
                    key={header.id}
                    scope="col"
                    className={column?.align === "right" ? "text-right" : undefined}
                    aria-sort={direction === "asc" ? "ascending" : direction === "desc" ? "descending" : undefined}
                  >
                    {column?.sortable ? (
                      <button
                        type="button"
                        aria-label={labels.sortBy(text)}
                        onClick={header.column.getToggleSortingHandler()}
                        className="inline-flex items-center gap-1 rounded-sm uppercase tracking-[.07em]"
                      >
                        {text}
                        <span aria-hidden="true" className="text-[9px]">
                          {direction === "asc" ? "▲" : direction === "desc" ? "▼" : "↕"}
                        </span>
                      </button>
                    ) : (
                      text
                    )}
                  </TableHead>
                );
              })}
            </TableRow>
          ))}
        </TableHeader>
        <TableBody>
          {sortedRows.map((row) => (
            <TableRow key={row.id}>
              {columns.map((column) => (
                <TableCell key={column.id} className={column.align === "right" ? "text-right tabular-nums" : undefined}>
                  {column.cell ? column.cell(row.original) : String(column.accessor(row.original) ?? "")}
                </TableCell>
              ))}
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </div>
  );
}
