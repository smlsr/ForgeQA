---
ticket: W-025
prompt: Implement W-025
branch: warp/W-025-FQA-269
status: building            # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-07T00:40
---
# W-025 — Scout engine: repository scan to ScoutReport and proposals; nightly propose-only

## Goal
`pkg/lib/scout` reads a repository (through a read-only `fs.FS`) and returns a `Report` (the `scout-report.json` fields plus detail the console needs): languages, frameworks, CI files and their test steps, Makefile targets, run/test commands from README/AGENTS/CONTRIBUTING, Dockerfiles, compose services with capabilities, OpenAPI files, migrations, env example key names, test roots with their frameworks, voice paths, service kinds. From that it proposes memory entries, areas, environments, connectors, skills and test commands, and diffs them against what the project already has (`new` / `unchanged` / `conflict`). An engine persists `qa_scout_runs`, publishes `scout.finished`, and in nightly mode only proposes.

## Acceptance criteria → tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `TestScout_AC1_goServiceReport` | `go test ./pkg/lib/scout/... -run AC1` | todo |
| AC-2 | `TestScout_AC2_loggerServiceHasNoBrowserOrVoiceSkills` | `go test ./pkg/lib/scout/... -run AC2` | todo |
| AC-3 | `TestScout_AC3_unchangedAndConflict` | `go test ./pkg/lib/scout/... -run AC3` | todo |
| AC-4 | `TestScout_AC4_timeBudgetTruncates` | `go test ./pkg/lib/scout/... -run AC4` | todo |
| AC-5 | `TestScout_AC5_sixFixtures`, `TestScout_AC5_nightlyProposeOnly`, `TestScout_AC5_detectionTables` (build tag `integration`) | `go test -tags integration ./pkg/lib/scout/...` | todo |

## Files (all inside my lock units)
- `pkg/lib/scout/` — package, embedded `tables.yaml` (detection tables and skill rules, as data), `testdata/fixtures/<six systems>`.
- `docs/technical/worker/scout-engine.md` — technical page.
- `tasks/W-025/` — this plan and RESULT.json.

## Steps
- [ ] 1. Plan committed.
- [ ] 2. Types, options, tables, bounded walker with time budget.
- [ ] 3. Detectors: manifests, CI, Makefile, docs, docker/compose, OpenAPI, migrations, env, test roots, voice, service kinds.
- [ ] 4. Proposals and diff.
- [ ] 5. Engine: modes, persistence, bus, nightly propose-only; `fs.FS` over `ports.Scm`.
- [ ] 6. Six fixtures and tests per AC.
- [ ] 7. Docs page.
- [ ] 8. Verify: AC commands, gates, self-review. RESULT.json. PR.

## Decisions
- `Scan` takes `fs.FS` repos, so the scanner cannot write by construction. Callers pass `os.DirFS(cache)` or the sandbox read-only mount, or `ScmFS` over `ports.Scm` (ListFiles/GetFile).
- The `Report` embeds `common.ScoutReport` (schema `scout-report.json`, which allows extra properties) and adds `truncated`, `services`, `composeServices`, `testRootDetails`, `ciTestSteps`, `docs`, `signals`, `diff`. The persisted JSON still validates against the schema (tested through `models.ScoutRun.BeforeSave`). `common` and `schemas/` belong to P-003, so I do not widen them.
- Detection tables (framework by dependency, capability by image, test framework by file, voice hints, skill rules) are an embedded YAML file, not code: product lock "skills are data; code never hard-codes gotest or playwright".
- Service kinds: `api`, `consumer` (reads a queue/stream/topic), `worker`, `ui`, `logger`, `voice`. The ticket text lists `api|worker|ui|logger|voice` while AC-1 asks for `api+consumer`; both are valid values here.
- Diff states: memory sections `build_run` and `purpose` hold one value (a different body is `conflict`); other sections are lists (an identical line is `unchanged`, anything else `new`). `Proposals` carries `new` and `conflict` only; `Diff` carries all three with both texts on a conflict.
- `fixtures/qa/*` belongs to P-014 and is not on `main`; this ticket cannot write it (outside the lock). The six systems live in `pkg/lib/scout/testdata/fixtures/` with the names and shapes from `FORGEQA/spec/FIXTURES.md`. Recorded as a blocker note; swapping the root is one constant.
- "Reuse inventory detection": W-009 is not on `main`, so a small test-framework detector lives here behind `detectTestFrameworks`.
- Modes: setup (budget 60 s), on_demand and nightly (10 min). `Full` lifts the file and depth caps; the time budget always applies. Truncated scans return a partial report with `truncated: true`, never an error.
- Nightly: the engine holds a `Proposer` (only `Propose`), so it cannot confirm or apply. Setup and on-demand return the report for people to apply per line.
- Onboarding import via `memory.Import` is not in `ports.Memory`; the report lists `docs` (README, AGENTS.md, CONTRIBUTING, docs/*.md) for that importer.

## Blockers
- `fixtures/qa/*` (P-014) absent on `main`: tests use `testdata/fixtures`.

## Re-plans
<!-- none yet -->

## Verification
<!-- filled before the PR -->

## Review
<!-- filled before the PR -->
