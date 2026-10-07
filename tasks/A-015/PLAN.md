---
ticket: A-015
prompt: Implement A-015
branch: warp/A-015-FQA-316
status: pr-open            # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-07T14:20
---
# A-015 — Memory and Scout API: entries, confirm/reject, render, import, scout run/apply

## Goal
HTTP handlers in `cmd/qa-api/handlers/memory` over `pkg/lib/memory` (W-024) and `pkg/lib/scout` (W-025): memory entries (list, add, edit, retire, confirm/reject), render, import, repo sync, and the scout run lifecycle (request, history, report with per-proposal diff, idempotent apply). Adds the bus type `com.forgeqa.scout.requested` (qa-api to qa-worker).

## Acceptance criteria -> tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `TestMemory_AC1_confirmActivatesAndRenders` | `go test ./cmd/qa-api/... -run 'Memory|Scout'` | pass |
| AC-2 | `TestMemory_AC2_viewerAndRestrictedSectionAre403` | same | pass |
| AC-3 | `TestScout_AC3_requestPublishesAndReportListsProposals` | same | pass |
| AC-4 | `TestScout_AC4_applyIsIdempotent` | same | pass |
| AC-5 | `TestMemory_AC5_importProposesPerBulletAndWarns` | same | pass |
| AC-6 | the whole `-run 'Memory|Scout'` set passes with the fake engines | same | pass |

## Files (all inside my lock units or the append-only shared files)
- `cmd/qa-api/handlers/memory/` — handlers, service adapter over `pkg/lib/memory`, scout run store, tests.
- `cmd/qa-api/routes.go` — one `Mount` line plus two optional `routeDeps` fields (append-only).
- `pkg/lib/auth/routes.go` — my route rules (append-only).
- `pkg/lib/bus/types.go`, `docs/technical/contracts/BUS_EVENTS.md` — `com.forgeqa.scout.requested`.
- `docs/technical/api/memory-scout-api.md` — technical page.
- `tasks/A-015/` — this plan and RESULT.json.

## Steps
- [x] 1. Plan.
- [x] 2. Bus type `scout.requested` (types.go, BUS_EVENTS.md).
- [x] 3. Handler package: entries, confirm/reject, render, import, sync.
- [x] 4. Scout: request, history, report with diff, apply (idempotent).
- [x] 5. Route rules, `Mount` line.
- [x] 6. Tests per AC.
- [x] 7. Docs page.
- [x] 8. Verify (AC command, `go vet`, gofmt, forbidden, race), RESULT.json, PR.

## Decisions
- The handler package depends on narrow interfaces (`Entries`, `ScoutStore`, `Applier`) and ships adapters over `*memory.Engine` + `memory.Store`. Same pattern as `handlers/debug`: `Mount` takes what it needs, and mounts nothing when the dependencies are nil.
- `PUT /v1/memory/entries/{id}` is not on the engine: the adapter reads the entry from the Store, changes body/section, bumps `version`, saves it, and invalidates the engine cache.
- Every entry is looked up by id and then checked against the caller's project; an entry of another project is a 404 with no foreign fields.
- Roles (route table): reads `RolesRead`; add/edit/retire entries qa and every role above (qa is limited to `qaEditableSections` in the handler); confirm, import, sync, apply approver and above; request a scout qa and above.
- `qaEditableSections` defaults to `build_run`, `test_commands`, `known_flakes` (ticket text). It is `Config.QAEditableSections`; `memory.qaEditableSections` is not in `pkg/common.MemoryConfig` (P-003) so the process feeds the list in.
- `qa_scout_runs` has no status column and the ticket says no migration: the run status (`pending`, `finished`), the requested repos and `applied` proposal ids live in the stored `report` JSON (the schema allows extra properties). `ScoutStore` hides that; the in-memory store is used by tests.
- Proposal ids are `sha256(kind|section|body)` first 12 hex chars, stable for an immutable report.
- `diffVsCurrent` comes from the report's own `diff` entries (W-025) matched on kind, section and body; a proposal without an entry is `{state: new}`.
- `POST /v1/memory/import` answers 202 (frozen contract) with the proposals, unchanged count and warnings.
- Non-memory proposals are applied through an `Applier` port (environment, area, test_command, connector, skill). The DB-backed applier is a blocker (see below); tests use an in-memory applier.

## Blockers
- No GORM store for `qa_memory_entries` / `qa_scout_runs` / `qa_environments` / `qa_areas` exists on `main`, and the process composition (`router.go`, `main.go`) does not pass ports to `routeDeps`. Both are outside the A-015 locks. The handlers are complete and tested with the fakes; the DB-backed `memory.Store`, `ScoutStore` and `Applier` plus the `routeDeps` population are the remaining wiring.
- `api/openapi/forge-qa-console.yaml` and `forge-qa-ext.yaml` are not live yet (only the frozen copies are), and the generator reads the frozen paths for `/v1/memory/*` and `/v1/scout/{id}`. `GET /v1/scout` (history) is not in the frozen baseline.

## Re-plans
<!-- none -->

## Verification
- AC-1..AC-6: `go test ./cmd/qa-api/... -run 'Memory|Scout'` pass (16 top-level tests, also with `-race`); log in `/opt/cursor/artifacts/a015-ac-tests.log`. Handler coverage 82.9 percent.
- Whole tree: `go test -race -count=1 ./cmd/... ./pkg/...` pass (`/opt/cursor/artifacts/a015-full-race.log`).
- Gates: `make fmt-check vet forbidden` exit 0; `golangci-lint run ./cmd/qa-api/... ./pkg/lib/auth/... ./pkg/lib/bus/...` clean; `go run ./cmd/docs-check` prints `docs-check: ok`; gitleaks finds no leak in the handler package; `go.mod` and `go.sum` unchanged. `make check` also runs MkDocs through Docker and the pnpm gates, which this ticket does not touch.
- Mutation spot checks (reverted after each): letting every caller write every section fails 3 tests; dropping the applied-ids check in apply fails `TestScout_AC4_applyIsIdempotent`.
- `TestBus_AC3_*` pass with the new `scout.requested` row and constant.

## Review
- Diff read as a staff engineer: new code is in `cmd/qa-api/handlers/memory`; shared files are touched only by my own lines (`routes.go` one `Mount` line and one `routeDeps` field, `auth/routes.go` twelve rules and one role set, `types.go` and `BUS_EVENTS.md` one row).
- Foreign entries and runs are 404 in the adapter and the store; bodies never carry tenant or project (DecodeJSON drops them); nothing logs a body.
- Simplification: no generic CRUD layer; one adapter, one in-memory store, one applier. Not done on purpose: a DB-backed store and applier and the worker consumer (see Blockers).
