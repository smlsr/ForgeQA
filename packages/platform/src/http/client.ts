import { err, ok } from "../result";
import { errorFromResponse, networkError } from "./errors";
import type {
  ApiError,
  ApiResult,
  HttpClient,
  HttpClientOptions,
  Parser,
  RequestOptions,
  RetryOptions,
} from "./types";

const RETRYABLE_STATUS = new Set([502, 503, 504]);

type Method = "GET" | "POST" | "PUT" | "PATCH" | "DELETE";

function defaultSleep(ms: number, signal?: AbortSignal): Promise<void> {
  return new Promise((resolve) => {
    const timer = setTimeout(resolve, ms);
    signal?.addEventListener(
      "abort",
      () => {
        clearTimeout(timer);
        resolve();
      },
      { once: true },
    );
  });
}

function buildUrl(baseUrl: string, path: string, query: RequestOptions["query"]): string {
  const base = baseUrl.endsWith("/") ? baseUrl.slice(0, -1) : baseUrl;
  const rel = path.startsWith("/") ? path : `/${path}`;
  const params = new URLSearchParams();
  for (const [key, value] of Object.entries(query ?? {})) {
    if (value !== undefined && value !== null) params.set(key, String(value));
  }
  const qs = params.toString();
  return `${base}${rel}${qs.length > 0 ? `?${qs}` : ""}`;
}

function parseWith<T>(schema: Parser<T>, input: unknown): { ok: true; value: T } | { ok: false; issues: unknown } {
  if ("safeParse" in schema) {
    const parsed = schema.safeParse(input);
    return parsed.success ? { ok: true, value: parsed.data } : { ok: false, issues: parsed.error };
  }
  try {
    return { ok: true, value: schema.parse(input) };
  } catch (thrown) {
    return { ok: false, issues: thrown };
  }
}

/**
 * Typed HTTP client. `fetch` and the token provider are injected, so the same code runs in a
 * page, a test, or an extension worker. Every method resolves to a Result; nothing throws.
 */
export function createHttpClient(options: HttpClientOptions): HttpClient {
  const retry: Required<Omit<RetryOptions, "sleep">> & Pick<RetryOptions, "sleep"> = {
    retries: options.retry?.retries ?? 2,
    baseDelayMs: options.retry?.baseDelayMs ?? 250,
    maxDelayMs: options.retry?.maxDelayMs ?? 4000,
    ...(options.retry?.sleep !== undefined ? { sleep: options.retry.sleep } : {}),
  };
  const sleep = retry.sleep ?? defaultSleep;
  const newKey = options.newKey ?? (() => crypto.randomUUID());

  async function send(
    method: Method,
    path: string,
    init: { body?: unknown; options?: RequestOptions; accept: string; retryable: boolean },
  ): Promise<ApiResult<Response>> {
    const context = { method, path };
    const requestOptions = init.options ?? {};
    const span = options.telemetry?.startRequest(context);
    const finish = (result: ApiResult<Response>): ApiResult<Response> => {
      if (result.ok) span?.end({ status: result.value.status });
      else {
        const outcome: { status?: number; errorKind: ApiError["kind"] } = { errorKind: result.error.kind };
        if (result.error.status !== undefined) outcome.status = result.error.status;
        span?.end(outcome);
      }
      return result;
    };

    let headers: Record<string, string>;
    try {
      headers = { Accept: init.accept, ...requestOptions.headers };
      const token = await options.getToken();
      if (token) headers.Authorization = `Bearer ${token}`;
      const project = options.getProject?.();
      if (project) headers["X-Forge-Project"] = project;
      if (span?.traceparent) headers.traceparent = span.traceparent;
      if (method === "POST" && requestOptions.idempotencyKey !== undefined) {
        headers["Idempotency-Key"] =
          requestOptions.idempotencyKey === true ? newKey() : requestOptions.idempotencyKey;
      }
    } catch (thrown) {
      return finish(err(networkError(thrown, context)));
    }

    const hasBody = init.body !== undefined;
    if (hasBody) headers["Content-Type"] = "application/json";
    const url = buildUrl(options.baseUrl, path, requestOptions.query);
    const maxAttempts = init.retryable && method === "GET" ? retry.retries + 1 : 1;

    for (let attempt = 0; ; attempt += 1) {
      let response: Response;
      try {
        const requestInit: RequestInit = { method, headers };
        if (hasBody) requestInit.body = JSON.stringify(init.body);
        if (requestOptions.signal !== undefined) requestInit.signal = requestOptions.signal;
        response = await options.fetch(url, requestInit);
      } catch (thrown) {
        return finish(err(networkError(thrown, context)));
      }

      if (response.ok) return finish(ok(response));

      if (RETRYABLE_STATUS.has(response.status) && attempt + 1 < maxAttempts) {
        await sleep(Math.min(retry.baseDelayMs * 2 ** attempt, retry.maxDelayMs), requestOptions.signal);
        if (requestOptions.signal?.aborted) {
          return finish(err({ kind: "Aborted", message: "Request aborted", ...context }));
        }
        continue;
      }

      const error = await errorFromResponse(response, context);
      if (response.status === 401) {
        try {
          options.onUnauthorized?.();
        } catch {
          // A failing hook must not turn a handled 401 into an exception.
        }
      }
      return finish(err(error));
    }
  }

  async function request<T>(
    method: Method,
    path: string,
    schema: Parser<T>,
    body: unknown,
    requestOptions: RequestOptions | undefined,
  ): Promise<ApiResult<T>> {
    const sent = await send(method, path, {
      body,
      ...(requestOptions !== undefined ? { options: requestOptions } : {}),
      accept: "application/json",
      retryable: true,
    });
    if (!sent.ok) return sent;
    const context = { method, path };
    let payload: unknown;
    try {
      const text = await sent.value.text();
      payload = text.length > 0 ? JSON.parse(text) : undefined;
    } catch (thrown) {
      if (thrown instanceof SyntaxError) {
        return err({ kind: "Parse", status: sent.value.status, message: "Response was not valid JSON", ...context });
      }
      return err(networkError(thrown, context));
    }
    const parsed = parseWith(schema, payload);
    if (!parsed.ok) {
      return err({
        kind: "Parse",
        status: sent.value.status,
        message: "Response did not match the contract",
        details: parsed.issues,
        ...context,
      });
    }
    return ok(parsed.value);
  }

  async function requestVoid(
    method: Method,
    path: string,
    requestOptions: RequestOptions | undefined,
  ): Promise<ApiResult<void>> {
    const sent = await send(method, path, {
      ...(requestOptions !== undefined ? { options: requestOptions } : {}),
      accept: "application/json",
      retryable: true,
    });
    if (!sent.ok) return sent;
    try {
      await sent.value.arrayBuffer();
    } catch {
      // The status already says the call succeeded; an unread body is not an error.
    }
    return ok(undefined);
  }

  return {
    get: (path, schema, o) => request("GET", path, schema, undefined, o),
    post: (path, schema, body, o) => request("POST", path, schema, body, o),
    put: (path, schema, body, o) => request("PUT", path, schema, body, o),
    patch: (path, schema, body, o) => request("PATCH", path, schema, body, o),
    delete: (path, o) => requestVoid("DELETE", path, o),
    stream: (path, o) =>
      send("GET", path, {
        accept: "text/event-stream",
        retryable: false,
        ...(o !== undefined ? { options: o } : {}),
      }),
  };
}
