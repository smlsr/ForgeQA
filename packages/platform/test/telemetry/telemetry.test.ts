import { SpanStatusCode } from "@opentelemetry/api";
import { InMemorySpanExporter, SimpleSpanProcessor } from "@opentelemetry/sdk-trace-web";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { createHttpClient } from "../../src/http";
import {
  MAX_ATTRIBUTES,
  error,
  event,
  httpTelemetry,
  init,
  pageView,
  redact,
  routeTemplate,
  sanitizeAttributes,
  shutdown,
  span,
  traceparent,
} from "../../src/telemetry";
import { fakeFetch, jsonResponse } from "../helpers";

let exporter = new InMemorySpanExporter();

beforeEach(() => {
  exporter = new InMemorySpanExporter();
  init({ serviceName: "forge-qa-console", spanProcessors: [new SimpleSpanProcessor(exporter)] });
});
afterEach(async () => {
  await shutdown();
});

const finished = () => exporter.getFinishedSpans();

describe("telemetry", () => {
  it("span runs the callback inside an active span, nests children and ends them", async () => {
    const result = await span("load run", { "http.route": "/qa/runs/:id" }, async () => {
      const inner = span("parse", undefined, () => 42);
      expect(traceparent()).toMatch(/^00-[0-9a-f]{32}-[0-9a-f]{16}-0[01]$/);
      return inner;
    });

    expect(result).toBe(42);
    const [child, parent] = finished();
    expect(parent?.name).toBe("load run");
    expect(child?.name).toBe("parse");
    expect(child?.parentSpanContext?.spanId).toBe(parent?.spanContext().spanId);
    expect(parent?.attributes["http.route"]).toBe("/qa/runs/:id");
    expect(parent?.resource.attributes["service.name"]).toBe("forge-qa-console");
  });

  it("span marks a throw or a rejection as an error, redacts the message, and rethrows", async () => {
    expect(() =>
      span("sync", undefined, () => {
        throw new Error("denied for Bearer abc.def.ghi");
      }),
    ).toThrow("denied");
    await expect(span("async", undefined, () => Promise.reject(new Error("nope for a@b.co")))).rejects.toThrow("nope");

    const [sync, async] = finished();
    expect(sync?.status.code).toBe(SpanStatusCode.ERROR);
    expect(sync?.status.message).toBe("denied for Bearer [redacted]");
    expect(sync?.events[0]?.attributes?.["exception.message"]).toBe("denied for Bearer [redacted]");
    expect(async?.status.message).toBe("nope for [redacted-email]");
  });

  it("event adds to the active span, or becomes a one-off span", () => {
    span("outer", undefined, () => event("cache.hit", { key: "runs" }));
    event("standalone", { n: 1 });

    const [outer, standalone] = finished();
    expect(outer?.events.map((e) => e.name)).toEqual(["cache.hit"]);
    expect(standalone?.name).toBe("standalone");
    expect(standalone?.attributes.n).toBe(1);
  });

  it("error records the exception on the active span or on a one-off error span", () => {
    span("outer", undefined, () => error(new Error("render failed"), { module: "runs" }));
    error("plain string");

    const [outer, standalone] = finished();
    expect(outer?.status.code).toBe(SpanStatusCode.ERROR);
    expect(outer?.attributes.module).toBe("runs");
    expect(outer?.events[0]?.name).toBe("exception");
    expect(standalone?.name).toBe("error");
    expect(standalone?.status.message).toBe("plain string");
  });

  it("pageView emits one page_view span carrying the route template", () => {
    pageView("/qa/runs/$runId", { module: "runs" });
    const [view] = finished();
    expect(view?.name).toBe("page_view");
    expect(view?.attributes["http.route"]).toBe("/qa/runs/$runId");
    expect(view?.attributes.module).toBe("runs");
  });

  it("never records bearer tokens, secrets or email, and keeps at most five attributes", () => {
    span(
      "attrs",
      {
        authorization: "Bearer tok-t1-qa",
        token: "tok-t1-qa",
        user_email: "a@b.co",
        api_key: "k",
        note: "sent Bearer tok-t1-qa to a@b.co",
        a: 1,
        b: 2,
        c: 3,
        d: 4,
        e: 5,
      },
      () => undefined,
    );
    const [recorded] = finished();
    const values = JSON.stringify(recorded?.attributes);
    expect(values).not.toContain("tok-t1-qa");
    expect(values).not.toContain("a@b.co");
    expect(Object.keys(recorded?.attributes ?? {})).toEqual(["note", "a", "b", "c", "d"]);
    expect(Object.keys(sanitizeAttributes({ a: 1, b: 2, c: 3, d: 4, e: 5, f: 6 }))).toHaveLength(MAX_ATTRIBUTES);
    expect(redact("Bearer abc and x@y.zz")).toBe("Bearer [redacted] and [redacted-email]");
  });

  it("routeTemplate replaces id-like segments and drops the query", () => {
    expect(routeTemplate("/v1/runs/r1/steps?limit=5")).toBe("/v1/runs/:id/steps");
    expect(routeTemplate("/v1/projects/p-hos/queue")).toBe("/v1/projects/:id/queue");
    expect(routeTemplate("/v1/dashboard")).toBe("/v1/dashboard");
    expect(routeTemplate("/v1/api-keys")).toBe("/v1/api-keys");
  });

  it("httpTelemetry gives the HTTP client a traceparent that matches the exported client span", async () => {
    const net = fakeFetch(() => jsonResponse({ id: "r1" }));
    const client = createHttpClient({
      fetch: net.fetch,
      baseUrl: "https://qa.test",
      getToken: () => "tok-t1-qa",
      telemetry: httpTelemetry(),
    });

    await span("page load", undefined, () => client.get("/v1/runs/r1", { parse: (v: unknown) => v }));
    await client.get("/v1/runs/missing", { parse: (v: unknown) => v });

    const header = net.calls[0]!.headers.get("traceparent");
    const [clientSpan, pageSpan] = finished();
    expect(header).toBe(`00-${clientSpan!.spanContext().traceId}-${clientSpan!.spanContext().spanId}-0${clientSpan!.spanContext().traceFlags}`);
    expect(clientSpan?.name).toBe("http.client");
    expect(clientSpan?.attributes["http.route"]).toBe("/v1/runs/:id");
    expect(clientSpan?.attributes["http.response.status_code"]).toBe(200);
    expect(clientSpan?.parentSpanContext?.spanId).toBe(pageSpan?.spanContext().spanId);
    expect(JSON.stringify(clientSpan?.attributes)).not.toContain("tok-t1-qa");
  });

  it("marks a failed request span as an error but not an aborted one", async () => {
    const down = fakeFetch(() => jsonResponse({ code: "x", message: "down" }, 500));
    const client = createHttpClient({
      fetch: down.fetch,
      baseUrl: "https://qa.test",
      getToken: () => null,
      telemetry: httpTelemetry(),
    });
    await client.get("/v1/runs/r1", { parse: (v: unknown) => v });
    const aborting = createHttpClient({
      fetch: (() => {
        throw new DOMException("aborted", "AbortError");
      }) as typeof fetch,
      baseUrl: "https://qa.test",
      getToken: () => null,
      telemetry: httpTelemetry(),
    });
    await aborting.get("/v1/runs/r1", { parse: (v: unknown) => v });

    const [failed, aborted] = finished();
    expect(failed?.status.code).toBe(SpanStatusCode.ERROR);
    expect(failed?.attributes["http.response.status_code"]).toBe(500);
    expect(aborted?.status.code).toBe(SpanStatusCode.UNSET);
  });

  it("is a no-op before init and after shutdown", async () => {
    await shutdown();
    exporter = new InMemorySpanExporter();
    expect(span("quiet", undefined, () => 7)).toBe(7);
    event("quiet");
    error(new Error("quiet"));
    pageView("/quiet");
    expect(traceparent()).toBeUndefined();
    expect(httpTelemetry().startRequest({ method: "GET", path: "/v1/x" }).traceparent).toBeUndefined();
    expect(finished()).toHaveLength(0);
  });

  it("init is ignored while a provider is running", () => {
    init({ serviceName: "other" });
    span("still the first provider", undefined, () => undefined);
    expect(finished()[0]?.resource.attributes["service.name"]).toBe("forge-qa-console");
  });
});
