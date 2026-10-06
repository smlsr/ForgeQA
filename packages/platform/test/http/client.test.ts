import { describe, expect, it, vi } from "vitest";
import { z } from "zod";
import { createHttpClient, type ApiError, type HttpTelemetry } from "../../src/http";
import { fakeFetch, jsonResponse } from "../helpers";

const RunSchema = z.object({ id: z.string(), status: z.string() });
const TOKEN = "tok-t1-qa";
const TRACEPARENT = "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01";

const telemetry: HttpTelemetry = {
  startRequest: () => ({ traceparent: TRACEPARENT, end: () => undefined }),
};

function setup(handler: Parameters<typeof fakeFetch>[0], extra: Partial<Parameters<typeof createHttpClient>[0]> = {}) {
  const net = fakeFetch(handler);
  const onUnauthorized = vi.fn();
  const sleep = vi.fn(() => Promise.resolve());
  const client = createHttpClient({
    fetch: net.fetch,
    baseUrl: "https://qa.example.test/",
    getToken: () => TOKEN,
    getProject: () => "p-hos",
    telemetry,
    onUnauthorized,
    retry: { sleep, baseDelayMs: 100, maxDelayMs: 1000 },
    newKey: () => "key-1",
    ...extra,
  });
  return { client, onUnauthorized, sleep, ...net };
}

