---
ticket: P-016
prompt: Implement P-016
branch: warp/P-016-FQA-246
status: building            # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-06T22:20
---
# P-016 — Policy engine: embedded OPA, qa.rego write-scope and tool rules, fail-closed

## Goal
`pkg/lib/policy` evaluates every sandbox write, exec, network and delete against `policies/qa.rego` with embedded OPA, denies by default, and denies with reason `policy_error` when evaluation fails.

## Acceptance criteria → tests
| AC | Test name | Command (exactly as in the ticket) | Status |
|---|---|---|---|
| AC-1 | `TestPolicy_AC1_WriteInsideScopeIsAllowed` | `go test ./pkg/lib/policy/... -run AC1` | todo |
| AC-2 | `TestPolicy_AC2_WriteOutsideScopeOrViaSymlinkIsDenied` | `go test ./pkg/lib/policy/... -run AC2` | todo |
| AC-3 | `TestPolicy_AC3_BrokenRegoFailsClosedAndLogs` | `go test ./pkg/lib/policy/... -run AC3` | todo |
| AC-4 | `TestPolicy_AC4_ExecRules` | `go test ./pkg/lib/policy/... -run AC4` | todo |
| AC-5 | `TestPolicy_AC5_RegoSuiteAndWrapper` + `opa test policies/ -v` | `opa test policies/ -v` and `go test ./pkg/lib/policy/...` | todo |
| NFR-1 | `TestPolicy_NFR1_EvaluateP95UnderOneMillisecond` | `go test ./pkg/lib/policy/... -run NFR1` | todo |

## Files (all inside my lock units, plus the exceptions in Decisions)
- `policies/qa.rego`, `policies/data.json`, `policies/qa_test.rego`, `policies/README.md`, `policies/embed.go` — the rules, base lists, 25+ rego cases, overlay format, Go embed
- `pkg/lib/policy/` — `Engine` (ports.Policy), `Overlay`, `Middleware`, tests
- `docs/technical/platform/policy-engine.md`, `tasks/P-016/`
- `go.mod`, `go.sum` — `github.com/open-policy-agent/opa` (mandated by the ticket)
- `mk/policy.mk` — adds `opa test policies/` to `make check` (the documented extension point of the Makefile)
- `scripts/forbidden.sh` — ignore `// indirect` lines in go.mod (OPA pulls in gorilla/mux transitively)

## Steps
- [ ] 1. `policies/qa.rego` + `data.json` + `qa_test.rego` — proves: AC-5 rego cases
- [ ] 2. `pkg/lib/policy` Engine, overlay, fail-closed — proves: AC-1..AC-4
- [ ] 3. Middleware hooks
- [ ] 4. `mk/policy.mk`, forbidden.sh tweak
- [ ] Docs: `docs/technical/platform/policy-engine.md`, `policies/README.md`
- [ ] Verify: every AC command, `make check`, self-review of the full diff
- [ ] RESULT.json filled, PR opened

## Decisions
- Package `forge.qa` is kept from `examples/qa.rego` so the file can be appended to F-181; the input shape is the ticket's.
- The Go side merges project overlay and the run's skill grants into `input.scope` per evaluation, so one prepared query serves every run and rego stays data-driven.
- Reasons are stable codes (`outside_write_scope`, `git_push_forbidden`, ...) followed by detail reasons such as `realpath: src/x.go`.
- Caller realpaths are absolute (fsx.RealPath); the engine relativises them against `WithRoot`. Paths outside the root never match a scope glob.

## Blockers
none

## Re-plans

## Verification

## Review
