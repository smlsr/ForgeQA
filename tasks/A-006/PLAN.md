---
ticket: A-006
prompt: IMPLEMENT A-006
branch: warp/A-006-FQA-324
status: building
updated: 2026-10-07T01:55
---
# A-006 — Library API: list, search by AC text, approve/retire, versions, provenance

## Goal
Five /v1/library routes over the W-027 engine (`pkg/lib/library`), scoped to the caller's project, with approve/retire audited and published by the engine.

## Acceptance criteria → tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `TestLibrary_AC1_ListBySkillReturnsTheSeededAsset` | `go test ./cmd/qa-api/... -run Library` | todo |
| AC-2 | `TestLibrary_AC2_OtherTenantIs404AndViewerCannotApprove` | same | todo |
| AC-3 | `TestLibrary_AC3_AcFilterWithoutMatchIsAnEmptyPage` | same | todo |
| AC-4 | `TestLibrary_AC4_SearchRanksByScoreWithMatchedOn` | same | todo |
| AC-5 | `TestLibrary_AC5_*` (filters, pagination, 404, approve, versions, trigram fallback) | same | todo |

## Files
- `cmd/qa-api/handlers/library/` — handlers and tests (lock)
- `docs/technical/api/library-api.md` — technical page (lock)
- `tasks/A-006/` — plan and result (lock)
- `cmd/qa-api/routes.go` — one mount line + one routeDeps field (append-only)
- `pkg/lib/auth/routes.go` — five rule lines (append-only)
- `api/openapi/forge-qa*.yaml` — my entries (append-only)

## Steps
- [x] 1. Plan
- [ ] 2. Handler package: list/detail/search/approve/versions
- [ ] 3. Route table lines, mount, OpenAPI entries
- [ ] 4. Tests per AC through the real auth middleware chain
- [ ] 5. Docs page
- [ ] 6. Verify: AC command, make check, self-review
- [ ] 7. RESULT.json, PR

## Decisions
- Engine has no Get/List, so the handler takes a `library.Store` (read) next to the engine (Search, Approve, Retire, Reinstate, Versions). Source: ticket (handlers over `pkg/lib/library`), engine API.
- List filters in the handler over `Store.List` so each item carries the version number; retired assets are listed only with `status=retired`, as in the engine's Query.
- `ac` filter matches `provenance.acIds` only: no store exposes `qa_inventory_ac_map` and the ticket says never scan inventory here.
- approve body `approval`: approved -> Approve, retired -> Retire (reason required), candidate -> Reinstate (only from retired). Same state is a 200 no-op; approved -> candidate is 409.
- Search `matchedOn` is acText (engine saw overlap or a positive score), area and skill (when given). Engine labels (name, path, content) are not exposed.
- Roles: reads and search `RolesRead`, approve `RolesApprove`.

## Blockers
- No Postgres-backed `library.Store` exists on Main (W-027 shipped `MemStore`), and `router.go` is outside this ticket's locks, so `routerOptions` does not yet carry the library backend. The routes mount when `routeDeps.Library` is set; tests mount it with a MemStore-backed engine behind the real auth chain.

## Re-plans

## Verification

## Review
