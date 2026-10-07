import { notFound } from "../failure";
import type { Ctx } from "../kit";
import { paginate, type PageBody } from "../pagination";

/** Rows the request may see. Rows in another project are absent, never forbidden. */
export function visible<T extends { projectId: string }>(ctx: Ctx, rows: readonly T[]): T[] {
  return rows.filter((row) => ctx.inScope(row));
}

/** The row with this id in scope, or the resource's 404 (`run not found`), the same for "missing" and "not yours". */
export function findVisible<T extends { id: string; projectId: string }>(
  ctx: Ctx,
  rows: readonly T[],
  id: string | undefined,
  message: string,
  key: keyof T = "id",
): T {
  const row = rows.find((candidate) => String(candidate[key]) === id && ctx.inScope(candidate));
  if (row === undefined) throw notFound(message);
  return row;
}

/** A page of the in-scope rows that pass `filter`. */
export function pageOf<T extends { projectId: string }>(
  ctx: Ctx,
  rows: readonly T[],
  filter: (row: T) => boolean = () => true,
): PageBody<T> {
  return paginate(ctx.url, visible(ctx, rows).filter(filter));
}

/** `?name=value` filter that matches a row field when the parameter is present. */
export function queryEquals<T>(ctx: Ctx, name: string, read: (row: T) => unknown): (row: T) => boolean {
  const wanted = ctx.url.searchParams.get(name);
  return (row) => wanted === null || String(read(row)) === wanted;
}

export function param(ctx: Ctx, name: string): string {
  return ctx.params[name] ?? "";
}
