---
title: pkg/util
ticket: P-004
audience: technical
related: [P-001, P-010, P-011]
updated: 2026-10-06
---
# pkg/util

Six leaf Go packages that every other FORGE-QA package builds on: logging (`log`), masking of secrets and personal data (`redact`), identifiers (`ids`), time (`clock`), retry with backoff (`retry`) and safe file-system helpers (`fsx`). They import nothing from the rest of the repository except each other, so any ticket can use them without creating a cycle. Using them is not optional: the preamble forbids `fmt.Print` and a raw zerolog logger, and requires that Bearer tokens, secrets, card numbers and prompt bodies never reach a log, trace, bus event or rendered report.

## How it works

```mermaid
flowchart LR
  subgraph util [pkg/util]
    log --> redact
    log --> ids
    retry --> clock
  end
  handler[HTTP handler or stage] --> log
  vault[vault P-011] -->|RegisterSecret| redact
  bus[bus publisher P-010] --> redact
  http[HTTP client] --> retry
  tests[tests] --> clock
  workspace[workspace and artifact export] --> fsx
```

**Logging.** `log.New(service, module)` returns a `zerolog.Logger` that writes JSON to stdout at the level in `LOG_LEVEL`. `log.WithCtx` stores it in a `context.Context`, `log.WithReq` adds `req_id`, `tenant_id`, `project_id`, `run_id` and `stage` (empty values are left out, and a field is never written twice), and `log.FromCtx` reads it back. Code logs through `FromCtx(ctx)` and never builds its own logger.

```mermaid
sequenceDiagram
  participant C as client
  participant M as log.RequestLogger
  participant H as handler
  participant W as redacting writer
  participant O as stdout
  C->>M: GET /v1/things (X-Request-ID optional)
  M->>M: req_id = header or new ULID
  M->>H: ctx with logger(service, module, req_id)
  H->>H: WithReq(ctx, "", tenant, project, "", "")
  H->>W: Info().Str("authorization", "Bearer ...").Msg(...)
  W->>W: decode line, redact each field in order
  W->>O: {"level":"info",...,"authorization":"Bearer ***"}
  M->>W: access line (method, path, status, bytes, duration_ms)
```

**Redaction sits in the sink.** zerolog hooks can add fields but cannot rewrite the message or existing values, so `log.New` wraps its output in `log.NewRedactingWriter`. The writer decodes each JSON line, keeps the field order, and runs every top-level value through `redact.Any`. A sensitive key (`authorization`, `password`, `secret`, `token`, `api_key`, also as a suffix such as `access_token`, and exactly `value`) is replaced by `***`; an `authorization` value keeps its scheme, so `Bearer eyJ...` becomes `Bearer ***`. A call site cannot bypass this, which is why the ticket's `Hook` is a writer.

**`redact.String`** masks, in this order: registered secrets, Bearer tokens, JWT-like strings (`eyJ...` with three segments), Luhn-valid card numbers of 13 to 19 digits (shown as asterisks plus the last four digits, also when grouped by spaces or dashes) and, when `REDACT_PII` is true, email addresses. It scans bytes by hand instead of running regular expressions and returns the input untouched, without allocating, when nothing matches; a 4 KiB line takes under 10 µs. `Map`, `Any` and `JSON` apply the same rules to nested data. Every mask is idempotent.

**`ids`.** `New` returns a monotonic ULID (`oklog/ulid/v2`), `NewPrefixed("run")` returns `run_<ULID>`, and `Validate` and `ValidatePrefixed` accept only the canonical upper-case form.

**`clock`.** `Clock` has `Now` and a context-aware `Sleep`. `Real` is the wall clock. `Fake` never blocks: `Sleep` records the duration (read it with `Sleeps`) and moves the fake time forward; `Advance` and `Set` move it by hand.

**`retry`.** `retry.Do(ctx, cfg, fn)` calls `fn` up to `MaxAttempts` times. After failed attempt *n* it sleeps `BaseDelay × Multiplier^(n-1)`, capped at `MaxDelay`, then reduced by jitter to a random value in `[d × (1 - Jitter), d]`. Because the lower bound of one attempt is never above the upper bound of the next, waits never shrink. `cfg.RetryIf` filters errors; context errors are never retried. `retry.AfterError(err, d)` marks an error as carrying a server `Retry-After`; `Do` then waits at least `d` (capped at `MaxRetryAfter`). `retry.ParseRetryAfter` reads the header as seconds or an HTTP date.

**`fsx`.** `WithinAny(path, allowlist)` resolves symlinks on the path and on every allowlist entry before comparing, so a link inside `tests/` that points to `src/main.go` is outside `tests/**`. Any resolution error answers `false`. `RealPath` resolves the deepest existing ancestor, so it also works for files that are about to be created. `CopyTree` refuses symlinks and a destination inside the source. `Sha256File` returns lower-case hex. `AtomicWrite` writes a temporary file in the same directory, syncs, sets the mode and renames it into place.

