---
ticket: A-022
prompt: IMPLEMENT A-022
branch: cursor/a-022-datasets-verifiers-api-359b
status: verifying           # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-07T02:40
---
# A-022 — Datasets and custom verifiers API

## Goal
`/v1/datasets` and `/v1/verifiers` routes exist in qa-api over `pkg/lib/datasets` (W-028) and `pkg/lib/verifiers` (W-031): generate/list/get/download/regenerate datasets, register/list/approve/delete custom verifiers.

## Acceptance criteria → tests
| AC | Test name | Command (exactly as in the ticket) | Status |
|---|---|---|---|
| AC-1 | `TestDatasets_AC1_generateIsIdempotentAndStored` | `go test ./cmd/qa-api/... -run Datasets\|Verifiers` | pass |
| AC-2 | `TestDatasets_AC2_unknownGeneratorIs422`, `TestDatasets_AC2_tooManyRowsIs422` | same | pass |
| AC-3 | `TestVerifiers_AC3_registerAndApprove` | same | pass |
| AC-4 | `TestDatasets_AC4_regenerateKeepsOldVersionDownloadable` | same | pass |
| AC-5 | `TestDatasets_AC5_*`, `TestVerifiers_AC5_*` (generate, idempotent, 422, download, regenerate, register, approve, delete guard) | same | pass |

## Files (all inside my lock units or the append-only list)
- `cmd/qa-api/handlers/datasets/` — handlers, manifest reader, stores, tests
- `cmd/qa-api/routes.go` — one `Mount` line (append-only)
- `pkg/lib/auth/routes.go` — one rule per route (append-only)
- `api/openapi/forge-qa-ext.yaml` — my paths (append-only entries)
- `docs/technical/contracts/CONFIG-KEYS.md` — `datasets.maxRows` (my entry)
- `docs/technical/api/datasets-custom-verifiers-api.md` — technical page
- `tasks/A-022/` — plan and result

## Steps
- [x] 1. Datasets handlers: POST/GET list/GET one/download/regenerate — proves AC-1, AC-2, AC-4
- [x] 2. Verifier handlers: register (from SCM), list, approve (+ audit), delete guard — proves AC-3
- [x] 3. Gorm stores (qa_custom_verifiers, qa_datasets listing, run-case usage) with integration tests against Postgres
- [x] 4. Route table, `Mount` line, CONFIG-KEYS
- [x] Docs: technical page `docs/technical/api/datasets-custom-verifiers-api.md`
- [x] Verify: AC command, `make check`, self-review of the full diff
- [x] RESULT.json filled, branch pushed (PR is opened by the cloud-agent harness)

## Decisions
- AC-1 names `examples/.forge/qa/datasets/orders-baseline.json`, which uses the older `entities` shape. W-028's engine takes `tables`/`columns`; the ticket's `what` and the engine win, and tests use `skills/synthetic-data/examples/orders-baseline.json` (same dataset, engine shape). Same conflict W-028 recorded.
- `rows` in the POST body overrides the row count per table name; an unknown table name is a 422.
- Body `name` is the dataset name and overrides `schema.name`.
- The ticket asks for `datasets.maxRows` (default 100000). `pkg/common.DatasetsConfig` is outside the lock units and has no such field, so the handler takes a `MaxRows func(ctx, projectID) int` and defaults to 100000; the key is documented in CONFIG-KEYS.md. Binding it to the project config is a follow-up once `DatasetsConfig` gains the field.
- The ticket's fixture `examples/tests/tools/sip-header-diff/verifier.json` uses the pack's format (`runtime`, `command` array, object inputs, `outputPath`), while W-031's `verifiers.Manifest` uses `language`/`entry`/`outputs`. The API reads either: a manifest with `language`+`entry` goes through `verifiers.Parse` and `Common()`; the pack format is mapped to `common.VerifierManifest` (command joined, inputs by name, outputs = outputPath, timeout minutes rounded up). Both are validated against `schemas/verifier-manifest.json`.
- The verifier folder is fingerprinted with `verifiers.Fingerprint` over the files the connector lists under `tests/tools/<name>/` (recursive, `out/` and `.git` skipped), so the same folder gives the same fingerprint as `verifiers.Load` does from disk.
- Re-registering an unchanged verifier keeps its id and approval; a changed fingerprint resets `approved=false`. Approve may carry the fingerprint the human reviewed; a different one is 409.
- "Referenced by run cases" = a `qa_run_cases` row of the project with `skill_key='custom-verifier'` and `asset_id` = the verifier id. The schema has no better link.
- Approve and delete write an audit row (`verifier.approved`, `verifier.deleted`).
- Branch name follows the cloud-agent rule (`cursor/…-359b`) instead of `feature/A-022-…`.

## Blockers
- `api/openapi/forge-qa-ext.yaml` is not tracked on `main` (it is a bootstrap seed in the working tree) and already declares the `/v1/datasets` and `/v1/verifiers` paths as stubs without schemas. Committing it from this PR would add the whole seed file and collide with every other API ticket, so the request and response shapes are in the technical page instead. `regenerate` and `DELETE /v1/verifiers/{id}` are not in the stub; whoever tracks the file adds them.
- Live wiring: `routeDeps.Datasets` mounts the routes, but `routerOptions` and `newAPIRouter` live in `cmd/qa-api/router.go`, outside this ticket's lock units, and nothing in `main` builds `ports.Deps` yet. `datasets.NewConfig(deps, db, ref)` is the one call the composition root needs; plumbing `routerOptions.Datasets` into `routeDeps` is left to the ticket that wires `buildDeps` into `main`.
- `datasets.maxRows` is not a field of `pkg/common.DatasetsConfig` (outside the lock units); `Config.MaxRows` carries it.

## Re-plans

## Verification
- `go test ./cmd/qa-api/... -run 'Datasets|Verifiers' -count=1`: ok (22 tests, `-race` also ok).
- `go test -tags integration ./cmd/qa-api/handlers/datasets/` against Postgres 16 with `scripts/install-schema.sh` applied: ok (Gorm verifier store, run-case usage, dataset flow with row level security and tenant isolation).
- `make check`: fmt-check, vet, lint (golangci-lint), test (61 packages), forbidden all pass; the last gate `docs-check` passes `go run ./cmd/docs-check` and then needs Docker for the MkDocs build, which this runner lacks.
- `golangci-lint run --build-tags integration ./cmd/qa-api/handlers/...`: clean.

## Review
Adds `cmd/qa-api/handlers/datasets` (nine routes), nine rules in `pkg/lib/auth/routes.go`, one `Mount` block in `cmd/qa-api/routes.go`, the `datasets.maxRows` key and the technical page. Risks: the two accepted verifier manifest shapes (kept deliberately, see Decisions); approval is of the folder registered at the time of the call unless the body names a fingerprint. Follow-ups: plumb `routerOptions.Datasets`, track the ext OpenAPI file, add `maxRows` to `DatasetsConfig`. No lessons: no correction was needed.
