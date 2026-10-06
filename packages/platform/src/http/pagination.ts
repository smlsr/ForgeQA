import { err, ok, type Result } from "../result";
import type { ApiError, HttpClient, Parser, QueryValue, RequestOptions } from "./types";

/** List envelope of every paginated endpoint: `{items[], nextCursor}`. */
export interface Page<T> {
  items: T[];
  nextCursor?: string | null | undefined;
}

export interface PageOptions extends Omit<RequestOptions, "query"> {
  limit?: number;
  cursor?: string | null;
  query?: Record<string, QueryValue>;
}

export function pageQuery(options: PageOptions): Record<string, QueryValue> {
  return {
    ...options.query,
    limit: options.limit,
    cursor: options.cursor ?? undefined,
  };
}

export function getPage<T>(
  client: HttpClient,
  path: string,
  schema: Parser<Page<T>>,
  options: PageOptions = {},
): Promise<Result<Page<T>, ApiError>> {
  const request: RequestOptions = { query: pageQuery(options) };
  if (options.headers !== undefined) request.headers = options.headers;
  if (options.signal !== undefined) request.signal = options.signal;
  return client.get(path, schema, request);
}

/** Follows `nextCursor` until it is empty; yields one `Result` per page and stops after the first error. */
export async function* iteratePages<T>(
  client: HttpClient,
  path: string,
  schema: Parser<Page<T>>,
  options: PageOptions = {},
): AsyncGenerator<Result<Page<T>, ApiError>, void, undefined> {
  let cursor = options.cursor ?? null;
  for (;;) {
    const result = await getPage(client, path, schema, { ...options, cursor });
    yield result;
    if (!result.ok) return;
    const next = result.value.nextCursor;
    if (next === undefined || next === null || next === "" || next === cursor) return;
    cursor = next;
  }
}

/** Reads every page into one list. `maxPages` bounds a server that never ends the cursor chain. */
export async function collectItems<T>(
  client: HttpClient,
  path: string,
  schema: Parser<Page<T>>,
  options: PageOptions & { maxPages?: number } = {},
): Promise<Result<T[], ApiError>> {
  const { maxPages = 100, ...pageOptions } = options;
  const items: T[] = [];
  let pages = 0;
  for await (const result of iteratePages(client, path, schema, pageOptions)) {
    if (!result.ok) return err(result.error);
    items.push(...result.value.items);
    pages += 1;
    if (pages >= maxPages) break;
  }
  return ok(items);
}
