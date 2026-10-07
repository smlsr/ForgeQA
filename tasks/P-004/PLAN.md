---
ticket: P-004
prompt: Implement P-004
branch: warp/P-004-FQA-230
status: pr-open             # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-06T19:00
---
# P-004 — pkg/util: zerolog helper, redaction, ULIDs, clock, retry, fs helpers

## Goal
Six leaf packages under `pkg/util/` exist (`log`, `redact`, `ids`, `clock`, `retry`, `fsx`), each documented, tested per AC and at or above 90 % statement coverage, so no later ticket reinvents logging or leaks a token.

## Acceptance criteria → tests
| AC | Test name | Command (exactly as in the ticket) | Status |
|---|---|---|---|
| AC-1 | `TestLog_AC1_RequestFieldsOnEveryLine` | `go test ./pkg/util/log -run AC1` | pass |
| AC-2 | `TestLog_AC2_BearerAndPANAreMasked` | `go test ./pkg/util/log -run AC2` | pass |
| AC-3 | `TestFsx_AC3_SymlinkEscapeIsRejected` | `go test ./pkg/util/fsx -run AC3` | pass |
| AC-4 | `TestRetry_AC4_ExponentialBackoffWithFakeClock` | `go test ./pkg/util/retry -run AC4` | pass |
| AC-5 | `TestIds_AC5_UtilPackagesCoverAtLeast90Percent` | `go test ./pkg/util/... -cover` | pass |
| NFR-1 | `TestRedact_NFR1_String4KiBp95` + `BenchmarkString4KiB` | `go test ./pkg/util/redact -run NFR1` | pass |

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
- [x] 2. `redact` + tests — proves: AC-2 (string part), NFR-1
- [x] 3. `log` + tests — proves: AC-1, AC-2
- [x] 4. `ids`, `clock`, `retry` + tests — proves: AC-4
- [x] 5. `fsx` + tests — proves: AC-3
- [x] 6. AC-5 coverage gate test, doc.go for every package
- [x] Docs: technical page `docs/technical/platform/pkg-util.md`
- [x] Verify: every AC command, `make check`, self-review of the full diff
- [x] RESULT.json filled, PR opened (pull request link is on the Jira issue and in the beam)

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

### Re-plan 1
The first Shuttle died after `redact` and `ids`. Its work was recovered from its scratch copy. `TestIds_MonotonicOverflowReseeds` hung forever: `ulid.Monotonic` rejection-samples its increment from the entropy reader and an all-0xFF reader never terminates. The test now uses a reader that yields one all-ones block and then pseudo-random bytes, which overflows the counter on the second id and terminates.

## Verification
- `go test ./pkg/util/log -run AC1`, `-run AC2`, `./pkg/util/fsx -run AC3`, `./pkg/util/retry -run AC4`: pass (log in the PR run output).
- `go test ./pkg/util/... -cover`: clock 100.0 %, fsx 99.0 %, ids 100.0 %, log 96.6 %, redact 99.2 %, retry 100.0 %.
- NFR-1: `BenchmarkString4KiB` 6.0 µs/op, 0 allocs; `TestRedact_NFR1_String4KiBp95` passes (skipped under `-race`, which slows it 40x).
- `make check`: fmt-check, vet, golangci-lint, test, forbidden, docs-check (page check) pass. The docker-based `mkdocs build` step of `docs-check` needs Docker and could not run on this runner (permission denied on the Docker socket); `cmd/docs-check` itself passes.
- `go test -race ./pkg/util/...` passes.

## Review
Self-review of the full diff: all changes are inside the lock units except `go.mod`/`go.sum` (ticket-mandated `oklog/ulid/v2`). No dead code. Errors are wrapped with context; `WithinAny` fails closed; the log writer redacts every field and falls back to string masking for non-JSON; request access lines drop the query string.
