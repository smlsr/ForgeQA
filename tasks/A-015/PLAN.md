---
ticket: A-015
prompt: Implement A-015
branch: cursor/a-015-memory-scout-api-7d8b
status: pr-open
updated: 2026-10-07T02:10
---
# A-015 — Memory and Scout API: entries, confirm/reject, render, import, scout run/apply

## Goal
`cmd/qa-api/handlers/memory` mounts the memory and scout routes of `/v1` over `pkg/lib/memory` (W-024) and a scout run store, with the role rules of the ticket, the `com.forgeqa.scout.requested` bus type, and idempotent proposal apply.

## Acceptance criteria -> tests
| AC | Test | Command | Status |
|---|---|---|---|
| AC-1 | `TestMemory_AC1_ConfirmActivatesAndRendersInOrder` | `go test ./cmd/qa-api/... -run 'Memory\|Scout'` | pass |
| AC-2 | `TestMemory_AC2_ViewerIs403AndQASectionRestricted` | same | pass |
| AC-3 | `TestScout_AC3_StartIs202PendingRowAndEventThenReportListsProposals` | same | pass |
| AC-4 | `TestScout_AC4_ApplyCreatesProposalsAndIsIdempotent` | same | pass |
| AC-5 | `TestMemory_AC5_ImportProposesPerBulletAndWarnsOnUnknownHeadings` | same | pass |
| AC-6 | whole package under `-run 'Memory\|Scout'` with the in-memory engine and fake scout store | same | pass |

## Files (all inside the lock units or the append-only list)
- `cmd/qa-api/handlers/memory/*.go` — handlers, interfaces, in-memory scout store, tests
- `docs/technical/api/memory-scout-api.md`
- `tasks/A-015/`
- Append-only: `cmd/qa-api/routes.go` (one line + deps fields), `pkg/lib/auth/routes.go` (rule lines), `pkg/lib/bus/types.go` + `docs/technical/contracts/BUS_EVENTS.md` (scout.requested), `api/openapi/*.yaml` (my entries)

## Steps
- [x] 1. Bus type `com.forgeqa.scout.requested` in types.go, BUS_EVENTS.md.
- [x] 2. Route rules in `pkg/lib/auth/routes.go`.
- [x] 3. Handler package: entries (list/create/update/delete/confirm), render, import, sync.
- [x] 4. Scout: start, history, get with proposals + diffVsCurrent, apply (idempotent).
- [x] 5. Mount in `cmd/qa-api/routes.go`.
- [x] 6. Tests per AC through the real auth chain.
- [x] 7. OpenAPI entries, technical page.
- [x] 8. Verify (`make` pieces), RESULT.json.

## Decisions
- Ticket vs live code: `RolesRun` has no approver, so the entry/import/scout-start rules use a wider list (RESULT.json assumptions).
- No status column on `qa_scout_runs`: pending/failed/done are derived from the report document.
- OpenAPI responses stay opaque where typing them breaks the console (lesson `api--A-015--typed-openapi-responses-break-console-mocks`).
- Full list in RESULT.json assumptions.

## Blockers
- No GORM memory store, scout store or applier, and `routeDeps.Memory` is not wired in `router.go`/`main.go` (outside the lock units).
- Worker side of `scout.requested` belongs to W-001/W-025.
## Re-plans
## Verification
- `go test ./cmd/qa-api/... -run 'Memory|Scout' -race -count=1`: ok. `go test ./...`: ok. `golangci-lint run ./...`, `make fmt-check vet forbidden`, `go run ./cmd/docs-check`: clean.
- `pnpm gen` in `packages/contracts` then `pnpm turbo run lint typecheck test` on Node 22.22.2: green except `@forge-qa/ui` Playwright tests (no browser binary on this runner).
## Review
Self-review: only lock units plus the append-only shared files; every id from the path is checked against the verified project (404 otherwise); bodies never logged; a failed apply keeps its progress. Follow-ups: GORM stores, wiring, worker consumer, console typing of responses. Lessons: two files in `tasks/lessons/`.