## Interfaces

| Kind | Name | Notes |
|---|---|---|
| Go | `log.New(service, module string, opts ...Option) zerolog.Logger` | Options: `WithOutput(io.Writer)`, `WithLevel(zerolog.Level)`. |
| Go | `log.WithCtx`, `log.WithReq`, `log.FromCtx`, `log.ReqFields` | `WithReq(ctx, reqID, tenantID, projectID, runID, stage)`. |
| Go | `log.RequestLogger(l) func(http.Handler) http.Handler` | Chi-compatible; reads and echoes `X-Request-ID`; one access line per request. |
| Go | `log.NewRedactingWriter(w io.Writer) io.Writer` | The sink wrapper used by `log.New`. |
| Go | `redact.String`, `Map`, `Any`, `JSON`, `Field`, `SensitiveKey` | `Mask` is `***`. |
| Go | `redact.RegisterSecret(value)`, `ResetSecrets()`, `SetPII(bool)` | The vault registers every decrypted value. Values shorter than 4 bytes are ignored. |
| Go | `redact.Test_NoLeak(t, out, secrets...)` | Shared assertion for other tickets' leak tests; `out` is a string, `[]byte` or `*bytes.Buffer`. |
| Go | `ids.New`, `NewPrefixed`, `Validate`, `ValidatePrefixed` | `ErrPrefix` for a wrong prefix. |
| Go | `clock.Clock`, `clock.Real`, `clock.NewFake`, `Fake.Advance/Set/Sleeps` | |
| Go | `retry.Do`, `retry.Config`, `retry.AfterError`, `retry.ParseRetryAfter` | Defaults: 3 attempts, 100 ms base, 30 s cap, ×2, jitter 0.5. |
| Go | `fsx.RealPath`, `WithinAny`, `CopyTree`, `Sha256File`, `AtomicWrite` | `WithinAny` entries: a path, `dir/**`, or a glob without `**`. |

## Data

No tables and no wire formats. Log lines are JSON objects. The fields below appear on request-scoped lines:

| Field | Source | Present |
|---|---|---|
| `service`, `module` | `log.New` | always |
| `level`, `time`, `message` | zerolog | always |
| `req_id` | `RequestLogger` or `WithReq` | inside a request |
| `tenant_id`, `project_id` | `WithReq` | when known |
| `run_id`, `stage` | `WithReq` | inside a pipeline run; omitted when empty |

Application logs are kept 30 days.

## Configuration

| Key | Default | Scope | Secret |
|---|---|---|---|
| `LOG_LEVEL` | `info` | every process using `log.New` (`trace`, `debug`, `info`, `warn`, `error`, `fatal`, `panic`; anything else falls back to `info`) | no |
| `REDACT_PII` | `true` | `redact.String` (email masking) | no |

## Failure modes

| What fails | What the system does | What the operator sees |
|---|---|---|
| A log line is not JSON | The writer passes it through `redact.String` and writes it | A plain-text line, still masked |
| The sink returns an error | `Write` returns the error unchanged; zerolog reports it on stderr | Missing log lines and a stderr message |
| `LOG_LEVEL` is invalid | Falls back to `info` | Debug lines absent |
| A short secret (under 4 bytes) is registered | Ignored, to avoid masking ordinary words | Secret still appears if logged; use longer secrets |
| `fsx` cannot resolve a path (loop, permission) | `WithinAny` answers `false` | The caller's "outside allowlist" error |
| The ULID counter overflows in one millisecond | The generator reseeds and continues | Nothing |
| The system entropy source fails | `ids.New` panics | Process crash with an `ids: entropy source failed` message |
| `retry.Do` runs out of attempts | Returns `retry: gave up after N attempts: <last error>` | The wrapped error; `errors.Is` still sees the cause |

## Observability

The access line from `RequestLogger` is the only event these packages emit: `message=request` with `method`, `path` (the query string is never logged), `status`, `bytes` and `duration_ms`, at `info` (`error` for 5xx). There are no metrics or spans here; `redact.String` is meant to be applied by the OTel attribute setter in the ticket that adds tracing.

## Run and test locally

```bash
go test ./pkg/util/... -cover      # every package must report at least 90 %
go test ./pkg/util/log -run AC1    # one acceptance criterion
go test ./pkg/util/redact -run NFR1 -bench String4KiB
make check
```

Leak test in another package:

```go
var buf bytes.Buffer
l := log.New("my-svc", "my-mod", log.WithOutput(&buf))
l.Info().Str("token", secret).Msg("...")
redact.Test_NoLeak(t, &buf, secret)
```
