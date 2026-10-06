---
ticket: P-004
prompt: Implement P-004
branch: warp/P-004-FQA-230
status: building            # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-06T18:30
---
# P-004 — pkg/util: zerolog helper, redaction, ULIDs, clock, retry, fs helpers

## Goal
Six leaf packages under `pkg/util/` exist (`log`, `redact`, `ids`, `clock`, `retry`, `fsx`), each documented, tested per AC and at or above 90 % statement coverage, so no later ticket reinvents logging or leaks a token.

## Acceptance criteria → tests
| AC | Test name | Command (exactly as in the ticket) | Status |
|---|---|---|---|
| AC-1 | `TestLog_AC1_RequestFieldsOnEveryLine` | `go test ./pkg/util/log -run AC1` | todo |
| AC-2 | `TestLog_AC2_BearerAndPANAreMasked` | `go test ./pkg/util/log -run AC2` | todo |
| AC-3 | `TestFsx_AC3_SymlinkEscapeIsRejected` | `go test ./pkg/util/fsx -run AC3` | todo |
| AC-4 | `TestRetry_AC4_ExponentialBackoffWithFakeClock` | `go test ./pkg/util/retry -run AC4` | todo |
| AC-5 | `TestIds_AC5_UtilPackagesCoverAtLeast90Percent` | `go test ./pkg/util/... -cover` | todo |
| NFR-1 | `TestRedact_NFR1_String4KiBp95` + `BenchmarkString4KiB` | `go test ./pkg/util/redact -run NFR1` | todo |

## Files (all inside my lock units)
- `pkg/util/redact/` — `String`, `Map`, `JSON`, `Any`, `Field`, `RegisterSecret`, `SetPII`, `Test_NoLeak`
- `pkg/util/log/` — `New`, `FromCtx`, `WithCtx`, `WithReq`, `NewRedactingWriter`, `RequestLogger`
- `pkg/util/ids/` — `New`, `NewPrefixed`, `Validate`, `ValidatePrefixed`
- `pkg/util/clock/` — `Clock`, `Real`, `Fake`
- `pkg/util/retry/` — `Do`, `Config`, `AfterError`, `ParseRetryAfter`
- `pkg/util/fsx/` — `RealPath`, `WithinAny`, `CopyTree`, `Sha256File`, `AtomicWrite`
- `docs/technical/platform/pkg-util.md`, `tasks/P-004/`
- `go.mod`, `go.sum` — dependency `github.com/oklog/ulid/v2` only (see Decisions)

## Steps
- [x] 1. Plan committed
- [ ] 2. `redact` + tests — proves: AC-2 (string part), NFR-1
- [ ] 3. `log` + tests — proves: AC-1, AC-2
- [ ] 4. `ids`, `clock`, `retry` + tests — proves: AC-4
- [ ] 5. `fsx` + tests — proves: AC-3
- [ ] 6. AC-5 coverage gate test, doc.go for every package
- [ ] Docs: technical page `docs/technical/platform/pkg-util.md`
- [ ] Verify: every AC command, `make check`, self-review of the full diff
- [ ] RESULT.json filled, PR opened

## Decisions
- zerolog hooks cannot rewrite fields or the message, so the "Hook that runs every field value through redaction" is a redacting `io.Writer` wrapped around the sink in `log.New`. It decodes each JSON line, applies `redact.Field` to every top-level field in order, and rewrites it. Non-JSON input falls back to `redact.String`. Source: zerolog API; simplest design that cannot be bypassed.
- `New(service, module string, opts ...Option)`: variadic options (`WithOutput`, `WithLevel`) keep the ticket signature callable as written and let tests capture a buffer.
- `retry.RetryIf` is a field of `retry.Config`, not a package-level function, because revive's stutter check rejects `retry.RetryIf`.
- Fake clock `Sleep` records the duration and advances time itself (never blocks) so retry tests are deterministic.
- `redact` secret registration ignores values shorter than 4 bytes (they would mask ordinary words). Bearer token ends at whitespace, quote or backslash so JSON text stays valid.
- Sensitive map keys: the name or any suffix of it (`access_token`, `clientSecret`) for `authorization|password|secret|token|api_key|apikey`; `value` matches exactly only.
- `go.mod` and `go.sum` are outside the lock list, but the ticket mandates `oklog/ulid`; only that one `require` is added (ticket > lock list, recorded in RESULT.json assumptions).
- AC-5 is a test that shells out to `go test -cover ./pkg/util/...` (guarded against recursion by an env var) so the claim is enforced by `make test`.

## Blockers
none

## Re-plans

## Verification

## Review
