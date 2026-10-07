---
ticket: W-006
prompt: Implement W-006
branch: warp/W-006-FQA-285
status: building            # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-07T18:00
---
# W-006 — S03 impact analysis and area tagging (symbols, diff, OpenAPI, schema)

## Goal
`pkg/lib/code` indexes a repository (Go through `go/parser`, TS/JS/Python/Java lexically, or through tree-sitter under the `integration` tag), caches the index per commit in the object store, wraps ripgrep and walks the import and call graph to depth 2. `pkg/lib/stages/s03impact` is stage S03: it turns ticket seeds and the diff into an `ImpactSet` (files, symbols, services, API operations with breaking detection, schema entities, config keys, integrations, UI routes, voice surfaces, shared modules) and tags areas from `qa_areas` rules first and `qa-planner` second, adding `area:<slug>` labels. It writes `03-impact.json` and `03-areas.json`.

## Acceptance criteria → tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `TestS03_AC1_goServiceApiChange` | `go test ./pkg/lib/stages/s03impact/... -run AC1` | todo |
| AC-2 | `TestS03_AC2_webAppSharedComponent`, `TestS03_AC2_loggerServiceHasNoRoutesOrVoice` | `go test ./pkg/lib/stages/s03impact/... -run AC2` | todo |
| AC-3 | `TestS03_AC3_areaRulesAndModelProposal` | `go test ./pkg/lib/stages/s03impact/... -run AC3` | todo |
| AC-4 | `TestS03_AC4_phaseBWithoutDiff` | `go test ./pkg/lib/stages/s03impact/... -run AC4` | todo |
| AC-5 | `TestS03_AC5_removedResponsePropertyIsBreaking`, `TestS03_AC5_oasdiffCLI` (integration) | `go test ./pkg/lib/stages/s03impact/... -run AC5`, `go test -tags integration ...` | todo |
| AC-6 | `TestCode_AC6_*`, `TestS03_AC6_*` | `go test ./pkg/lib/code/... ./pkg/lib/stages/s03impact/...` and the same with `-tags integration` | todo |

## Files (all inside my lock units or the append-only list)
- `pkg/lib/code/` — parsers (Go AST, lexical, tree-sitter under `integration`), index and graph, per-commit cache, ripgrep wrapper, remote symbol clients.
- `pkg/lib/stages/s03impact/` — the stage.
- `images/qa-worker/code-tools/` — the tool manifest the worker image installs (oasdiff, rg, grammars) and a check script.
- `docs/technical/worker/s03-impact-analysis-area-tagging.md`, `tasks/W-006/`.
- `go.mod`, `go.sum` — one new direct dependency, `github.com/smacker/go-tree-sitter` (named by the ticket), see Decisions.

## Steps
- [x] 1. Plan.
- [ ] 2. `pkg/lib/code`: languages, parsers, index, graph, cache, ripgrep, remote.
- [ ] 3. `s03impact`: patch parsing, workspace, seeds, OpenAPI diff, schema, config, integrations, routes, areas, stage.
- [ ] 4. Tests per AC, fixtures.
- [ ] 5. Docs page.
- [ ] 6. Verify, RESULT.json.

## Decisions
- `go.mod` is outside the lock units, but the ticket names `smacker/go-tree-sitter` and AC-6 asks for tree-sitter parsing for five languages. The dependency is a single `require` line; the code that imports it is behind `//go:build integration && cgo`, so the default build and `make check` never compile C. Without the tag a Go AST parser (Go) and a lexical parser (the other four) satisfy the same `Parser` interface.
- `oasdiff` runs as the binary pinned in `versions.yaml` (`qa-worker.tools`). The stage uses it when it is on `PATH` (or `Options.OasdiffBin`), and a built-in differ otherwise, so unit tests and a worker without the binary give the same classification for the cases the ACs name (removed operation, removed response property, removed response code, new required parameter or request property, type change).
- `ImpactSet.APIOperations[].Change` is the P-003 enum `added|changed|removed|breaking`. The ticket says `modified`; `changed` is the schema-valid spelling of the same state, so S03 emits `changed` (open question recorded).
- The output is `common.ImpactOutput` plus `diffAvailable` and `apiBreaking`. `schemas/stage-S03.json` allows additional properties, so P-003's types and schema stay untouched.
- Confidence: path, symbol-prefix and OpenAPI-tag matches are 1.0; a rule that only matched keywords is 0.7; model tags keep the model's number. Below 0.6 a tag goes to `proposed` only.
- Symbol call graph is name-based (a call to `Total` reaches every definition called `Total`). This over-approximates; documented as a limit.
- Model extraction (qa-planner) of seeds runs only when the regex found fewer than 5 seeds and a Models port exists. Area tagging by the model runs only for areas no rule matched.
- Labels are added, never removed (`Tracker.SetLabels(add, nil)`); a dry run (`RunOptions.DryRun` is not on `common.Run`) is out of reach here, so `Options.DryRun` is supplied by the composition root.

## Blockers
<!-- none -->

## Re-plans
<!-- none yet -->

## Verification
<!-- filled at the end -->

## Review
<!-- filled before the PR -->
