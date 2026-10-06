import type { ApiError, ApiResult, Parser, RequestOptions } from "../http";
import { createSseParser } from "./parser";

export type SseStatus = "connecting" | "open" | "reconnecting" | "stale" | "closed";

export interface SseSource {
  stream(path: string, options?: RequestOptions): Promise<ApiResult<Response>>;
}

export interface SseEvent<T> {
  /** Last event id up to and including this event. */
  id: string | undefined;
  /** The `event:` name; "message" when absent. */
  type: string;
  data: T;
}

export interface SseBackoff {
  baseMs?: number;
  maxMs?: number;
}

export interface SseOptions<T> {
  source: SseSource;
  path: string;
  query?: RequestOptions["query"];
  schema: Parser<T>;
  onEvent(event: SseEvent<T>): void;
  onStatus?(status: SseStatus): void;
  onError?(error: ApiError): void;
  /** Resume point for a first connection. */
  lastEventId?: string;
  /** No bytes (events or `:` comments) for this long marks the stream stale. Default 45 000 ms. */
  heartbeatTimeoutMs?: number;
  backoff?: SseBackoff;
}

export interface SseConnection {
  close(): void;
  status(): SseStatus;
  lastEventId(): string | undefined;
}

const HEARTBEAT_EVENTS = new Set(["heartbeat", "ping"]);
const FATAL_KINDS = new Set<ApiError["kind"]>([
  "Unauthorized",
  "Forbidden",
  "NotFound",
  "Conflict",
  "Validation",
  "BadRequest",
]);

function parseData<T>(schema: Parser<T>, raw: string): { ok: true; value: T } | { ok: false; issues: unknown } {
  let json: unknown;
  try {
    json = JSON.parse(raw);
  } catch (thrown) {
    return { ok: false, issues: thrown };
  }
  if ("safeParse" in schema) {
    const parsed = schema.safeParse(json);
    return parsed.success ? { ok: true, value: parsed.data } : { ok: false, issues: parsed.error };
  }
  try {
    return { ok: true, value: schema.parse(json) };
  } catch (thrown) {
    return { ok: false, issues: thrown };
  }
}

/**
 * Server-sent events over an authorised fetch stream. Resumes with `Last-Event-ID`, reconnects
 * with exponential backoff, and reports `stale` when nothing arrives for the heartbeat window.
 */
export function openSse<T>(options: SseOptions<T>): SseConnection {
  const heartbeatMs = options.heartbeatTimeoutMs ?? 45_000;
  const baseMs = options.backoff?.baseMs ?? 1000;
  const maxMs = options.backoff?.maxMs ?? 30_000;

  let status: SseStatus = "connecting";
  let closed = false;
  let lastEventId = options.lastEventId;
  let failures = 0;
  let serverRetryMs: number | undefined;
  let controller: AbortController | undefined;
  let reader: ReadableStreamDefaultReader<Uint8Array> | undefined;
  let heartbeat: ReturnType<typeof setTimeout> | undefined;
  let wake: (() => void) | undefined;
  let wakeTimer: ReturnType<typeof setTimeout> | undefined;
  let hasOpened = false;

  function setStatus(next: SseStatus): void {
    if (status === next) return;
    status = next;
    options.onStatus?.(next);
  }

  function report(error: ApiError): void {
    options.onError?.(error);
  }

  function sleep(ms: number): Promise<void> {
    return new Promise((resolve) => {
      wake = resolve;
      wakeTimer = setTimeout(resolve, ms);
    });
  }

  function clearHeartbeat(): void {
    if (heartbeat !== undefined) clearTimeout(heartbeat);
    heartbeat = undefined;
  }

  function nextDelay(): number {
    if (serverRetryMs !== undefined) return serverRetryMs;
    return Math.min(baseMs * 2 ** Math.max(0, failures - 1), maxMs);
  }

  /** Reads one response body until it ends, goes stale, or is closed. */
  async function consume(response: Response): Promise<"ended" | "stale"> {
    const body = response.body;
    if (body === null) return "ended";
    const decoder = new TextDecoder();
    const parser = createSseParser({
      onRetry: (ms) => {
        serverRetryMs = ms;
      },
      onMessage: (message) => {
        if (message.id !== undefined) lastEventId = message.id;
        if (HEARTBEAT_EVENTS.has(message.type)) return;
        const parsed = parseData(options.schema, message.data);
        if (!parsed.ok) {
          report({
            kind: "Parse",
            message: "Event did not match the contract",
            method: "GET",
            path: options.path,
            details: parsed.issues,
          });
          return;
        }
        options.onEvent({ id: lastEventId, type: message.type, data: parsed.value });
      },
    });

    const activeReader = body.getReader();
    reader = activeReader;
    let timedOut = false;
    const arm = (): void => {
      clearHeartbeat();
      heartbeat = setTimeout(() => {
        timedOut = true;
        setStatus("stale");
        void activeReader.cancel().catch(() => undefined);
      }, heartbeatMs);
    };
    arm();
    let sawBytes = false;
    try {
      for (;;) {
        const chunk = await activeReader.read();
        if (chunk.done) break;
        if (!sawBytes) {
          sawBytes = true;
          failures = 0;
        }
        arm();
        parser.push(decoder.decode(chunk.value, { stream: true }));
      }
    } catch {
      // A broken body is a dropped connection; the caller reconnects.
    } finally {
      clearHeartbeat();
      reader = undefined;
    }
    return timedOut ? "stale" : "ended";
  }

  async function run(): Promise<void> {
    while (!closed) {
      setStatus(hasOpened ? "reconnecting" : "connecting");
      controller = new AbortController();
      const requestOptions: RequestOptions = { signal: controller.signal };
      if (options.query !== undefined) requestOptions.query = options.query;
      if (lastEventId !== undefined) requestOptions.headers = { "Last-Event-ID": lastEventId };
      const result = await options.source.stream(options.path, requestOptions);
      if (closed) return;

      if (!result.ok) {
        report(result.error);
        if (FATAL_KINDS.has(result.error.kind)) {
          setStatus("closed");
          closed = true;
          return;
        }
        failures += 1;
        await sleep(nextDelay());
        continue;
      }

      hasOpened = true;
      setStatus("open");
      const outcome = await consume(result.value);
      if (closed) return;
      failures += 1;
      if (outcome === "stale") {
        setStatus("stale");
      } else {
        setStatus("reconnecting");
      }
      controller.abort();
      await sleep(nextDelay());
    }
  }

  options.onStatus?.(status);
  void run();

  return {
    close() {
      if (closed) return;
      closed = true;
      clearHeartbeat();
      if (wakeTimer !== undefined) clearTimeout(wakeTimer);
      controller?.abort();
      void reader?.cancel().catch(() => undefined);
      wake?.();
      setStatus("closed");
    },
    status: () => status,
    lastEventId: () => lastEventId,
  };
}
