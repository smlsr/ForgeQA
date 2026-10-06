import type { ApiError, ApiErrorKind } from "@forge-qa/platform/http";

const KINDS: readonly ApiErrorKind[] = [
  "Unauthorized",
  "Forbidden",
  "NotFound",
  "Conflict",
  "Validation",
  "RateLimited",
  "BadRequest",
  "Server",
  "Network",
  "Aborted",
  "Parse",
];

/** API hooks throw the `ApiError` of a failed `Result`, so error boundaries and queries receive it as is. */
export function isApiError(value: unknown): value is ApiError {
  if (typeof value !== "object" || value === null) return false;
  const candidate = value as Partial<Record<keyof ApiError, unknown>>;
  return (
    typeof candidate.kind === "string" &&
    (KINDS as readonly string[]).includes(candidate.kind) &&
    typeof candidate.message === "string" &&
    typeof candidate.method === "string" &&
    typeof candidate.path === "string"
  );
}

/** Errors that no retry will fix: the server understood the request and said no. */
export function isClientRefusal(error: unknown): boolean {
  return (
    isApiError(error) &&
    (error.kind === "Unauthorized" ||
      error.kind === "Forbidden" ||
      error.kind === "NotFound" ||
      error.kind === "BadRequest" ||
      error.kind === "Validation" ||
      error.kind === "Conflict" ||
      error.kind === "Aborted")
  );
}
