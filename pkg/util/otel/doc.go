// Package otel is the only way FORGE-QA code creates spans and metrics.
//
// Telemetry leaves the process as OTLP over gRPC to the collector, which owns
// the Datadog exporter and its API key; no Datadog SDK is ever imported. The
// package enforces the rules of FORGEQA/spec/OTEL.md in code so they hold for
// every ticket: at most three spans per request or stage (WithBudget,
// StartSpan), at most five span attributes taken from a fixed allow-list with
// values passed through redact, per-module gating (OTEL_TRACE_MODULES), a
// metric registry that rejects unknown names and labels (Counter, Histogram,
// Gauge), and a Chi server-span middleware that labels spans with the route
// template, never the raw path.
package otel
