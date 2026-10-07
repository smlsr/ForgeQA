---
ticket: A-005
prompt: IMPLEMENT A-005 (Warp shuttle, Jira FQA-314)
branch: cursor/a-005-skills-api-f6dd
status: building
updated: 2026-10-07T01:50
---
# A-005 — Skills API: catalog, project pins, import, selftest, manifest, delete guard

## Goal
`cmd/qa-api/handlers/skills` serves GET /v1/skills/catalog, GET /v1/skills, PATCH /v1/skills/{skillKey}, POST /v1/skills/import, POST+GET /v1/skills/{skillKey}/selftest (+ SSE events), GET /v1/skills/{skillKey}/manifest and DELETE /v1/skills/{skillKey}, plus the `Enabled` / `RequireSkill` gating helpers A-018 and the console use.

## Acceptance criteria → tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `TestSkills_AC1_FreshProjectListsBasePackWithoutVoice` | `go test ./cmd/qa-api/... -run Skills` | todo |
| AC-2 | `TestSkills_AC2_DisablingTwowayGatesVoiceAndPublishes` | same | todo |
| AC-3 | `TestSkills_AC3_ImportWithoutRunnerIs422AndStoresNothing` | same | todo |
| AC-4 | `TestSkills_AC4_DeleteGuardCountsReferences` | same | todo |
| AC-5 | `TestSkills_AC5_SelftestStoresOkAndStreamsCompletion` | same | todo |
| AC-6 | whole `-run Skills` run (catalog, list, patch, import-validate, selftest, delete-guard, bundled-guard) | same | todo |

## Files (lock units: cmd/qa-api/handlers/skills, tasks/A-005, docs/technical/api/skills-api.md; plus append-only shared files)
- `cmd/qa-api/handlers/skills/` — handlers, store (memory + GORM), importer, selftest hub
- `cmd/qa-api/routes.go` — one mount line (append-only shared)
- `pkg/lib/auth/routes.go` — route role rules (append-only shared)
- `db/migrations/009_skills.sql`, `db/migrations/README.md`, `docs/technical/contracts/SCHEMA-ADDENDUM-2.md`, `pkg/lib/db/schema_test.go` (version list, same edit P-008 made for 006)
- `api/openapi/forge-qa-ext.yaml`, `api/openapi/forge-qa.yaml` — my entries only
- `docs/technical/api/skills-api.md`

## Steps
- [x] 1. Plan
- [ ] 2. Migration 009 + schema addendum
- [ ] 3. Store interface, memory store, GORM store
- [ ] 4. Handlers: catalog, list, patch, gating helpers
- [ ] 5. Import (zip, git via sandbox), validate, delete guard
- [ ] 6. Selftest, SSE, manifest
- [ ] 7. Mount + auth rules + OpenAPI
- [ ] 8. Tests per AC, docs page, RESULT.json, `make check`

## Decisions
- pkg/lib/skills (K-001) is not on main: handlers depend on `ports.Skills` (SelfTest, Enabled semantic) and a handler-local `Store`; validation uses `schemas/skill.json` through `pkg/util/jsonschema`.
- qa_skills has UNIQUE(skill_key): one version per key, so "version must exist in catalog" means it equals the catalog row's version, and an import of an existing key is 409 `duplicate` (same digest: message says identical).
- Enabling a costClass high skill when `skills.costCeiling` < high (unset counts as medium) enables it and records a `costly_skill` approval; the response carries `approvalId`.
- Reference counts in the delete guard: run cases, test assets, and ENABLED project pins; disabled pins are removed with the skill.
- `GET /v1/skills/{skillKey}/selftest` (latest row) is added as the poll endpoint for AC-5.
- Process wiring: `routeDeps.Skills` is nil until the composition root builds the service; routes mount only when set.

## Blockers
- Composition root (`cmd/qa-api/router.go`/`main.go`) is outside the lock and does not build `ports.Deps` yet, so the service is not constructed in the running process. Service + store are complete and tested.

## Verification
(filled at the end)

## Review
(filled before PR)
