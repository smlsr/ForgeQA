---
ticket: W-009
prompt: Implement W-009
branch: warp/W-009-FQA-286
status: verifying             # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-07T18:20
---
# W-009 — S05 inventory indexer: frameworks, test parsing, incremental cache, flake scores

## Goal
`pkg/lib/inventory` indexes the tests of a repository under test (framework detection, test parsing, annotations, junit history with flake scores, persistence to `qa_inventory_files` / `qa_inventory_ac_map`, per-commit cache with incremental rebuild). `pkg/lib/stages/s05inventory` is the indexing half of stage S05: an `Indexer` over the run's ports and the handler of `com.forgeqa.inventory.requested`.

## Acceptance criteria → tests
| AC | Test names | Command | Status |
|---|---|---|---|
| AC-1 | `TestInventory_AC1_GoServiceEntriesAnnotationsKindsAndRows`, `TestInventory_AC1_AcMapUsesTicketAnnotationOrTheRunsTicketForChangedFiles`, `TestS05Inventory_AC1_*`, `TestInventoryIntegration_AC1_GormStoreUpsertsByPathAndKeepsLinks` | `go test ./pkg/lib/inventory/... ./pkg/lib/stages/s05inventory/... -run AC1` | pass |
| AC-2 | `TestInventory_AC2_WebAppVitestAndPlaywright` | `go test ./pkg/lib/inventory/... -run AC2` | pass |
| AC-3 | `TestInventory_AC3_OnlyChangedFilesAreParsedAndTheNewCommitIsCached`, `TestInventory_AC3_ChangedConfigReparsesItsPackageAndDiffComesFromTheScm`, `TestInventory_AC3_NoCacheMeansFullBuildAndSymbolsFromTheCodeIndex`, `TestInventory_AC3_ParseErrorKeepsTheStoredRowAndLinks`, `TestS05Inventory_AC3_BuildReadsTheScmAndRebuildsFromTheScmDiff` | `go test ./pkg/lib/inventory/... ./pkg/lib/stages/s05inventory/... -run AC3` | pass |
| AC-4 | `TestInventory_AC4_FlakeScoreIsTheFractionOfRunsThatFailedThenPassed`, `..._OnlyTheLast20RunsCount...`, `..._JUnitRetryShapes`, `..._BrokenJUnitFailsTheBuild`, `TestInventoryIntegration_AC4_GormArtifactListerReadsTheLatestJUnitRuns` | `go test ./pkg/lib/inventory/... -run AC4` | pass |
| AC-5 | `TestInventory_AC5_*` (frameworks, kinds, areas, five languages and YAML, annotation forms), `TestInventoryIntegration_AC5_FullIndexOfTheSixFixturesUnder30Seconds` | `go test -tags integration ./pkg/lib/inventory/...` | pass |

## Files (all inside my lock units)
- `pkg/lib/inventory/` — types, source adapters, detection, parsers (go, javascript/typescript, python, java, promptfoo yaml), annotations, classification, junit history and flake scores, stores (mem, gorm), cache, `Builder`; `testdata/mono/`.
- `pkg/lib/stages/s05inventory/indexer.go`, `requested.go` (+ tests).
- `docs/technical/worker/s05-inventory-indexer.md`, `tasks/W-009/`.

## Steps
- [x] 1. Read ticket, W-001 stage contract, ports (Scm, ObjectStore, CodeIndex), models, fixtures
- [x] 2. Types, source adapters, framework detection
- [x] 3. Parsers for Go, JS/TS, Python, Java, promptfoo YAML and annotations (AC-1, AC-2)
- [x] 4. junit history and flake score (AC-4)
- [x] 5. Builder: incremental rebuild, cache, persistence (AC-1, AC-3)
- [x] 6. s05inventory Indexer and bus handler
- [x] 7. Integration tests (Postgres store, six fixtures), technical page
- [x] 8. lint, race, gitleaks, self-review, RESULT.json

