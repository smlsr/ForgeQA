---
ticket: W-025
prompt: Implement W-025
branch: warp/W-025-FQA-269
status: pr-open             # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-07T01:10
---
# W-025 — Scout engine: repository scan to ScoutReport and proposals; nightly propose-only

## Goal
`pkg/lib/scout` reads a repository (through a read-only `fs.FS`) and returns a `Report` (the `scout-report.json` fields plus detail the console needs): languages, frameworks, CI files and their test steps, Makefile targets, run/test commands from README/AGENTS/CONTRIBUTING, Dockerfiles, compose services with capabilities, OpenAPI files, migrations, env example key names, test roots with their frameworks, voice paths, service kinds. From that it proposes memory entries, areas, environments, connectors, skills and test commands, and diffs them against what the project already has (`new` / `unchanged` / `conflict`). An engine persists `qa_scout_runs`, publishes `scout.finished`, and in nightly mode only proposes.

## Acceptance criteria → tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `TestScout_AC1_goServiceReport` | `go test ./pkg/lib/scout/... -run AC1` | pass |
| AC-2 | `TestScout_AC2_loggerServiceHasNoBrowserOrVoiceSkills` | `go test ./pkg/lib/scout/... -run AC2` | pass |
| AC-3 | `TestScout_AC3_unchangedAndConflict` | `go test ./pkg/lib/scout/... -run AC3` | pass |
| AC-4 | `TestScout_AC4_timeBudgetTruncates` | `go test ./pkg/lib/scout/... -run AC4` | pass |
| AC-5 | `TestScout_AC5_sixFixtures`, `TestScout_AC5_nightlyProposeOnly`, `TestScout_AC5_detectionTables`, `TestScout_AC5_diffStates`, `TestScout_AC5_timeBudgetCases`, `TestScout_AC5_dbStoreWritesAValidatedRun` (build tag `integration`) | `go test -tags integration ./pkg/lib/scout/...` | pass |

## Files (all inside my lock units)
- `pkg/lib/scout/` — package, embedded `tables.yaml` (detection tables and skill rules, as data), `testdata/fixtures/<six systems>`.
- `docs/technical/worker/scout-engine.md` — technical page.
- `tasks/W-025/` — this plan and RESULT.json.

## Steps
- [x] 1. Plan committed.
- [x] 2. Types, options, tables, bounded walker with time budget.
- [x] 3. Detectors: manifests, CI, Makefile, docs, docker/compose, OpenAPI, migrations, env, test roots, voice, service kinds.
- [x] 4. Proposals and diff.
- [x] 5. Engine: modes, persistence, bus, nightly propose-only; `fs.FS` over `ports.Scm`.
- [x] 6. Six fixtures and tests per AC.
- [x] 7. Docs page.
- [x] 8. Verify: AC commands, gates, self-review. RESULT.json. PR.