describe("http client", () => {
  it("AC-1 sends Bearer, X-Forge-Project and traceparent and returns the parsed body as ok", async () => {
    const { client, calls } = setup(() => jsonResponse({ id: "r1", status: "passed" }));

    const result = await client.get("/v1/runs/r1", RunSchema);

    expect(result).toEqual({ ok: true, value: { id: "r1", status: "passed" } });
    expect(calls).toHaveLength(1);
    const call = calls[0]!;
    expect(call.url).toBe("https://qa.example.test/v1/runs/r1");
    expect(call.method).toBe("GET");
    expect(call.headers.get("Authorization")).toBe(`Bearer ${TOKEN}`);
    expect(call.headers.get("X-Forge-Project")).toBe("p-hos");
    expect(call.headers.get("traceparent")).toBe(TRACEPARENT);
  });

  it("AC-2 a 401 fires onUnauthorized once and resolves to err(Unauthorized) without throwing", async () => {
    const { client, onUnauthorized, calls } = setup(() =>
      jsonResponse({ code: "unauthorized", message: "token expired" }, 401),
    );

    const result = await client.get("/v1/runs/r1", RunSchema);

    expect(result.ok).toBe(false);
    if (result.ok) return;
    expect(result.error.kind).toBe("Unauthorized");
    expect(result.error.status).toBe(401);
    expect(result.error.code).toBe("unauthorized");
    expect(result.error.message).toBe("token expired");
    expect(onUnauthorized).toHaveBeenCalledTimes(1);
    expect(calls).toHaveLength(1);
  });

  it("AC-2 a 401 on a POST and a DELETE also resolve to err(Unauthorized)", async () => {
    const { client, onUnauthorized } = setup(() => jsonResponse({ code: "unauthorized", message: "no" }, 401));
    const post = await client.post("/v1/runs", RunSchema, { ticket: "T-1" });
    const del = await client.delete("/v1/runs/r1");
    expect(post.ok === false && post.error.kind).toBe("Unauthorized");
    expect(del.ok === false && del.error.kind).toBe("Unauthorized");
    expect(onUnauthorized).toHaveBeenCalledTimes(2);
  });

  it("AC-2 a 404 maps to err(NotFound) carrying the request path", async () => {
    const { client, onUnauthorized } = setup(() => jsonResponse({ code: "not_found", message: "run not found" }, 404));

    const result = await client.get("/v1/runs/r404", RunSchema, { query: { include: "steps" } });

    expect(result.ok).toBe(false);
    if (result.ok) return;
    expect(result.error.kind).toBe("NotFound");
    expect(result.error.path).toBe("/v1/runs/r404");
    expect(result.error.method).toBe("GET");
    expect(onUnauthorized).not.toHaveBeenCalled();
  });

  it("AC-2 a throwing onUnauthorized hook does not leak an exception", async () => {
    const { client } = setup(() => jsonResponse({}, 401), {
      onUnauthorized: () => {
        throw new Error("hook broke");
      },
    });
    const result = await client.get("/v1/runs/r1", RunSchema);
    expect(result.ok === false && result.error.kind).toBe("Unauthorized");
  });

  it.each([
    [400, "BadRequest"],
    [403, "Forbidden"],
    [409, "Conflict"],
    [422, "Validation"],
    [429, "RateLimited"],
    [500, "Server"],
  ] as const)("maps status %i to %s", async (status, kind) => {
    const { client } = setup(() => jsonResponse({ code: "c", message: "m" }, status, { "Retry-After": "3" }));
    const result = await client.post("/v1/runs", RunSchema, {});
    expect(result.ok).toBe(false);
    if (result.ok) return;
    expect(result.error.kind).toBe(kind);
    expect(result.error.status).toBe(status);
    if (status === 429) expect(result.error.retryAfterMs).toBe(3000);
  });

  it("falls back to the status text when the error body is not JSON", async () => {
    const { client } = setup(() => new Response("<html>bad gateway</html>", { status: 500, statusText: "Boom" }));
    const result = await client.get("/v1/runs/r1", RunSchema);
    expect(result.ok === false && result.error.message).toBe("Boom");
  });

  it("sends the JSON body, an Idempotency-Key on POST, and no key on other verbs", async () => {
    const { client, calls } = setup((call) => jsonResponse({ id: call.method, status: "ok" }, 201));

    await client.post("/v1/runs", RunSchema, { ticket: "T-1" }, { idempotencyKey: true });
    await client.post("/v1/runs", RunSchema, {}, { idempotencyKey: "mine" });
    await client.post("/v1/runs", RunSchema, {});
    await client.put("/v1/runs/r1", RunSchema, {}, { idempotencyKey: true });

    expect(calls[0]!.body).toBe('{"ticket":"T-1"}');
    expect(calls[0]!.headers.get("Content-Type")).toBe("application/json");
    expect(calls[0]!.headers.get("Idempotency-Key")).toBe("key-1");
    expect(calls[1]!.headers.get("Idempotency-Key")).toBe("mine");
    expect(calls[2]!.headers.get("Idempotency-Key")).toBeNull();
    expect(calls[3]!.headers.get("Idempotency-Key")).toBeNull();
  });

  it("encodes query parameters and skips empty ones", async () => {
    const { client, calls } = setup(() => jsonResponse({ id: "1", status: "ok" }));
    await client.get("/v1/runs", RunSchema, { query: { limit: 20, cursor: undefined, q: "a b", all: false, none: null } });
    expect(calls[0]!.url).toBe("https://qa.example.test/v1/runs?limit=20&q=a+b&all=false");
  });

  it("omits Authorization and X-Forge-Project when there is no token or project", async () => {
    const { client, calls } = setup(() => jsonResponse({ id: "1", status: "ok" }), {
      getToken: () => null,
      getProject: () => undefined,
    });
    await client.get("/v1/runs/1", RunSchema);
    expect(calls[0]!.headers.has("Authorization")).toBe(false);
    expect(calls[0]!.headers.has("X-Forge-Project")).toBe(false);
  });

  it("awaits an async token provider on every request", async () => {
    let n = 0;
    const { client, calls } = setup(() => jsonResponse({ id: "1", status: "ok" }), {
      getToken: () => Promise.resolve(`t${++n}`),
    });
    await client.get("/v1/runs/1", RunSchema);
    await client.get("/v1/runs/1", RunSchema);
    expect(calls.map((c) => c.headers.get("Authorization"))).toEqual(["Bearer t1", "Bearer t2"]);
  });

  it("retries an idempotent GET on 502/503/504 with doubling backoff, then returns the success", async () => {
    const statuses = [503, 502, 200];
    const { client, calls, sleep } = setup((_c, i) =>
      statuses[i] === 200 ? jsonResponse({ id: "r1", status: "ok" }) : jsonResponse({ code: "x", message: "m" }, statuses[i]!),
    );

    const result = await client.get("/v1/runs/r1", RunSchema);

    expect(result.ok).toBe(true);
    expect(calls).toHaveLength(3);
    expect(sleep.mock.calls.map((c: unknown[]) => c[0])).toEqual([100, 200]);
  });

  it("gives up after the retry budget and reports the Server error", async () => {
    const { client, calls } = setup(() => jsonResponse({ code: "x", message: "down" }, 504));
    const result = await client.get("/v1/runs/r1", RunSchema);
    expect(calls).toHaveLength(3);
    expect(result.ok === false && result.error.kind).toBe("Server");
  });

  it("never retries a POST, a DELETE, a 500 or a 429", async () => {
    const down = setup(() => jsonResponse({}, 503));
    await down.client.post("/v1/runs", RunSchema, {});
    await down.client.delete("/v1/runs/r1");
    expect(down.calls).toHaveLength(2);

    const plain = setup(() => jsonResponse({}, 500));
    await plain.client.get("/v1/runs/r1", RunSchema);
    expect(plain.calls).toHaveLength(1);

    const limited = setup(() => jsonResponse({}, 429));
    await limited.client.get("/v1/runs/r1", RunSchema);
    expect(limited.calls).toHaveLength(1);
  });

  it("resolves a thrown fetch to err(Network) and an abort to err(Aborted)", async () => {
    const failing = setup(() => {
      throw new TypeError("Failed to fetch");
    });
    const network = await failing.client.get("/v1/runs/r1", RunSchema);
    expect(network.ok === false && network.error.kind).toBe("Network");
    expect(network.ok === false && network.error.message).toBe("Failed to fetch");

    const aborting = setup(() => {
      throw new DOMException("aborted", "AbortError");
    });
    const aborted = await aborting.client.get("/v1/runs/r1", RunSchema);
    expect(aborted.ok === false && aborted.error.kind).toBe("Aborted");
  });

  it("resolves a failing token provider to an error instead of throwing", async () => {
    const { client, calls } = setup(() => jsonResponse({}), {
      getToken: () => {
        throw new Error("storage unavailable");
      },
    });
    const result = await client.get("/v1/runs/r1", RunSchema);
    expect(result.ok).toBe(false);
    expect(calls).toHaveLength(0);
  });

  it("reports Parse when the body is not JSON or does not match the schema", async () => {
    const notJson = setup(() => new Response("not json", { status: 200 }));
    const a = await notJson.client.get("/v1/runs/r1", RunSchema);
    expect(a.ok === false && a.error.kind).toBe("Parse");

    const wrongShape = setup(() => jsonResponse({ id: 5 }));
    const b = await wrongShape.client.get("/v1/runs/r1", RunSchema);
    expect(b.ok === false && b.error.kind).toBe("Parse");
    expect(b.ok === false && b.error.details).toBeDefined();
  });

  it("accepts a parse-only schema and treats an empty body as undefined", async () => {
    const { client } = setup(() => new Response(null, { status: 204 }));
    const result = await client.post("/v1/runs/r1/cancel", { parse: (input: unknown) => input === undefined }, {});
    expect(result).toEqual({ ok: true, value: true });
    const del = await client.delete("/v1/runs/r1");
    expect(del).toEqual({ ok: true, value: undefined });
  });

  it("stream returns the raw response with auth headers and never retries", async () => {
    const { client, calls } = setup(() => new Response("data: 1\n\n", { status: 200 }));
    const result = await client.stream("/v1/runs/r1/events", { headers: { "Last-Event-ID": "41" } });
    expect(result.ok).toBe(true);
    expect(calls[0]!.headers.get("Accept")).toBe("text/event-stream");
    expect(calls[0]!.headers.get("Authorization")).toBe(`Bearer ${TOKEN}`);
    expect(calls[0]!.headers.get("Last-Event-ID")).toBe("41");

    const down = setup(() => jsonResponse({}, 503));
    await down.client.stream("/v1/runs/r1/events");
    expect(down.calls).toHaveLength(1);
  });

  it("ends the telemetry span with the status or the error kind", async () => {
    const end = vi.fn();
    const start = vi.fn(() => ({ traceparent: TRACEPARENT, end }));
    const { client } = setup((_c, i) => (i === 0 ? jsonResponse({ id: "1", status: "ok" }) : jsonResponse({}, 404)), {
      telemetry: { startRequest: start },
    });
    await client.get("/v1/runs/r1", RunSchema);
    await client.get("/v1/runs/r2", RunSchema);
    expect(start).toHaveBeenCalledWith({ method: "GET", path: "/v1/runs/r1" });
    expect(end).toHaveBeenNthCalledWith(1, { status: 200 });
    expect(end).toHaveBeenNthCalledWith(2, { status: 404, errorKind: "NotFound" });
  });

  it("never puts the bearer token into an error", async () => {
    const { client } = setup(() => jsonResponse({ code: "forbidden", message: "no access" }, 403));
    const result = await client.get("/v1/runs/r1", RunSchema);
    const error = (result.ok ? undefined : result.error) as ApiError;
    expect(JSON.stringify(error)).not.toContain(TOKEN);
  });
});
