---
ticket: P-015
prompt: Implement P-015
branch: warp/P-015-FQA-281
status: verifying          # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-07T18:10
---
# P-015 — Config engine: schemas, DB revisions, precedence merge, rollback, repo sync

## Goal
`pkg/lib/config`: eight kinds (qa, thresholds, environments, areas, template, voice, strategy, memory) with schemas; `Effective` merging defaults, repo file (configSync repo_file|both) and the latest DB revision with per-key source; `Put` (validate, diff, insert revision, publish `config.revised`), `Rollback`, `Sync` pull/push; `Loader` with a 30 s cache invalidated by the event; routes under `/v1/config`.

## Acceptance criteria → tests
| AC | Test | Command | Status |
|---|---|---|---|
| AC-1 | `TestConfig_AC1_NoRevisionsEveryKeyIsTheDocumentedDefault`, `TestConfig_AC1_EveryKindHasDefaultsThatPassItsSchema`, `TestConfigAPI_AC1_GetShowsDefaultsWithSourceDefault` | `go test ./pkg/lib/config ./cmd/qa-api/handlers/config -run AC1` | pass |
| AC-2 | `TestConfig_AC2_PutThresholdsWritesOneRevisionWithTheDiffAndTheActor`, `…PublishesConfigRevisedAndIdenticalBodyWritesNothing`, `…QARevisionStoresTheMergedSnapshotInProjectSettings`, `TestConfigAPI_AC2_…`; Postgres: `TestConfig_AC2_Postgres_…` | `go test ./pkg/lib/config ./cmd/qa-api/handlers/config -run AC2`; `go test -tags integration ./pkg/lib/config -run Postgres` | pass |
| AC-3 | `TestConfig_AC3_InvalidEnumIsAValidationErrorAtTheJSONPointerAndWritesNothing`, `…NonObjectBodyAndUnknownKindAreInvalid`, `TestConfigAPI_AC3_InvalidBodyIs422WithThePointerAndNoRevision`; Postgres: `TestConfig_AC3_Postgres_…` | `go test ./pkg/lib/config ./cmd/qa-api/handlers/config -run AC3` | pass |
| AC-4 | `TestConfig_AC4_StoreWinsOverTheRepoFileAndDriftIsReported`, `…StoreOnlyIgnoresTheRepo…`, `…RepoFilesAreCachedByCommit`, `…InvalidRepoFileIsIgnoredWithAWarning`, `…AnUnreachableRepoDegradesToTheStore` | `go test ./pkg/lib/config -run AC4` | pass |
| AC-5 | `TestConfig_AC5_RollbackWritesANewRevisionEqualToTheTarget`, `…RollbackErrors`, `…RevisionsPageNewestFirstWithACursor`, `TestConfigAPI_AC5_…`; Postgres: `TestConfig_AC5_Postgres_…` | `go test ./pkg/lib/config ./cmd/qa-api/handlers/config -run AC5` | pass |
| AC-6 | `TestConfig_AC6_*`: every example valid + mutated copy refused per kind, merge precedence, arrays, diff, loader cache and invalidation, reader port, sync push and pull, scope guard; `TestRoutes_ConfigMountsOnlyWithAnEngineAndEveryRouteHasARoleRule` | `go test ./pkg/lib/config/... ./cmd/qa-api/...` | pass |

