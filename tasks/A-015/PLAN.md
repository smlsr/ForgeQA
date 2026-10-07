---
ticket: A-015
prompt: Implement A-015
branch: cursor/a-015-memory-scout-api-7d8b
status: building
updated: 2026-10-07T02:10
---
# A-015 — Memory and Scout API: entries, confirm/reject, render, import, scout run/apply

## Goal
`cmd/qa-api/handlers/memory` mounts the memory and scout routes of `/v1` over `pkg/lib/memory` (W-024) and a scout run store, with the role rules of the ticket, the `com.forgeqa.scout.requested` bus type, and idempotent proposal apply.

## Acceptance criteria -> tests
| AC | Test | Command | Status |
|---|---|---|---|
| AC-1 | `TestMemory_AC1_ConfirmActivatesAndRendersInOrder` | `go test ./cmd/qa-api/... -run 'Memory\|Scout'` | todo |
| AC-2 | `TestMemory_AC2_ViewerIs403AndQASectionRestricted` | same | todo |
| AC-3 | `TestScout_AC3_StartIs202PendingRowAndEventThenReportListsProposals` | same | todo |
| AC-4 | `TestScout_AC4_ApplyCreatesProposalsAndIsIdempotent` | same | todo |
| AC-5 | `TestMemory_AC5_ImportProposesPerBulletAndWarnsOnUnknownHeadings` | same | todo |
| AC-6 | whole package under `-run 'Memory\|Scout'` with the in-memory engine and fake scout store | same | todo |

## Files (all inside the lock units or the append-only list)
- `cmd/qa-api/handlers/memory/*.go` — handlers, interfaces, in-memory scout store, tests
- `docs/technical/api/memory-scout-api.md`
- `tasks/A-015/`
- Append-only: `cmd/qa-api/routes.go` (one line + deps fields), `pkg/lib/auth/routes.go` (rule lines), `pkg/lib/bus/types.go` + `docs/technical/contracts/BUS_EVENTS.md` (scout.requested), `api/openapi/*.yaml` (my entries)

## Steps
- [ ] 1. Bus type `com.forgeqa.scout.requested` in types.go, BUS_EVENTS.md.
- [ ] 2. Route rules in `pkg/lib/auth/routes.go`.
- [ ] 3. Handler package: entries (list/create/update/delete/confirm), render, import, sync.
- [ ] 4. Scout: start, history, get with proposals + diffVsCurrent, apply (idempotent).
- [ ] 5. Mount in `cmd/qa-api/routes.go`.
- [ ] 6. Tests per AC through the real auth chain.
- [ ] 7. OpenAPI entries, technical page.
- [ ] 8. Verify (`make` pieces), RESULT.json.

## Decisions
See RESULT.json assumptions.

## Blockers
## Re-plans
## Verification
## Review
