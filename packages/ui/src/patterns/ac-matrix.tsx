import type { ReactNode } from "react";
import { Table, TableBody, TableCaption, TableCell, TableHead, TableHeader, TableRow } from "../primitives/table";
import type { Status } from "../tokens/tokens";
import { StatusChip } from "./status-chip";

export interface AcMatrixColumn {
  id: string;
  label: string;
}

export interface AcMatrixRow {
  id: string;
  status: Status;
  /** Visible text of the status chip. */
  statusLabel: string;
  /** Cell content keyed by column id: skills, tests, evidence, notes. */
  cells: Record<string, ReactNode>;
}

export interface AcMatrixProps {
  caption: string;
  acHeader: string;
  statusHeader: string;
  columns: AcMatrixColumn[];
  rows: AcMatrixRow[];
}

/** Per-AC matrix of a run: status, skills, tests, evidence. */
export function AcMatrix({ caption, acHeader, statusHeader, columns, rows }: AcMatrixProps) {
  return (
    <Table>
      <TableCaption className="sr-only">{caption}</TableCaption>
      <TableHeader>
        <TableRow>
          <TableHead scope="col">{acHeader}</TableHead>
          <TableHead scope="col">{statusHeader}</TableHead>
          {columns.map((column) => (
            <TableHead key={column.id} scope="col">
              {column.label}
            </TableHead>
          ))}
        </TableRow>
      </TableHeader>
      <TableBody>
        {rows.map((row) => (
          <TableRow key={row.id}>
            <TableCell className="font-medium">{row.id}</TableCell>
            <TableCell>
              <StatusChip status={row.status} label={row.statusLabel} variant="solid" />
            </TableCell>
            {columns.map((column) => (
              <TableCell key={column.id}>{row.cells[column.id] ?? null}</TableCell>
            ))}
          </TableRow>
        ))}
      </TableBody>
    </Table>
  );
}
