import { ApiFailure } from "./failure";

export const DEFAULT_LIMIT = 50;
export const MAX_LIMIT = 500;

export interface PageBody<T> {
  items: T[];
  nextCursor: string | null;
}

function encode(offset: number): string {
  return btoa(`o:${offset}`).replaceAll("+", "-").replaceAll("/", "_");
}

function decode(cursor: string): number {
  try {
    const text = atob(cursor.replaceAll("-", "+").replaceAll("_", "/"));
    const match = /^o:(\d+)$/.exec(text);
    if (match?.[1] !== undefined) return Number(match[1]);
  } catch {
    // Not base64: reported below as one error for every malformed cursor.
  }
  throw new ApiFailure(400, "bad_request", "cursor is not a cursor this API issued");
}

/** Cursor pagination of `?limit=` (default 50, max 500) and `?cursor=`; the envelope is `{items, nextCursor}`. */
export function paginate<T>(url: URL, items: readonly T[]): PageBody<T> {
  const rawLimit = url.searchParams.get("limit");
  const limit = rawLimit === null ? DEFAULT_LIMIT : Number(rawLimit);
  if (!Number.isInteger(limit) || limit < 1 || limit > MAX_LIMIT) {
    throw new ApiFailure(400, "bad_request", `limit must be an integer from 1 to ${MAX_LIMIT}`);
  }
  const cursor = url.searchParams.get("cursor");
  const offset = cursor === null || cursor === "" ? 0 : decode(cursor);
  const end = offset + limit;
  return { items: items.slice(offset, end), nextCursor: end < items.length ? encode(end) : null };
}
