import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { z } from "zod";
import { createHttpClient } from "../../src/http";
import { createSseStore, openSse, type SseEvent, type SseStatus } from "../../src/sse";
import { controlledStream, fakeFetch, jsonResponse, type Call } from "../helpers";

const EventSchema = z.object({ stage: z.string() });
type StageEvent = z.infer<typeof EventSchema>;

type Plan = (call: Call, index: number) => Response;

function harness(plan: Plan, onUnauthorized?: () => void) {
  const net = fakeFetch(plan);
  const client = createHttpClient({
    fetch: net.fetch,
    baseUrl: "https://qa.test",
    getToken: () => "tok-t1-qa",
    getProject: () => "p-hos",
    ...(onUnauthorized !== undefined ? { onUnauthorized } : {}),
  });
  const statuses: SseStatus[] = [];
  const events: SseEvent<StageEvent>[] = [];
  const errors: string[] = [];
  const connect = (extra: Partial<Parameters<typeof openSse<StageEvent>>[0]> = {}) =>
    openSse<StageEvent>({
      source: client,
      path: "/v1/runs/r1/events",
      schema: EventSchema,
      onEvent: (e) => events.push(e),
      onStatus: (s) => statuses.push(s),
      onError: (e) => errors.push(e.kind),
      ...extra,
    });
  return { ...net, statuses, events, errors, connect };
}

const flush = () => vi.advanceTimersByTimeAsync(0);

beforeEach(() => {
  vi.useFakeTimers();
});
afterEach(() => {
  vi.useRealTimers();
});

