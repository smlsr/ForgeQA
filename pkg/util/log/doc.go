// Package log is the only way FORGE-QA code obtains a logger. It wraps
// rs/zerolog so that every line carries service and module, every request
// scoped line carries req_id, tenant_id, project_id (and run_id and stage when
// known), and nothing secret leaves the process.
//
// New builds a logger that writes JSON to stdout at the level named by the
// LOG_LEVEL environment variable (default info). WithCtx stores a logger in a
// context, WithReq adds the request fields to it and FromCtx reads it back, so
// handlers and pipeline stages log with FromCtx(ctx) and never construct
// loggers of their own. RequestLogger is the Chi-compatible middleware that
// sets req_id and writes one access line per request.
//
// Redaction happens in the sink. zerolog hooks can add fields but cannot
// rewrite the message or existing values, so New wraps its output in
// NewRedactingWriter, which decodes each line and runs every field through
// package redact (Bearer tokens, JWTs, card numbers, registered secrets, PII,
// and any value under a key such as authorization, password or token). A call
// site cannot bypass it. Printing to stdout and using an unwrapped zerolog
// logger are forbidden by the preamble.
package log
