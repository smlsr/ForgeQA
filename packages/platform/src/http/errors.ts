import type { ApiError, ApiErrorKind } from "./types";

export function kindForStatus(status: number): ApiErrorKind {
  if (status === 401) return "Unauthorized";
  if (status === 403) return "Forbidden";
  if (status === 404) return "NotFound";
  if (status === 409) return "Conflict";
  if (status === 422) return "Validation";
  if (status === 429) return "RateLimited";
  if (status >= 500) return "Server";
  return "BadRequest";
}

function asRecord(value: unknown): Record<string, unknown> | undefined {
  return typeof value === "object" && value !== null && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : undefined;
}

function retryAfterMs(header: string | null): number | undefined {
  if (header === null) return undefined;
  const seconds = Number(header);
  if (Number.isFinite(seconds) && seconds >= 0) return Math.round(seconds * 1000);
  const at = Date.parse(header);
  return Number.isNaN(at) ? undefined : Math.max(0, at - Date.now());
}

/** Builds the typed error for a non-2xx response. The body is the server's `{code, message}`. */
export async function errorFromResponse(
  response: Response,
  context: { method: string; path: string },
): Promise<ApiError> {
  let body: unknown;
  try {
    const text = await response.text();
    body = text.length > 0 ? JSON.parse(text) : undefined;
  } catch {
    body = undefined;
  }
  const record = asRecord(body);
  const message =
    typeof record?.message === "string" && record.message.length > 0
      ? record.message
      : response.statusText || `HTTP ${response.status}`;
  const error: ApiError = {
    kind: kindForStatus(response.status),
    status: response.status,
    message,
    method: context.method,
    path: context.path,
  };
  if (typeof record?.code === "string") error.code = record.code;
  if (record !== undefined) error.details = record;
  const wait = retryAfterMs(response.headers.get("Retry-After"));
  if (wait !== undefined) error.retryAfterMs = wait;
  return error;
}

export function isAbort(thrown: unknown): boolean {
  return typeof thrown === "object" && thrown !== null && (thrown as { name?: unknown }).name === "AbortError";
}

export function networkError(thrown: unknown, context: { method: string; path: string }): ApiError {
  if (isAbort(thrown)) {
    return { kind: "Aborted", message: "Request aborted", ...context };
  }
  const message = thrown instanceof Error ? thrown.message : "Network request failed";
  return { kind: "Network", message, ...context };
}
