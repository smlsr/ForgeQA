---
ticket: A-022
prompt: Implement A-022
branch: warp/A-022-FQA-328
status: building            # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-07T14:00
---
# A-022 — Datasets and custom verifiers API

## Goal
`/v1/datasets` and `/v1/verifiers` routes over `pkg/lib/datasets` and `pkg/lib/verifiers`, mounted from `cmd/qa-api/handlers/datasets`, with role rules in `auth.Routes`.

## Acceptance criteria -> tests
| AC | Test name | Command (exactly as in the ticket) | Status |
|---|---|---|---|
| AC-1 | `TestDatasets_AC1_PostTwiceIsIdempotentAndStoredUnderThePrefix` | `go test ./cmd/qa-api/... -run 'Datasets\|Verifiers'` | todo |
| AC-2 | `TestDatasets_AC2_UnknownGeneratorAndTooManyRowsAre422` | same | todo |
| AC-3 | `TestVerifiers_AC3_RegisterReadsTheFixtureAndApproveAudits` | same | todo |
| AC-4 | `TestDatasets_AC4_RegenerateWithANewSeedAddsVersion2AndKeepsVersion1` | same | todo |
| AC-5 | the whole `-run 'Datasets\|Verifiers'` selection (generate, idempotent, 422, download, regenerate, register, approve, delete guard) | same | todo |

## Files (all inside my lock units or the append-only list)
- `cmd/qa-api/handlers/datasets/` — handlers, catalog and verifier stores (memory + GORM), tests
- `cmd/qa-api/routes.go` — one line mounting the handlers, one `routeDeps` field (append-only)
- `pkg/lib/auth/routes.go` — role rules of the new routes (append-only)
- `api/openapi/forge-qa-ext.yaml` — the new paths (append-only)
- `docs/technical/contracts/CONFIG-KEYS.md` — `datasets.maxRows` (append-only)
- `docs/technical/api/datasets-custom-verifiers-api.md`, `tasks/A-022/`

## Steps
- [x] 1. Read ticket, ports, `pkg/lib/datasets`, `pkg/lib/verifiers`, auth middleware
- [ ] 2. Dataset handlers + catalog with a project-wide page query
- [ ] 3. Verifier handlers, lenient manifest reader, store, delete guard
- [ ] 4. Routes line, role table, OpenAPI, config key
- [ ] 5. Tests for AC-1..AC-5
- [ ] Docs: technical page
- [ ] Verify: AC command, `make check` pieces, self-review
- [ ] RESULT.json filled, PR opened

## Decisions
- **Schema shape.** `schema` is the `pkg/lib/datasets` Schema (tables, columns, relations). The `entities` descriptor of `examples/.forge/qa/datasets/orders-baseline.json` needs OpenAPI `schemaRef` resolution that is not part of this ticket; tests use the equivalent table schema.
- **`rows`** overrides the row count of the named tables; an unknown table is a 422. `seed` defaults to 0.
- **`datasets.maxRows`** (default 100000) is checked per table before validation, so a larger request answers `too_many_rows` and not the engine's 1,000,000 cap. `common.DatasetsConfig` has no such field and `pkg/common` is outside the locks, so the limit is a `Deps.MaxRows` value; the key is documented in CONFIG-KEYS.md.
- **Manifest.** The fixture `verifier.json` (`runtime`, `command` array, object inputs, `outputPath`, `timeoutMs`) is not the strict `pkg/lib/verifiers` shape. The API reads both shapes into `common.VerifierManifest` and validates that against `schemas/verifier-manifest.json`; the fingerprint is `verifiers.Fingerprint` over the folder read through the SCM port, so it matches what the runner computes.
- **Delete guard.** A verifier is referenced when a run case of the project has `skill_key = custom-verifier` and `asset_id` equal to the verifier id or name.
- **Process wiring.** Nothing builds `ports.Deps` in `main.go` yet, so like the debug route the handlers stay unmounted until a composition ticket fills `routeDeps.Datasets`.

## Blockers
- `routerOptions`/`main.go` do not carry the datasets dependencies (object store, SCM, database); `router.go` and `main.go` are outside the locks.

## Verification

## Review
