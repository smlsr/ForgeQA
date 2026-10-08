import {
  SpanKind,
  SpanStatusCode,
  context,
  propagation,
  trace,
  type Span,
} from "@opentelemetry/api";
import { OTLPTraceExporter } from "@opentelemetry/exporter-trace-otlp-http";
import { resourceFromAttributes } from "@opentelemetry/resources";
import {
  BatchSpanProcessor,
  ParentBasedSampler,
  TraceIdRatioBasedSampler,
  WebTracerProvider,
  type SpanProcessor,
} from "@opentelemetry/sdk-trace-web";
import type { ApiErrorKind, HttpTelemetry, HttpTelemetrySpan } from "../http";
import { redact, routeTemplate, sanitizeAttributes, type Attributes } from "./redact";

export type { AttributeValue, Attributes } from "./redact";
export { MAX_ATTRIBUTES, redact, routeTemplate, sanitizeAttributes } from "./redact";

export interface TelemetryInit {
  serviceName: string;
  /** Full OTLP/HTTP traces URL, for example `/otlp/v1/traces`. Without it spans are created but not exported. */
  otlpUrl?: string;
  serviceVersion?: string;
  /** Share of root traces kept, 0 to 1. Default 1. */
  sampleRatio?: number;
  /** Replaces the OTLP exporter. Tests pass an in-memory processor here. */
  spanProcessors?: SpanProcessor[];
}

const TRACER_NAME = "forge-qa-console";

let provider: WebTracerProvider | undefined;

/** Starts the tracer provider. A second call is ignored until `shutdown()`. */
export function init(options: TelemetryInit): void {
  if (provider !== undefined) return;
  const processors =
    options.spanProcessors ??
    (options.otlpUrl !== undefined && options.otlpUrl !== ""
      ? [new BatchSpanProcessor(new OTLPTraceExporter({ url: options.otlpUrl }))]
      : []);
  const next = new WebTracerProvider({
    resource: resourceFromAttributes({
      "service.name": options.serviceName,
      ...(options.serviceVersion !== undefined ? { "service.version": options.serviceVersion } : {}),
    }),
    sampler: new ParentBasedSampler({ root: new TraceIdRatioBasedSampler(options.sampleRatio ?? 1) }),
    spanProcessors: processors,
  });
  next.register();
  provider = next;
}

/** Flushes pending spans and releases the global OpenTelemetry registration. */
export async function shutdown(): Promise<void> {
  const current = provider;
  if (current === undefined) return;
  provider = undefined;
  try {
    await current.forceFlush();
    await current.shutdown();
  } finally {
    trace.disable();
    context.disable();
    propagation.disable();
  }
}

function tracer() {
  return trace.getTracer(TRACER_NAME);
}

function recordFailure(target: Span, thrown: unknown): void {
  const source = thrown instanceof Error ? thrown : new Error(String(thrown));
  const safe = new Error(redact(source.message));
  safe.name = source.name;
  target.recordException(safe);
  target.setStatus({ code: SpanStatusCode.ERROR, message: safe.message });
}

function isPromiseLike(value: unknown): value is PromiseLike<unknown> {
  return typeof value === "object" && value !== null && typeof (value as { then?: unknown }).then === "function";
}

/** Runs `fn` inside an active span. A throw or rejection marks the span as failed and is rethrown. */
export function span<T>(name: string, attributes: Attributes | undefined, fn: () => T): T {
  return tracer().startActiveSpan(name, { attributes: sanitizeAttributes(attributes) }, (active) => {
    try {
      const result = fn();
      if (isPromiseLike(result)) {
        return Promise.resolve(result).then(
          (value) => {
            active.end();
            return value;
          },
          (thrown: unknown) => {
            recordFailure(active, thrown);
            active.end();
            throw thrown;
          },
        ) as T;
      }
      active.end();
      return result;
    } catch (thrown) {
      recordFailure(active, thrown);
      active.end();
      throw thrown;
    }
  });
}

/** Adds an event to the active span, or records a one-off span when none is active. */
export function event(name: string, attributes?: Attributes): void {
  const attrs = sanitizeAttributes(attributes);
  const active = trace.getActiveSpan();
  if (active !== undefined) {
    active.addEvent(name, attrs);
    return;
  }
  tracer().startSpan(name, { attributes: attrs }).end();
}

/** Records an error on the active span, or on a one-off `error` span. Messages are redacted. */
export function error(thrown: unknown, attributes?: Attributes): void {
  const active = trace.getActiveSpan();
  if (active !== undefined) {
    for (const [key, value] of Object.entries(sanitizeAttributes(attributes))) active.setAttribute(key, value);
    recordFailure(active, thrown);
    return;
  }
  const standalone = tracer().startSpan("error", { attributes: sanitizeAttributes(attributes) });
  recordFailure(standalone, thrown);
  standalone.end();
}

/** One span per screen view. Pass the route template (`/qa/runs/$runId`), not the concrete URL. */
export function pageView(route: string, attributes?: Attributes): void {
  tracer()
    .startSpan("page_view", { attributes: sanitizeAttributes({ ...attributes, "http.route": route }) })
    .end();
}

function formatTraceparent(span: Span): string | undefined {
  const { traceId, spanId, traceFlags } = span.spanContext();
  if (/^0+$/.test(traceId) || /^0+$/.test(spanId)) return undefined;
  return `00-${traceId}-${spanId}-${traceFlags.toString(16).padStart(2, "0")}`;
}

/** W3C `traceparent` of the active span, or undefined when there is none. */
export function traceparent(): string | undefined {
  const active = trace.getActiveSpan();
  return active === undefined ? undefined : formatTraceparent(active);
}

/** Adapter for `createHttpClient({ telemetry })`: one client span per request, its context sent as `traceparent`. */
export function httpTelemetry(): HttpTelemetry {
  return {
    startRequest({ method, path }): HttpTelemetrySpan {
      const client = tracer().startSpan("http.client", {
        kind: SpanKind.CLIENT,
        attributes: sanitizeAttributes({ "http.request.method": method, "http.route": routeTemplate(path) }),
      });
      return {
        traceparent: formatTraceparent(client),
        end(outcome: { status?: number; errorKind?: ApiErrorKind }) {
          if (outcome.status !== undefined) client.setAttribute("http.response.status_code", outcome.status);
          if (outcome.errorKind !== undefined && outcome.errorKind !== "Aborted") {
            client.setStatus({ code: SpanStatusCode.ERROR, message: outcome.errorKind });
          }
          client.end();
        },
      };
    },
  };
}