## Decisions
- `Scan` takes `fs.FS` repos, so the scanner cannot write by construction. Callers pass `os.DirFS(cache)` or the sandbox read-only mount, or `ScmFS` over `ports.Scm` (ListFiles/GetFile).
- The `Report` embeds `common.ScoutReport` (schema `scout-report.json`, which allows extra properties) and adds `truncated`, `services`, `composeServices`, `testRootDetails`, `ciTestSteps`, `docs`, `signals`, `diff`. The persisted JSON still validates against the schema (tested through `models.ScoutRun.BeforeSave`). `common` and `schemas/` belong to P-003, so I do not widen them.
- Detection tables (framework by dependency, capability by image, test framework by file, voice hints, skill rules) are an embedded YAML file, not code: product lock "skills are data; code never hard-codes gotest or playwright".
- Service kinds: `api`, `consumer` (reads a queue/stream/topic), `worker`, `ui`, `logger`, `voice`. The ticket text lists `api|worker|ui|logger|voice` while AC-1 asks for `api+consumer`; both are valid values here.
- Diff states: memory sections `build_run` and `purpose` hold one value (a different body is `conflict`); other sections are lists (an identical line is `unchanged`, anything else `new`). `Proposals` carries `new` and `conflict` only; `Diff` carries all three with both texts on a conflict.
- `fixtures/qa/*` belongs to P-014 and is not on `main`; this ticket cannot write it (outside the lock). The six systems live in `pkg/lib/scout/testdata/fixtures/` with the names and shapes from `FORGEQA/spec/FIXTURES.md`. Recorded as a blocker note; swapping the root is one helper (`fixtureRepo`).
- "Reuse inventory detection": W-009 is not on `main`, so a small test-framework detector lives here in `structure.go` (`rootFrameworks`).
- Modes: setup (budget 60 s), on_demand and nightly (10 min). `Full` lifts the file and depth caps; the time budget always applies. Truncated scans return a partial report with `truncated: true`, never an error.
- Nightly: the engine holds a `Proposer` (only `Propose`), so it cannot confirm or apply. Setup and on-demand return the report for people to apply per line.
- Onboarding import (`memory.Engine.Import` and `Onboard`, W-024) is not part of `ports.Memory` and is not called from here; the report lists `docs` (README, AGENTS.md, CONTRIBUTING, docs/*.md) for the caller to hand to it.

## Blockers
- `fixtures/qa/*` (P-014) is absent on `main` and outside this ticket's locks: tests use `pkg/lib/scout/testdata/fixtures`. When P-014 lands, point `fixtureRepo` in `helpers_test.go` at `fixtures/qa/<name>`; the expectations in `integration_test.go` follow `FIXTURES.md`.
- The bus event for on-demand requests (`scout.requested`) is not in `BUS_EVENTS.md`; A-015 owns its publisher, so this ticket does not add it. `Engine.Run` is what its handler calls.

## Re-plans
<!-- none yet -->

## Verification
- AC-1..AC-4: `go test ./pkg/lib/scout/... -run AC1` (and AC2, AC3, AC4) pass; log in `/opt/cursor/artifacts/w025-ac-tests.log`.
- AC-5: `go test -tags integration ./pkg/lib/scout/...` pass, also with `-race`, against the six fixtures, the detection tables, every diff state, nightly propose-only (only `Propose` is called on the memory port), five time-budget cases and a `qa_scout_runs` insert (scratch database with `scripts/install-schema.sh`, `DATABASE_URL` set).
- Coverage: 89.7 percent without the tag, 92 percent with it.
- Gates: `make fmt-check lint forbidden` exit 0; `go test -race -count=1 ./pkg/... ./cmd/...` pass; `go run ./cmd/docs-check` prints `docs-check: ok`; gitleaks finds no leak in `pkg/lib/scout`. `git diff origin/main -- go.mod go.sum` is empty. `make check` also runs MkDocs through Docker and the pnpm gates, neither of which this ticket touches or this VM has (Node 22.14).
- Mutation spot checks (revert after each): removing the conflict state, the truncation flag, the ignored-directory rule, the nightly-only gate on proposing, the consumer-needs-a-broker rule, the logger-only-from-directories rule each fails at least one test (the last two after `TestScout_ServiceKindEvidence` was added).
- Behaviour on a real tree: a setup-mode scan of this repository lists 1714 files in about 35 ms and is not truncated.

## Review
- Diff read as a staff engineer: everything is in `pkg/lib/scout`, `docs/technical/worker/scout-engine.md`, `tasks/W-025`, and one lesson file. No commented-out code, no TODO, no logging of values, no new module.
- Simplification made: skills, frameworks and capabilities moved out of Go into `tables.yaml`; kinds come from one `apply` helper. Not done on purpose: a tree-sitter or inventory-grade test parser (W-009 owns it), applying proposals (A-015).
- Known limits: detection is by file and dependency names, not by parsing source; a depth or file limit marks the report truncated (documented in the page's failure modes).
