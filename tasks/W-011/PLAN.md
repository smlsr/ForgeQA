---
ticket: W-011
prompt: Implement W-011
branch: warp/W-011-FQA-251
status: pr-open             # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-06T22:30
---
# W-011 — S05a applicability engine: nothing mandatory, voice strictly opt-in, overrides

## Goal
`pkg/lib/applicability` is a pure library that decides, for each `common.TestKind`, `{applicable, reason, source}` from the impact set, ticket, project config, area tags and repository facts. Precedence: project default, rules, model tie-break (only for kinds a rule marks `maybe`), human overrides. Voice is on only for a voice surface, a voice area label, an area flag, an explicit request the planner confirms, or a human override. W-010 wires it into the end of S05.

## Acceptance criteria → tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `TestApplicability_AC1_loggerTicketLoadsNoBrowserNoSIP` | `go test ./pkg/lib/applicability/... -run AC1` | pass |
| AC-2 | `TestApplicability_AC2_voiceSurfaceTurnsVoiceOn` | `go test ./pkg/lib/applicability/... -run AC2` | pass |
| AC-3 | `TestApplicability_AC3_projectNeverBeatsVoiceSurfaceHumanBeatsProject` | `go test ./pkg/lib/applicability/... -run AC3` | pass |
| AC-4 | `TestApplicability_AC4_realCallRequestConfirmedByPlanner` | `go test ./pkg/lib/applicability/... -run AC4` | pass |
| AC-5 | `TestApplicability_AC5_tableSuite` (>= 25 cases), `TestApplicability_AC5_everyKindHasARule`, `TestApplicability_AC5_portConformance` | `go test ./pkg/lib/applicability/...` | pass |

## Files (all inside my lock units)
- `pkg/lib/applicability/` — `doc.go`, `types.go` (Mode, Source, Decision, Input, RepoFacts, Override, Policy), `rules.go` (one rule per kind), `text.go` (keyword and phrase matching), `engine.go` (precedence, planner, port adapter), `planner.go` (Planner and the `ports.Models` adapter), `output.go` (plan text, `qa_applicability` rows, `05-applicability.json`), tests and `testdata/`.
- `docs/technical/worker/s05a-applicability-engine.md`.
- `tasks/W-011/`.

## Steps
- [x] 1. Plan.
- [x] 2. Types, rules, text matching.
- [x] 3. Engine precedence, planner, port adapter.
- [x] 4. Output helpers (plan text, rows, bundle file).
- [x] 5. Tests per AC plus the 25+ table.
- [x] 6. Technical page.
- [x] 7. Verify (AC commands, `make check` gates), self-review, RESULT.json, PR.

## Decisions
- `source: project_default` (AC-3) is not in `common.DecisionSource` (`rule|model|human`), `schemas/applicability.json` or the DB comment, and `pkg/common` is outside this ticket's locks. The library's own `Source` has four values; `Decision.Common()` and the `ports.Applicability` adapter map `project_default` to `rule` with the reason starting "project default". Widening the shared enum is an open question for the owner of `pkg/common`.
- `ProjectConfig` has no `applicability.<kind>` key. The library takes a `Policy` (kind → `auto|always|never`) in its input; reading it from `qa.yaml` belongs to the config owner. `security.always` is `Policy[security]=always`.
- Facts the impact set does not carry (OpenAPI present, consumer tests, visual baseline, `evals/`, verifier manifests, manual steps, service kind, CLI main packages with flags, HTTP integrations, area voice flag) arrive as `RepoFacts`, filled by W-010 from the code index. The library never touches the filesystem.
- Dependent kinds (`visual`, `a11y`) read the `ui` decision after the project default and before the model and human steps, so a project `ui: never` also keeps the browser away from visual and a11y.
- Only `voice` produces `maybe`: an explicit request in the ticket text ("validate end-to-end with a real call"). The planner confirms it (source `model`, reason quotes the phrase). With no planner, a planner error or a "no" answer, voice stays false with a reason that says why. Every other kind is a plain rule.
- A project default of `always` is honoured for every kind including voice (a project that sets it has opted in); `never` always wins over rules and the planner; only a human override beats `never`.
- Unit and integration are always considered: true unless the project default is `never`.
- `Decide` (the port method) cannot carry policy, repo facts, area tags or overrides, so `Engine` takes an optional `ContextFunc(ctx, run)` that supplies them; with none, the zero values apply.
- Persistence is split: the library builds `qa_applicability` rows and the `05-applicability.json` body, and writes the bundle file through `ports.BundleWriter`. The SQL insert is W-010's wiring (no DB code in a pure library).
- Fixtures for the logger ticket (hos-77) and the voice ticket (hos-42) are Go literals in the tests; `fixtures/data/` is outside this ticket's locks.

## Verification
- `go test -count=1 -race -cover ./pkg/lib/applicability/...`: ok, 95.8% statements, 15 top-level tests, 84 passing tests and subtests (the table holds 66 fixtures, every kind covered).
- Mutation check: making the voice rule answer yes for everything fails AC-1, the table, the port suite and the output test; restored.
- `make fmt-check vet forbidden schemas-check`: ok. `golangci-lint run ./...`: exit 0. `go test` over every package outside `FORGEQA/`: ok. `go run ./cmd/docs-check`: ok. `gitleaks git` over this branch's commits: no leaks.
- `make docs-check` stops at the MkDocs build (no Docker on this runner); `docs-check` itself passes. No UI, so no screenshots.

## Review
- Self-reviewed the diff: only `pkg/lib/applicability/`, the technical page and `tasks/W-011/` changed; no commented-out code; no TODOs; the package logs nothing and imports only `pkg/common`, `pkg/lib/ports` and stdlib.
- Simpler alternative considered for persistence (a DB writer inside the package): rejected, the package stays pure and W-010 owns the insert.

## Blockers
- None.

## Re-plans
<!-- none yet -->
