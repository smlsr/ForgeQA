---
ticket: W-011
prompt: Implement W-011
branch: warp/W-011-FQA-251
status: building            # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-06T22:30
---
# W-011 — S05a applicability engine: nothing mandatory, voice strictly opt-in, overrides

## Goal
`pkg/lib/applicability` is a pure library that decides, for each `common.TestKind`, `{applicable, reason, source}` from the impact set, ticket, project config, area tags and repository facts. Precedence: project default, rules, model tie-break (only for kinds a rule marks `maybe`), human overrides. Voice is on only for a voice surface, a voice area label, an area flag, an explicit request the planner confirms, or a human override. W-010 wires it into the end of S05.

## Acceptance criteria → tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `TestApplicability_AC1_loggerTicketLoadsNoBrowserNoSIP` | `go test ./pkg/lib/applicability/... -run AC1` | pending |
| AC-2 | `TestApplicability_AC2_voiceSurfaceTurnsVoiceOn` | `go test ./pkg/lib/applicability/... -run AC2` | pending |
| AC-3 | `TestApplicability_AC3_projectNeverBeatsVoiceSurfaceHumanBeatsProject` | `go test ./pkg/lib/applicability/... -run AC3` | pending |
| AC-4 | `TestApplicability_AC4_realCallRequestConfirmedByPlanner` | `go test ./pkg/lib/applicability/... -run AC4` | pending |
| AC-5 | `TestApplicability_AC5_tableSuite` (>= 25 cases), `TestApplicability_AC5_everyKindHasARule`, `TestApplicability_AC5_portConformance` | `go test ./pkg/lib/applicability/...` | pending |

## Files (all inside my lock units)
- `pkg/lib/applicability/` — `doc.go`, `types.go` (Mode, Source, Decision, Input, RepoFacts, Override, Policy), `rules.go` (one rule per kind), `text.go` (keyword and phrase matching), `engine.go` (precedence, planner, port adapter), `planner.go` (Planner and the `ports.Models` adapter), `output.go` (plan text, `qa_applicability` rows, `05-applicability.json`), tests and `testdata/`.
- `docs/technical/worker/s05a-applicability-engine.md`.
- `tasks/W-011/`.

## Steps
- [x] 1. Plan.
- [ ] 2. Types, rules, text matching.
- [ ] 3. Engine precedence, planner, port adapter.
- [ ] 4. Output helpers (plan text, rows, bundle file).
- [ ] 5. Tests per AC plus the 25+ table.
- [ ] 6. Technical page.
- [ ] 7. Verify (AC commands, `make check` gates), self-review, RESULT.json, PR.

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

## Blockers
- None.

## Re-plans
<!-- none yet -->