describe("sse", () => {
  it("AC-3 resumes with Last-Event-ID after a drop, emitting reconnecting then open", async () => {
    const first = controlledStream();
    const second = controlledStream();
    const h = harness((_c, i) => (i === 0 ? first.response : second.response));
    const connection = h.connect();
    await flush();

    first.push('id: 40\ndata: {"stage":"S02"}\n\n');
    first.push('id: 41\ndata: {"stage":"S03"}\n\n');
    await flush();
    expect(h.statuses).toEqual(["connecting", "open"]);
    expect(h.events.map((e) => e.id)).toEqual(["40", "41"]);

    first.end();
    await flush();
    expect(h.statuses).toEqual(["connecting", "open", "reconnecting"]);

    await vi.advanceTimersByTimeAsync(1000);
    expect(h.calls).toHaveLength(2);
    expect(h.calls[1]!.headers.get("Last-Event-ID")).toBe("41");
    expect(h.calls[0]!.headers.has("Last-Event-ID")).toBe(false);
    expect(h.calls[1]!.headers.get("Authorization")).toBe("Bearer tok-t1-qa");
    expect(h.calls[1]!.headers.get("X-Forge-Project")).toBe("p-hos");
    expect(h.statuses).toEqual(["connecting", "open", "reconnecting", "open"]);
    expect(connection.lastEventId()).toBe("41");

    second.push('id: 42\ndata: {"stage":"S04"}\n\n');
    await flush();
    expect(h.events.map((e) => e.data.stage)).toEqual(["S02", "S03", "S04"]);
    connection.close();
  });

  it("AC-3 emits stale after 45 s without a heartbeat, then reconnects", async () => {
    const quiet = controlledStream();
    const next = controlledStream();
    const h = harness((_c, i) => (i === 0 ? quiet.response : next.response));
    const connection = h.connect();
    await flush();
    expect(connection.status()).toBe("open");

    await vi.advanceTimersByTimeAsync(44_999);
    expect(h.statuses).not.toContain("stale");
    await vi.advanceTimersByTimeAsync(1);
    expect(h.statuses).toEqual(["connecting", "open", "stale"]);

    await vi.advanceTimersByTimeAsync(1000);
    expect(h.calls).toHaveLength(2);
    expect(h.statuses).toEqual(["connecting", "open", "stale", "reconnecting", "open"]);
    connection.close();
  });

  it("AC-3 comment heartbeats keep the stream fresh", async () => {
    const live = controlledStream();
    const h = harness(() => live.response);
    const connection = h.connect();
    await flush();

    for (let i = 0; i < 4; i += 1) {
      await vi.advanceTimersByTimeAsync(40_000);
      live.push(": ping\n\n");
      await flush();
    }
    expect(h.statuses).toEqual(["connecting", "open"]);
    expect(h.calls).toHaveLength(1);
    connection.close();
  });

  it("resumes from the lastEventId given at start", async () => {
    const h = harness(() => controlledStream().response);
    const connection = h.connect({ lastEventId: "7" });
    await flush();
    expect(h.calls[0]!.headers.get("Last-Event-ID")).toBe("7");
    connection.close();
  });

  it("backs off exponentially after failed attempts and resets once data flows", async () => {
    const ok = controlledStream();
    const h = harness((_c, i) => (i < 3 ? jsonResponse({ code: "x", message: "down" }, 503) : ok.response));
    const connection = h.connect({ backoff: { baseMs: 100, maxMs: 1000 } });
    await flush();
    expect(h.calls).toHaveLength(1);
    await vi.advanceTimersByTimeAsync(100);
    expect(h.calls).toHaveLength(2);
    await vi.advanceTimersByTimeAsync(199);
    expect(h.calls).toHaveLength(2);
    await vi.advanceTimersByTimeAsync(1);
    expect(h.calls).toHaveLength(3);
    await vi.advanceTimersByTimeAsync(400);
    expect(h.calls).toHaveLength(4);
    expect(h.errors).toEqual(["Server", "Server", "Server"]);
    expect(connection.status()).toBe("open");
    connection.close();
  });

  it("honours the server's retry: field as the reconnect delay", async () => {
    const first = controlledStream();
    const h = harness((_c, i) => (i === 0 ? first.response : controlledStream().response));
    const connection = h.connect();
    await flush();
    first.push('retry: 250\nid: 1\ndata: {"stage":"S01"}\n\n');
    first.end();
    await vi.advanceTimersByTimeAsync(250);
    expect(h.calls).toHaveLength(2);
    connection.close();
  });

  it("closes for good on 401 and fires onUnauthorized once, without reconnecting", async () => {
    const onUnauthorized = vi.fn();
    const h = harness(() => jsonResponse({ code: "unauthorized", message: "expired" }, 401), onUnauthorized);
    const connection = h.connect();
    await vi.advanceTimersByTimeAsync(120_000);
    expect(onUnauthorized).toHaveBeenCalledTimes(1);
    expect(h.calls).toHaveLength(1);
    expect(connection.status()).toBe("closed");
    expect(h.errors).toEqual(["Unauthorized"]);
  });

  it("closes for good on 404 but keeps retrying a network error", async () => {
    const missing = harness(() => jsonResponse({ code: "not_found", message: "no run" }, 404));
    missing.connect();
    await vi.advanceTimersByTimeAsync(60_000);
    expect(missing.calls).toHaveLength(1);

    const flaky = harness(() => {
      throw new TypeError("Failed to fetch");
    });
    const connection = flaky.connect({ backoff: { baseMs: 100, maxMs: 100 } });
    await vi.advanceTimersByTimeAsync(350);
    expect(flaky.calls.length).toBeGreaterThanOrEqual(3);
    expect(connection.status()).toBe("connecting");
    connection.close();
  });

  it("close() stops the stream, aborts the request and ignores later data", async () => {
    const live = controlledStream();
    const h = harness(() => live.response);
    const connection = h.connect();
    await flush();
    connection.close();
    expect(connection.status()).toBe("closed");
    expect(h.calls[0]!.signal?.aborted).toBe(true);
    await vi.advanceTimersByTimeAsync(120_000);
    expect(h.calls).toHaveLength(1);
    expect(h.statuses.at(-1)).toBe("closed");
  });

  it("skips events that fail the schema and reports them", async () => {
    const live = controlledStream();
    const h = harness(() => live.response);
    const connection = h.connect();
    await flush();
    live.push('id: 1\ndata: {"stage":5}\n\n');
    live.push("id: 2\ndata: not json\n\n");
    live.push('id: 3\ndata: {"stage":"S05"}\n\n');
    await flush();
    expect(h.events.map((e) => e.data.stage)).toEqual(["S05"]);
    expect(h.errors).toEqual(["Parse", "Parse"]);
    connection.close();
  });

  it("parses named events, multi-line data and CRLF split across chunks", async () => {
    const live = controlledStream();
    const seen: SseEvent<unknown>[] = [];
    const net = fakeFetch(() => live.response);
    const client = createHttpClient({ fetch: net.fetch, baseUrl: "https://qa.test", getToken: () => "t" });
    const connection = openSse<unknown>({
      source: client,
      path: "/v1/runs/r1/events",
      schema: { parse: (v: unknown) => v },
      onEvent: (e) => seen.push(e),
    });
    await flush();
    live.push('event: stage\r\nid: 9\r\ndata: {"a":\r\n');
    live.push('data: 1}\r');
    live.push("\n\r\n");
    live.push("event: heartbeat\ndata: {}\n\n");
    await flush();
    expect(seen).toEqual([{ id: "9", type: "stage", data: { a: 1 } }]);
    connection.close();
  });

  it("createSseStore opens on the first subscriber, closes on the last and exposes a stable snapshot", async () => {
    const live = controlledStream();
    const net = fakeFetch(() => live.response);
    const client = createHttpClient({ fetch: net.fetch, baseUrl: "https://qa.test", getToken: () => "t" });
    const store = createSseStore<StageEvent>({ source: client, path: "/v1/runs/r1/events", schema: EventSchema });
    const handler = vi.fn();
    store.setHandler(handler);
    expect(net.calls).toHaveLength(0);

    const listener = vi.fn();
    const unsubscribeA = store.subscribe(listener);
    const unsubscribeB = store.subscribe(() => undefined);
    await flush();
    expect(net.calls).toHaveLength(1);
    const open = store.getSnapshot();
    expect(open.status).toBe("open");
    expect(store.getSnapshot()).toBe(open);

    live.push('id: 5\ndata: {"stage":"S01"}\n\n');
    await flush();
    expect(store.getSnapshot().lastEventId).toBe("5");
    expect(handler).toHaveBeenCalledTimes(1);

    unsubscribeA();
    expect(net.calls[0]!.signal?.aborted).toBe(false);
    unsubscribeB();
    expect(net.calls[0]!.signal?.aborted).toBe(true);
  });
});
