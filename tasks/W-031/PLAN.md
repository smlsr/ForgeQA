---
ticket: W-031
prompt: Implement W-031
branch: warp/W-031-FQA-272
status: pr-open             # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-07T00:40
---
# W-031 — Custom verifier tools: manifest, sandboxed run, evidence, registration

## Goal
`pkg/lib/verifiers` loads a project-authored verifier (`tests/tools/<name>/verifier.json`), runs it inside the sandbox with declared inputs and a network policy, turns its junit or json output into `TestResult`s and evidence, registers it in `qa_custom_verifiers` with `approved=false`, marks results RISK until a human approves it, and tells the learner each time a verifier was used. `skills/custom-verifier` is the skill that teaches the worker to author one.

## Acceptance criteria → tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `TestVerifiers_AC1_sipHeaderDiffRunsInSandbox` | `go test ./pkg/lib/verifiers/... -run AC1` | pass |
| AC-2 | `TestVerifiers_AC2_networkOutsideAllowListIsError` | `go test ./pkg/lib/verifiers/... -run AC2` | pass |
| AC-3 | `TestVerifiers_AC3_unapprovedIsRiskUntilApproved` | `go test ./pkg/lib/verifiers/... -run AC3` | pass |
| AC-4 | `TestVerifiers_AC4_jsonAssertFailureShowsExpectedAndGot` | `go test ./pkg/lib/verifiers/... -run AC4` | pass |
| AC-5 | validation, sandbox run, conversion, approval, network and learner cases | `go test -tags integration ./pkg/lib/verifiers/...` | pass |

## Files (all inside my lock units)
- `pkg/lib/verifiers/` — `manifest.go` (types, Parse, Load, validate, fingerprint), `run.go` (Runner), `convert.go` (junit, json assert), `registry.go` (Registry, MemRegistry), `learn.go` (Learner), `port.go` (`ports.Verifiers` adapter), tests, `testdata/`.
- `skills/custom-verifier/` — `skill.yaml`, `SKILL.md`, `CHANGELOG.md`, `examples/sip-header-diff/` (the fixture tool and its two SIP traces), `templates/`.
- `docs/technical/worker/custom-verifier-tools.md`.
- `tasks/W-031/` — this plan and RESULT.json.

## Steps
- [x] 1. Plan committed.
- [x] 2. Manifest: types, Parse, Load, validation, fingerprint.
- [x] 3. Conversion: junit parser, json path + assert ops.
- [x] 4. Registry, Learner, Runner (network policy, exec, collect, convert, approval gate).
- [x] 5. `ports.Verifiers` adapter.
- [x] 6. Fixture tool, skill folder, tests per AC (host sandbox).
- [x] 7. Docs page.
- [x] 8. Verify: AC commands, `make check` gates, self-review.
- [x] 9. RESULT.json, PR.

## Decisions
- **Own manifest type.** The ticket's manifest (`language`, `entry`, structured `inputs`/`outputs`, `needs`, `assert`) is richer than `common.VerifierManifest` and `schemas/verifier-manifest.json` (`name` + `command` required). `pkg/common` and `schemas/` are outside the lock units, so `verifiers.Manifest` is the authoring format, and `Manifest.Common()` maps it to the registered form (`command` = the interpreter command line, `inputs`/`outputs` = names and paths) which is validated against `verifier-manifest` before it is stored in `qa_custom_verifiers`.
- **Fixture location.** `examples/` is not on `main` and is outside the lock units; the `sip-header-diff` fixture lives in `skills/custom-verifier/examples/sip-header-diff/` and is what the tests and the skill selftest use.
- **Network policy.** `ports.Session` exposes no egress list, so `Runner` asks a `ports.Policy` (`Options.Policy`, or `sandbox.ScopePolicy` over `Options.EgressAllow`, which fails closed when both are empty) about every host in `needs.network` and in `url` inputs before it executes anything. A denial is a `network_denied` error result, never a product fail. A sandbox that denies the connection while the tool runs (docker egress proxy) is mapped to the same reason.
- **RISK is not a `TestStatus`.** `common.TestStatus` has no risk value, so `Result` carries `Outcome` (`pass|fail|error|risk`) and `Reason` next to the `SuiteResult`. S10 reads `Outcome`. The `ports.Verifiers` adapter, which can only return a `SuiteResult`, reports an unapproved verifier as `error` with `unapproved_verifier` in the attempt error, so S10 can never read it as a pass.
- **Approval belongs to a fingerprint.** `Registry.Register` keeps `approved` only while the fingerprint is unchanged; an edited tool is unapproved again. The manifest's own `approved` and `fingerprint` keys are ignored when hashing and never trusted. Before executing, `Run` recomputes the fingerprint from the sandbox workspace and refuses (`fingerprint_mismatch`) when it differs from the loaded one.
- **Config.** `verifiers.requireApproval` defaults to true; `Options.AllowUnapproved` is its inverse so the zero value is safe. No new config key file is edited (ticket lists none).
- **No new Go module.** JUnit XML via `encoding/xml`, JSON path subset in Go (lesson P-017: do not touch `go.mod`).

## Verification
- `go test -count=1 ./pkg/lib/verifiers/... -run AC1` ... `-run AC4`: pass (AC-1 sip-header-diff junit + json diff evidence, AC-2 network_denied with the tool never started, AC-3 RISK until approved then pass, AC-4 `expected 0 got 2`).
- `go test -count=1 -race -tags integration ./pkg/lib/verifiers/...`: ok (89.9 % statement coverage without the tag).
- `go test -count=1 ./pkg/... ./cmd/...`: ok. `make check` (fmt-check, vet, lint, test, forbidden, schemas, policies): exit 0 on Node 22.22.2.
- `go run ./cmd/docs-check`: ok. `git diff --stat origin/main -- go.mod go.sum`: empty.
- gitleaks is not installed on this runner; no credential-shaped strings are in the fixtures.

## Review
Self-review of the full diff: everything is inside the lock units; failures of the verifier or its environment are `error` results, never product fails; RISK is carried next to the suite status; approval is bound to a fingerprint recomputed from the sandbox; tool output is redacted and clipped before it reaches a message or log.

## Blockers
None. `examples/tests/tools/sip-header-diff` does not exist on `main` and is outside the lock units (see Decisions); `qa_custom_verifiers` persistence and the approval endpoint are A-022.
