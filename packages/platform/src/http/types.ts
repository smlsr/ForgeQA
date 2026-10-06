import type { Result } from "../result";

export type SafeParseResult<T> = { success: true; data: T } | { success: false; error: unknown };

/** What a contract schema must offer. A Zod schema satisfies both shapes. */
export type Parser<T> =
  | { safeParse(input: unknown): SafeParseResult<T> }
  | { parse(input: unknown): T };

export type ApiErrorKind =
  | "Unauthorized"
  | "Forbidden"
  | "NotFound"
  | "Conflict"
  | "Validation"
  | "RateLimited"
  | "BadRequest"
  | "Server"
  | "Network"
  | "Aborted"
  | "Parse";

export interface ApiError {
  kind: ApiErrorKind;
  /** HTTP status; absent when no response arrived. */
  status?: number;
  message: string;
  /** Machine code from the server's `{code, message}` body. */
  code?: string;
  method: string;
  /** Request path as given to the client: no base URL, no query string. */
  path: string;
  retryAfterMs?: number;
  /** The server's JSON error body, or the schema issues for a Parse error. */
  details?: unknown;
}

export type ApiResult<T> = Result<T, ApiError>;

export type QueryValue = string | number | boolean | null | undefined;

export interface RequestOptions {
  query?: Record<string, QueryValue>;
  headers?: Record<string, string>;
  signal?: AbortSignal;
  /** POST only. `true` generates a key; a string is sent as given. */
  idempotencyKey?: string | true;
}

export interface HttpTelemetrySpan {
  readonly traceparent: string | undefined;
  end(outcome: { status?: number; errorKind?: ApiErrorKind }): void;
}

/** Implemented by `@forge-qa/platform/telemetry`; injected so `http` never imports a vendor SDK. */
export interface HttpTelemetry {
  startRequest(info: { method: string; path: string }): HttpTelemetrySpan;
}

export type MaybePromise<T> = T | Promise<T>;

export interface RetryOptions {
  /** Extra attempts for an idempotent GET that got 502/503/504. Default 2. */
  retries?: number;
  /** First delay; doubles each attempt. Default 250 ms. */
  baseDelayMs?: number;
  maxDelayMs?: number;
  sleep?: (ms: number, signal?: AbortSignal) => Promise<void>;
}

export interface HttpClientOptions {
  fetch: typeof fetch;
  baseUrl: string;
  getToken: () => MaybePromise<string | null | undefined>;
  getProject?: () => string | null | undefined;
  telemetry?: HttpTelemetry;
  /** Called once for each response with status 401. */
  onUnauthorized?: () => void;
  retry?: RetryOptions;
  /** Source of Idempotency-Key values. Default `crypto.randomUUID`. */
  newKey?: () => string;
}

export interface HttpClient {
  get<T>(path: string, schema: Parser<T>, options?: RequestOptions): Promise<ApiResult<T>>;
  post<T>(path: string, schema: Parser<T>, body?: unknown, options?: RequestOptions): Promise<ApiResult<T>>;
  put<T>(path: string, schema: Parser<T>, body?: unknown, options?: RequestOptions): Promise<ApiResult<T>>;
  patch<T>(path: string, schema: Parser<T>, body?: unknown, options?: RequestOptions): Promise<ApiResult<T>>;
  delete(path: string, options?: RequestOptions): Promise<ApiResult<void>>;
  /** Authorised GET that returns the raw response, for streams. No retries. */
  stream(path: string, options?: RequestOptions): Promise<ApiResult<Response>>;
}
