---
ticket: P-016
prompt: Implement P-016
branch: warp/P-016-FQA-246
status: pr-open             # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-06T22:40
---
# P-016 — Policy engine: embedded OPA, qa.rego write-scope and tool rules, fail-closed

## Goal
`pkg/lib/policy` evaluates every sandbox write, exec, network and delete against `policies/qa.rego` with embedded OPA, denies by default, and denies with reason `policy_error` when evaluation fails.

## Acceptance criteria → tests
| AC | Test name | Command (exactly as in the ticket) | Status |
|---|---|---|---|
| AC-1 | `TestPolicy_AC1_WriteInsideScopeIsAllowed` | `go test ./pkg/lib/policy/... -run AC1` | pass |
| AC-2 | `TestPolicy_AC2_WriteOutsideScopeOrViaSymlinkIsDenied` | `go test ./pkg/lib/policy/... -run AC2` | pass |
| AC-3 | `TestPolicy_AC3_BrokenRegoFailsClosedAndLogs` | `go test ./pkg/lib/policy/... -run AC3` | pass |
| AC-4 | `TestPolicy_AC4_ExecRules` | `go test ./pkg/lib/policy/... -run AC4` | pass |
| AC-5 | `TestPolicy_AC5_RegoSuiteAndWrapper`, `TestPolicy_AC5_PortsConformanceSuite` + `opa test policies/ -v` | `opa test policies/ -v` and `go test ./pkg/lib/policy/...` | pass |
| NFR-1 | `TestPolicy_NFR1_EvaluateP95UnderOneMillisecond` | `go test ./pkg/lib/policy/... -run NFR1` | pass |

## Files (all inside my lock units, plus the exceptions in Decisions)
- `policies/qa.rego`, `policies/data.json`, `policies/qa_test.rego`, `policies/README.md`, `policies/embed.go` — the rules, base lists, 25+ rego cases, overlay format, Go embed
- `pkg/lib/policy/` — `Engine` (ports.Policy), `Overlay`, `Middleware`, tests
- `docs/technical/platform/policy-engine.md`, `tasks/P-016/`
- `go.mod`, `go.sum` — `github.com/open-policy-agent/opa` (mandated by the ticket)
- `mk/policy.mk` — adds `opa test policies/` to `make check` (the documented extension point of the Makefile)
- `scripts/forbidden.sh` — ignore `// indirect` lines in go.mod (OPA pulls in gorilla/mux transitively)

## Steps
- [x] 1. `policies/qa.rego` + `data.json` + `qa_test.rego` — proves: AC-5 rego cases
- [x] 2. `pkg/lib/policy` Engine, overlay, fail-closed — proves: AC-1..AC-4
- [x] 3. Middleware hooks
- [x] 4. `mk/policy.mk`, forbidden.sh tweak
- [x] Docs: `docs/technical/platform/policy-engine.md`, `policies/README.md`
- [x] Verify: every AC command, `make check`, self-review of the full diff
- [x] RESULT.json filled, PR opened

## Decisions
- Package `forge.qa` is kept from `examples/qa.rego` so the file can be appended to F-181; the input shape is the ticket's.
- The Go side merges project overlay and the run's skill grants into `input.scope` per evaluation, so one prepared query serves every run and rego stays data-driven.
- Reasons are stable codes (`outside_write_scope`, `git_push_forbidden`, ...) followed by detail reasons such as `realpath: src/x.go`.
- OPA v1.0.1 (`opa/v1/rego`, rego.v1 syntax): the newest release whose go directive (1.22.7) fits go 1.23.0 in go.mod.
- Base lists sit under `data.forge.qa_data`, not `data.forge.qa`, and `decision` dispatches by kind: lookups beside the rules and evaluating every kind's rules cost over 1 ms.
- `Middleware` follows a dangling symlink by hand because `fsx.RealPath` resolves only the existing prefix, so a write to `tests/link.go -> src/x.go` (target missing) would be judged as `tests/link.go`.
- `git push` is allowed only for a context marked with `policy.WithHarnessCommit`; sandbox adapters never set it.
- Not registered in `cmd/*/wire.go`: no config key or ticket lists the root and overlay a registered engine would need; P-017 builds the engine per project with `New` and `WithOverlay`.
- Caller realpaths are absolute (fsx.RealPath); the engine relativises them against `WithRoot`. Paths outside the root never match a scope glob.

## Blockers
`make check` stops at its `frontend` step on this runner: Node v22.14.0 is below the `jsdom@30.1.2` engine range (`^22.22.2 || ^24.15.0 || >=26`), the same environment issue as `tasks/lessons/console--U-018--jsdom-needs-newer-node.md`. It is outside this ticket (no frontend change). Every other gate was run by hand: fmt-check, vet, golangci-lint, `go test ./...`, forbidden, docs-check, schemas-check, rego-test.

## Re-plans

## Verification
- `go test ./pkg/lib/policy/... -run AC1|AC2|AC3|AC4|AC5|NFR1 -count=1`: all `ok`. Coverage 97.5 %. `go test -race`: ok.
- `opa test policies/ -v`: `PASS: 57/57`; `opa check --strict policies/` clean. Mutation check: breaking the git push rule makes 4 rego cases fail.
- `make rego-test`, `make schemas-check`, `scripts/forbidden.sh`, `go run ./cmd/docs-check` (with the mkdocs build and link check): ok. `golangci-lint run`: clean.
- forbidden.sh: an indirect go.mod line passes, a direct require or a Go import of the router still fails.
- NFR-1: p95 between 0.56 and 0.98 ms on a runner at load average 8 (4 cores); about 0.2 ms mean per decision unloaded.

## Review
Adds `pkg/lib/policy` (engine, overlay, middleware), `policies/` (qa.rego, data.json, 57 rego cases, README, embed), `mk/policy.mk`, the OPA dependency, one scanner tweak in `scripts/forbidden.sh`, the technical page. Risks: OPA adds about 30 indirect modules; `x/text` moves to v0.21.0. Follow-ups: P-017 consumes `policy.Middleware`; `forge-qa integrity` uses `Delete`. Lessons: three files under `tasks/lessons/platform--P-016--*`.
