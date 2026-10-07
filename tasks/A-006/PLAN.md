---
ticket: A-006
prompt: Implement A-006
branch: warp/A-006-FQA-324
status: pr-open             # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-07T14:05
---
# A-006 — Library API: list, search by AC text, approve/retire, versions, provenance

## Goal
HTTP handlers over `pkg/lib/library` (W-027): `GET /v1/library`, `GET /v1/library/{id}`, `POST /v1/library/search`, `POST /v1/library/{id}/approve`, `GET /v1/library/{id}/versions`. Project scoped, role checked, cross-project 404, audited decisions, `asset.approved` on the bus.

## Acceptance criteria → tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `TestLibrary_AC1_listSeededAssetBySkill` (+ filters, retired hidden, pagination, get, versions) | `go test ./cmd/qa-api/... -run Library` | pass |
| AC-2 | `TestLibrary_AC2_anotherTenantGets404`, `TestLibrary_AC2_aViewerCannotApprove` (+ other project, project required) | `go test ./cmd/qa-api/... -run Library` | pass |
| AC-3 | `TestLibrary_AC3_anAcFilterWithNoMatchIsAnEmptyPage` (+ filter keeps matches) | `go test ./cmd/qa-api/... -run Library` | pass |
| AC-4 | `TestLibrary_AC4_searchRanksByScoreWithTheMockEmbedder` (+ area/skill matchedOn, trigram fallback, body validation, body project ignored) | `go test ./cmd/qa-api/... -run Library` | pass |
| AC-5 | `TestLibrary_AC5_*`: approve audits and publishes, retire/reinstate, bad body, no-op, admin roles, route rules, mount | `go test ./cmd/qa-api/... -run Library` | pass |

## Files
- `cmd/qa-api/handlers/library/` — `library.go`, `types.go`, `helpers_test.go`, `library_test.go` (lock).
- `docs/technical/api/library-api.md`, `tasks/A-006/` (lock).
- Shared append-only lines allowed by `.cursor/rules/forge-qa/10-forge-qa-core.mdc`: `cmd/qa-api/routes.go` (`routeDeps.Library` + one `Mount` line), `pkg/lib/auth/routes.go` (five route rules). Without the rules every call is refused with 403.

## Steps
- [x] 1. Plan.
- [x] 2. Handlers, types, cursor, error mapping.
- [x] 3. Route rules and mount line.
- [x] 4. Tests per AC.
- [x] 5. Docs page.
- [x] 6. Verify.

## Decisions
- **Engine and Store are interfaces in the handler package** (`Engine`, `Store`); `*library.Library` and `library.Store` satisfy them. Mount does nothing unless both are set, so a process without a library does not expose the routes.
- **No router.go / DB store in this ticket.** `routeDeps.Library` is the seam; `cmd/qa-api/router.go` and a database `library.Store` are outside the locks (W-027 left the DB store to the worker wiring).
- **OpenAPI not edited.** The five operations already exist in the frozen spec pack (`FORGEQA/spec/openapi`) and `packages/contracts` is generated from it; editing `api/openapi` would drift `packages/contracts` (outside the locks). The responses add fields (`provenance`, `stats`, `latestVersion`, `score`, `matchedOn`, `method`) to the stubbed shapes.
- **`ac` filter reads `provenance.acIds` only.** The `Store` interface has no access to `qa_inventory_ac_map`; AC-3 says "no map or provenance match" yields empty, which holds.
- **`matchedOn` = request inputs satisfied** (`acText`, `area`, `skill`), mapped from the score and the filters, because the engine's own `MatchedOn` names asset parts (name, path, content). `method` is added so a caller sees embedding vs trigram.
- **Default list hides retired** (engine behaviour); `status=retired` lists them.
- **List order** approved first, then path and name (engine order without ACText); cursor is an opaque offset.
- **Decision on a stored change whose event failed**: 200 with stored state, error logged (`library_asset_event_publish_failed`); the audit row and the stored state are the source of truth.
- **Invalid `approval`** is 422, not a decode error, so the message names the allowed values.

## Blockers
- DB-backed `library.Store` and the wiring of `routeDeps.Library` in `router.go`/`main` belong to a later ticket; until then the routes are mounted only where a process supplies the engine.

## Re-plans
<!-- none -->

## Verification
- `go test -count=1 -race -cover ./cmd/qa-api/...`: ok (handlers/library coverage 90.3 percent).
- `make fmt-check vet forbidden`, golangci-lint, `go run ./cmd/docs-check`: see RESULT.json commands.
- Behaviour diff vs `origin/main`: new routes only; `/v1/library` was not served before.

## Review
Self-review: inside lock units plus the two permitted append-only route files; errors mapped to the shared codes, no content or tokens logged, cross-project and cross-tenant answers are the same 404.
