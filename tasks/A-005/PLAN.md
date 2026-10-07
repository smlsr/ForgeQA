---
ticket: A-005
prompt: IMPLEMENT A-005
branch: warp/A-005-FQA-314
status: verifying            # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-07T14:10
---
# A-005 — Skills API: catalog, project pins, import, selftest, manifest, delete guard

## Goal
HTTP handlers in `cmd/qa-api/handlers/skills` for the skills catalog and per-project pins: list the catalog, list/enable/disable/pin the project view, import a skill folder (zip or git), run a skill's self-test (202 + SSE), read the manifest, delete an unreferenced imported skill, and gate voice on `twoway-voice-e2e` being enabled.

## Acceptance criteria → tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `TestSkills_AC1_freshProjectListsBasePackWithoutTwoway` | `go test ./cmd/qa-api/... -run Skills_AC1` | pass |
| AC-2 | `TestSkills_AC2_disablingTwowayGatesVoiceAndPublishesEvent` | `go test ./cmd/qa-api/... -run Skills_AC2` | pass |
| AC-3 | `TestSkills_AC3_importWithoutRunnerIs422AndStoresNothing` | `go test ./cmd/qa-api/... -run Skills_AC3` | pass |
| AC-4 | `TestSkills_AC4_deleteIsGuardedByReferences` | `go test ./cmd/qa-api/... -run Skills_AC4` | pass |
| AC-5 | `TestSkills_AC5_selftestRunsInTheSandboxAndStreamsCompletion` | `go test ./cmd/qa-api/... -run Skills_AC5` | pass |
| AC-6 | every `TestSkills_*` case | `go test ./cmd/qa-api/... -run Skills` | pass |

## Files (all inside the lock units or the append-only list)
- `cmd/qa-api/handlers/skills/` — handlers, `Store` port, in-memory store, manifest validator, git fetcher, SSE hub, voice gate, tests.
- `cmd/qa-api/routes.go` — one line mounting the skills routes (append-only).
- `pkg/lib/auth/routes.go` — one rule per new route (append-only).
- `api/openapi/forge-qa.yaml` — the skills paths and schemas (my entries).
- `db/migrations/009_skills.sql` — `qa_skill_selftests`; `docs/technical/contracts/SCHEMA-ADDENDUM-2.md` — its row.
- `docs/technical/api/skills-api.md`.
- `tasks/A-005/`.

## Steps
- [x] 1. Read ticket, spec, ports, auth, httpx, existing handler pattern.
- [x] 2. Types, `Store` port and in-memory store.
- [x] 3. Manifest validator (zip/folder to `schemas/skill.json`) and git fetcher over `ports.Sandbox`.
- [x] 4. Handlers: catalog, project list, patch, import, selftest + SSE, manifest, delete, voice gate.
- [x] 5. Route mount, auth rules, OpenAPI, migration, schema addendum.
- [x] 6. Tests per AC.
- [x] 7. Docs page.
- [x] 8. Verify (`go test`, vet, lint gates), RESULT.json, PR.

## Decisions
- `pkg/lib/skills` (K-001) is not on `main`. The handlers depend on narrow interfaces declared in the handler package (`Store`, `Validator`, `Fetcher`) and on existing ports (`ports.Skills` for the self-test runtime, `ports.Approvals`, `ports.ConfigReader`, `bus.Publisher`). K-001 supplies the production `Store`/`Validator`; until then an in-memory store and a schema-backed validator serve tests and dev.
- Import validation uses `schemas/skill.json` through `pkg/util/jsonschema`; a missing `maturity` is filled with `proposed` before validation because an import always lands as `proposed`.
- Enabling a `costClass: high` skill when `skills.costCeiling` is below `high` applies the pin and records a `costly_skill` approval; the response carries `approvalId`.
- `PATCH` also accepts `{maturity: "deprecated"}`, platform_admin only (the ticket's "deprecated via PATCH maturity").
- `GET /v1/skills/{skillKey}/selftest` returns the latest self-test row (the ticket says "when polled" without naming a route).
- Delete counts `qa_project_skills` rows in every project as references (the ticket lists the table), so a pinned imported skill must be unpinned first.
- `packages/contracts` is regenerated (`pnpm gen`) and `spec.mjs` gets one `NON_JSON_OPERATIONS` line for the SSE route: the contracts coverage test requires it for a response without a JSON schema. New operations carry no `operationId`, so the generated names of the existing skills operations (`patchSkillsBySkillKey...`, used by `packages/contracts/src/skills.ts`) stay.
- The routes mount only when `routeDeps.Skills` is set; wiring the production `Store` waits for K-001 (see Blockers).

## Blockers
- K-001 (`pkg/lib/skills`) is not on `main`: the production `Store` and `Validator` adapters, and the `router.go`/`wire.go` construction of the service, land with it. The mount point and every contract are in place.
- `qa_skills.skill_key` is `UNIQUE` in `001_init.sql`; "duplicate key+version" and multi-version pins need `UNIQUE (skill_key, version)`. Left to the K-001 store migration; recorded as an open question.

## Re-plans
<!-- none yet -->

## Verification
- AC-1..AC-6: `go test ./cmd/qa-api/... -run Skills -v` pass (21 tests); `go test -race -count=1 ./cmd/... ./pkg/lib/auth/...` pass; package coverage 85%.
- `make fmt-check vet forbidden` exit 0; `golangci-lint run ./cmd/qa-api/... ./pkg/lib/auth/...` no findings; `go run ./cmd/docs-check` ok; `gitleaks protect --staged` no leaks (the full-history scan reports 48 older findings on `origin/main`, none in this diff).
- Migration: `scripts/install-schema.sh` applied 001-006 and 009 on a scratch Postgres 16; `--verify` ok (55 tables).
- Contracts: `pnpm gen` then `pnpm turbo run lint typecheck test --filter=@forge-qa/contracts` pass (41 tests); `pnpm turbo run typecheck lint` 23 tasks pass.
- Behaviour diff vs `origin/main`: `/v1/skills*` routes did not exist in the Go router; `GET/PATCH /v1/skills` were OpenAPI-only. Nothing else changes.
- `make check` as a whole was not run: the MkDocs build needs a Docker socket this VM lacks (same as earlier tickets); each other gate was run on its own.
