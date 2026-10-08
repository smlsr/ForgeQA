---
ticket: W-006
prompt: Implement W-006
branch: warp/W-006-FQA-285
status: verifying            # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-07T18:00
---
# W-006 — S03 impact analysis and area tagging (symbols, diff, OpenAPI, schema)

## Goal
`pkg/lib/code` indexes a repository (Go through `go/parser`, TS/JS/Python/Java lexically, or through tree-sitter under the `integration` tag), caches the index per commit in the object store, wraps ripgrep and walks the import and call graph to depth 2. `pkg/lib/stages/s03impact` is stage S03: it turns ticket seeds and the diff into an `ImpactSet` (files, symbols, services, API operations with breaking detection, schema entities, config keys, integrations, UI routes, voice surfaces, shared modules) and tags areas from `qa_areas` rules first and `qa-planner` second, adding `area:<slug>` labels. It writes `03-impact.json` and `03-areas.json`.

## Acceptance criteria → tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `TestS03_AC1_goServiceApiChange` | `go test ./pkg/lib/stages/s03impact/... -run AC1` | pass |
| AC-2 | `TestS03_AC2_webAppSharedComponent`, `TestS03_AC2_loggerServiceHasNoRoutesOrVoice` | `go test ./pkg/lib/stages/s03impact/... -run AC2` | pass |
| AC-3 | `TestS03_AC3_areaRulesAndModelProposal` | `go test ./pkg/lib/stages/s03impact/... -run AC3` | pass |
| AC-4 | `TestS03_AC4_phaseBWithoutDiff` | `go test ./pkg/lib/stages/s03impact/... -run AC4` | pass |
| AC-5 | `TestS03_AC5_removedResponsePropertyIsBreaking`, `TestS03_AC5_oasdiffCLI` (integration) | `go test ./pkg/lib/stages/s03impact/... -run AC5`, `go test -tags integration ...` | pass |
| AC-6 | `TestCode_AC6_*`, `TestS03_AC6_*` | `go test ./pkg/lib/code/... ./pkg/lib/stages/s03impact/...` and the same with `-tags integration` | pass |

## Files (all inside my lock units or the append-only list)
- `pkg/lib/code/` — parsers (Go AST, lexical, tree-sitter under `integration`), index and graph, per-commit cache, ripgrep wrapper, remote symbol clients.
- `pkg/lib/stages/s03impact/` — the stage.
- `images/qa-worker/code-tools/` — the tool manifest the worker image installs (oasdiff, rg, grammars) and a check script.
- `docs/technical/worker/s03-impact-analysis-area-tagging.md`, `tasks/W-006/`.
- `go.mod`, `go.sum` — one new direct dependency, `github.com/smacker/go-tree-sitter` (named by the ticket), see Decisions.

## Steps
- [x] 1. Plan.
- [x] 2. `pkg/lib/code`: languages, parsers, index, graph, cache, ripgrep, remote.
- [x] 3. `s03impact`: patch parsing, workspace, seeds, OpenAPI diff, schema, config, integrations, routes, areas, stage.
- [x] 4. Tests per AC, fixtures.
- [x] 5. Docs page.
- [x] 6. Verify, RESULT.json.

## Decisions
- `go.mod` is outside the lock units, but the ticket names `smacker/go-tree-sitter` and AC-6 asks for tree-sitter parsing for five languages. The dependency is a single `require` line; the code that imports it is behind `//go:build integration && cgo`, so the default build and `make check` never compile C. Without the tag a Go AST parser (Go) and a lexical parser (the other four) satisfy the same `Parser` interface.
- `oasdiff` runs as the binary pinned in `versions.yaml` (`qa-worker.tools`). The stage uses it when it is on `PATH` (or `Options.OasdiffBin`), and a built-in differ otherwise, so unit tests and a worker without the binary give the same classification for the cases the ACs name (removed operation, removed response property, removed response code, new required parameter or request property, type change).
- `ImpactSet.APIOperations[].Change` is the P-003 enum `added|changed|removed|breaking`. The ticket says `modified`; `changed` is the schema-valid spelling of the same state, so S03 emits `changed` (open question recorded).
- The output is `common.ImpactOutput` plus `diffAvailable` and `apiBreaking`. `schemas/stage-S03.json` allows additional properties, so P-003's types and schema stay untouched.
- Confidence: path, symbol-prefix and OpenAPI-tag matches are 1.0; a rule that only matched keywords is 0.7; model tags keep the model's number. Below 0.6 a tag goes to `proposed` only.
- Symbol call graph is name-based (a call to `Total` reaches every definition called `Total`). This over-approximates; documented as a limit.
- Model extraction (qa-planner) of seeds runs only when the regex found fewer than 5 seeds and a Models port exists. Area tagging by the model runs only for areas no rule matched.
- Labels are added, never removed (`Tracker.SetLabels(add, nil)`); `RunOptions.DryRun` is not on `common.Run`, so `Options.DryRun` is supplied by the composition root.
- Only Source is required; the worker image already has git, so `GitSource` runs it on the host.
- AC-1 uses a testdata service (fixtures/qa/go-service lacks openapi.yaml, pkg/common and a second caller); AC-2 uses the real fixtures.

## Blockers
<!-- none -->

## Re-plans
<!-- none yet -->

## Verification
- `go test ./pkg/lib/code/... ./pkg/lib/stages/s03impact/...` ok; with `-tags integration` ok (tree-sitter for five languages, whole stage on tree-sitter, oasdiff v from `go install github.com/tufin/oasdiff@v1.10.25` on PATH); `-race` ok.
- Mutation spot checks, each fails at least one test: depth 2 to 1, removed response property no longer breaking, applied threshold 0.6 to 0.3, label write dropped, shared-module match disabled.
- Gates: `golangci-lint run ./...` (also `--build-tags integration`), `make fmt-check vet forbidden`, `go run ./cmd/docs-check` (docs-check: ok), gitleaks on both packages (no leaks), `go test ./pkg/... ./cmd/... ./images/...` all ok. `go mod tidy` leaves go.mod and go.sum unchanged.
- NFR-1: a generated 500-file, about 55k line repository is analysed in 0.16 s cold (default build); the warm path reads one cached object.
- `make check` also runs MkDocs through Docker and the pnpm gates, which this ticket does not touch and this VM does not run.

## Review
- Everything is inside the lock units, plus `go.mod` and `go.sum` for the one dependency the ticket names. No FORGEQA file, no other ticket's folder, no migration, config key or bus event.
- Elegance pass: parsers share one `FileIndex`; both OpenAPI differs share one `APIDiffer` interface and one test table; area rules are data with one evaluation function.
- Known limits (also in the docs page): name-based call graph; the lexical parser misses references through arguments and dynamic dispatch; oasdiff tests skip without the binary; no PR is opened from this session (create_pull_request is not allowlisted), the branch is pushed.
- Follow-ups for the composition root: supply `Options.Areas` from `qa_areas`, `Options.Components`, `Options.EnvURL`, and register the stage in cmd/qa-worker.