## Files (all inside the lock units or append-only shared files)
- `pkg/lib/config/` (engine, kinds, docs/diff, store, repo, writer, sync, loader, reader, defaults/*.json, tests)
- `cmd/qa-api/handlers/config/` (routes and tests)
- `schemas/config/` (embed.go and six hand-written kind schemas)
- `examples/.forge/qa/` (one valid file per kind, plus MEMORY.md, datasets, voice scenarios copied from the pack)
- `docs/technical/platform/config-engine.md`, `tasks/P-015/`
- Append-only shared: `cmd/qa-api/routes.go` (one mount line, one dep), `cmd/qa-api/routes_config_test.go` (new test), `pkg/lib/auth/routes.go` (six lines)

## Steps
- [x] 1. Read ticket, ports (ConfigReader, Scm, Git), models (qa_config_revisions, qa_projects.settings), schemas, bus catalog, examples
- [x] 2. Kind schemas (`schemas/config`) and built-in defaults
- [x] 3. Merge, sources, diff
- [x] 4. Store (memory, Postgres), engine Put / Rollback / Revisions / Effective
- [x] 5. Repo source, git writer, sync
- [x] 6. Loader and ConfigReader adapter
- [x] 7. Routes, auth route table, router mount
- [x] 8. Tests per AC, Postgres integration tests
- [x] 9. Examples, technical page
- [x] 10. `make fmt-check vet forbidden`, golangci-lint, `go test ./...`, docs-check

## Decisions
- **Revisions are sparse.** A revision's `body` is exactly what the caller sent; reads and validation use `defaults ⊕ body`. This is what lets `PUT /v1/config/thresholds {"coverageChangedPct":85}` pass a schema that requires every thresholds key, and why only that key shows `source=revision:<id>` (AC-2). PUT replaces the previous body, it does not accumulate.
- **Idempotency** compares canonical JSON of the sparse body with the latest revision of the kind; equal means no row, no event, 200 `created=false`. Rollback to the current revision is the same no-op.
- **Diff** is against the previous revision of the kind, or the defaults for the first (so the first thresholds revision shows 80→85). Own 40-line JSON diff instead of `evanphx/json-patch` or `wI2L/jsondiff`: the shape needed is add/remove/replace per key, and `go.mod` is outside the locks.
- **Precedence** defaults < repo < revision, as `docs/technical/contracts/CONFIG-KEYS.md` says. `configSync` is read from defaults plus the latest `qa` revision only (the repo cannot switch itself on). `repo_file` and `both` read the repo identically; drift is reported whenever both layers set a key differently.
- **Drift** only counts keys both layers set. A key only the repo sets takes the repo value (`source=repo`).
- **Repo failure never fails a read.** An unreachable repo, or a file that fails its schema or is not a mapping, is skipped with warning `repo_unavailable` / `repo_file_invalid`. Workers must keep running when the SCM is down.
- **Cache by commit.** `ports.Scm` cannot resolve a ref to a sha, so `Repo.Head` (supplied by the composition root) returns it; without `Head` the snapshot is read every time.
- **Push** needs file writes, which `ports.Scm` lacks (`CreateBranch`, `OpenPR`, comments only). `GitWriter` uses `ports.Git` (clone, branch, add, commit, push) and then `Scm.OpenPR`, and refuses any path outside `.forge/qa/` before resolving a target.
- **Rollback marker.** `qa_config_revisions` has no column for the target and `dataMigration` allows none, so `actor` is stored `<subject>|rollback:<id>` and decoded into `actor` and `rollbackOf`.
- **Settings snapshot** (`qa_projects.settings`) is written for `qa` revisions only (the column is validated against `project-config.json`, which only the qa kind fits), as `defaults ⊕ revision` without the repo layer.
- **Kinds without a Go type** (environments, areas, template, voice, strategy, memory) have hand-written schemas in `schemas/config/` (its own embed package, so `tools/schemagen` drift checks on `schemas/*.json` are unaffected). They are permissive about unknown keys and strict about the keys the pipeline reads.
- **Examples.** The pack's `FORGEQA/examples/.forge/qa/{qa,thresholds,environments,areas}.yaml` use an older shape (for example `acSufficiency.minDimension`) that does not pass the live schemas (`schemas/thresholds.json` requires `acSufficiency.min`). `examples/.forge/qa/` therefore carries rewritten `qa`, `thresholds`, `environments` and `areas` files in the live shape; `template`, `template.full`, `voice`, `MEMORY.md`, `datasets/` and `voice/scenarios/` are copied unchanged (`cmd/qa-api/handlers/voice/seed.go` reads `examples/.forge/qa/voice.yaml`). `memory.yaml` and `strategy.yaml` are new.
- **Project scoping.** All store access runs through `db.WithSystem(projectID)` like `pkg/lib/models`; the project id is the one the Project middleware verified.
- PUT status: 201 when a revision was created, 200 when the body equalled the current one.

## Blockers
- None for the ACs. Composition outside the lock units: `cmd/qa-api/router.go` / `main.go` must build `config.New(Options{Store: DBStore{DB}, Repo: &ScmRepo{Resolve}, Writer: GitWriter{Resolve}, Bus})`, set `routeDeps.Config`, and register `config.Reader{From: LoaderSource{...}}` as `ports.KindConfig`. `cmd/qa-worker/wire.go` registers the same reader with `Loader.Subscribe` on the worker's bus subscriber. Until then the routes are unmounted.
- `Repo.Head` and the `GitTarget` resolver need the project's repository settings (connector rows), which belong to C-001/C-006.

## Open questions
- The ticket names `api/openapi/forge-qa-ext.yaml`, which is not seeded under `api/openapi/`; `forge-qa.yaml` is. As in P-013, request and response shapes are in the technical page and `api/openapi` / `packages/contracts` are untouched, to avoid a drift between the spec and the generated client in this PR. Move them in once the extension file exists.

## Verification
- `go test -race -count=1 -cover ./pkg/lib/config/... ./cmd/qa-api/...` -> ok (config 80.6 %, handler 89.8 %).
- `go test -tags integration -race -count=1 ./pkg/lib/config/` against the compose Postgres (migrations through 005) -> ok: revision row, actor, `qa_projects.settings` snapshot, rollback marker, no row for an invalid body.
- `make fmt-check vet forbidden` green; `golangci-lint run --build-tags integration ./pkg/lib/config/... ./cmd/qa-api/... ./schemas/...` clean; `go test ./...` green; `go run ./cmd/docs-check` ok; `go.mod` and `go.sum` unchanged.
- AC-3 is not vacuous: the test checks the store holds no row and the bus no event after the 422.

## Review
Diff stays in the lock units plus the append-only files named above. Risks: PUT is replace-the-overrides, so a client that sends one key drops the keys of its previous revision (documented in the page; the console should send the whole override document). `GitWriter` is only exercised against the fake Git, never against a real remote. The rollback marker in `actor` is a workaround for a missing column; a later migration can add `rollback_of` and drop the encoding in `DBStore` alone.