## Decisions
- **No tree-sitter.** The ticket says "parse test files with tree-sitter". Every Go tree-sitter binding is a cgo dependency that needs new `go.mod`/`go.sum` lines, and `go.mod` is not in this ticket's lock units or the append-only list. The parsers are pure-Go lexical scanners (string, comment and bracket aware) behind the `inventory.Parser` interface, so a tree-sitter implementation drops in through `Config.Parser` without touching the rest. Recorded as an open question and a blocker.
- **Fixtures are not edited.** `fixtures/qa/*` is outside the locks and has no `test/redis/` folder or Playwright spec, so AC-1 and AC-2 run on `pkg/lib/inventory/testdata/mono/{go-service,web-app}`, which carry exactly the shapes the ACs name. The real six fixtures are indexed in the integration test (AC-5).
- **Bus type.** `com.forgeqa.inventory.requested` is not in `pkg/lib/bus` yet (A-017 adds it, and `pkg/lib/bus/types.go` is shared). The constant lives in `s05inventory.TypeInventoryRequested`; `Register` fails with `bus.ErrUnknownType` until the catalog lists it. Registering in `cmd/qa-worker` is outside the locks.
- **Payload.** `projectId` required; `ref`, `full`, `changedFiles`, `ticketRef` optional (A-017 defines the publisher; these are the keys the indexer reads).
- **Ref is a commit.** The cache key carries `ref`; `Options.ResolveRef` maps a branch to a commit.
- **Flake denominator** is the runs (of the newest 20) in which the test appears, so a test added last week is not diluted by runs that did not have it. A test that fails on every attempt is not flaky.
- **Parse errors keep the row.** A test file that exists but does not parse is skipped, not treated as gone: it stays out of `Removed`, so its `qa_inventory_files` row and AC links survive until the file is fixed or deleted (Bugbot finding on PR 101).
- **Kind of Playwright** is `e2e` with the tag `ui` ("e2e/ui" in AC-2); `kind` stays within the inventory screen's list.
- **ticket_ref** is only inferred for files known to have changed in this ref; a full rebuild with no known change set links nothing from the run's ticket, so a manual rebuild cannot attribute every test to one ticket.
- **AC links are additive.** Rebuilds never delete a link (links added through the API stay); they go away only with the file.
- **No new metric.** The OTel metric catalog is shared and rejects unknown names; the build logs one line instead.

## Verification
- `go test -race -count=1 ./pkg/lib/inventory/... ./pkg/lib/stages/s05inventory/...`: ok (coverage of `pkg/lib/inventory` 83%).
- `go test -tags integration -count=1 ./pkg/lib/inventory/... ./pkg/lib/stages/s05inventory/...` against the compose Postgres: ok. The six fixtures (47 tests, 11 files) index in milliseconds; incremental rebuild parses 1 file.
- `golangci-lint run --build-tags integration` on both packages: clean. `gitleaks detect --no-git` on both: no leaks. `make fmt-check vet forbidden`: clean.
- `go run ./cmd/docs-check`: ok.

## Review
- Inside lock units: `pkg/lib/inventory`, `pkg/lib/stages/s05inventory`, `tasks/W-009`, `docs/technical/worker/s05-inventory-indexer.md`. No shared append-only file touched.
- Fail closed where silence would be wrong: unreadable junit history fails the build; a store or cache write error fails the build before the cache pointer moves.
- Best effort where a miss only costs precision: a file that does not parse, an unavailable code index and a failed diff are logged and degrade (skip, imports only, full build).

## Blockers
- Wiring into `cmd/qa-worker` (subscriber registration, the junit `History`, the area rules) and adding `com.forgeqa.inventory.requested` to `pkg/lib/bus` and `BUS_EVENTS.md` are outside the locks (A-017 and the worker composition root).
- tree-sitter parsers need a `go.mod` change (see Decisions).
