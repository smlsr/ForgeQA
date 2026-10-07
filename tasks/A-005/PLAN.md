---
ticket: A-005
prompt: IMPLEMENT A-005
branch: warp/A-005-FQA-314
status: building            # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-07T14:10
---
# A-005 — Skills API: catalog, project pins, import, selftest, manifest, delete guard

## Goal
HTTP handlers in `cmd/qa-api/handlers/skills` for the skills catalog and per-project pins: list the catalog, list/enable/disable/pin the project view, import a skill folder (zip or git), run a skill's self-test (202 + SSE), read the manifest, delete an unreferenced imported skill, and gate voice on `twoway-voice-e2e` being enabled.

## Acceptance criteria → tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `TestSkills_AC1_freshProjectListsBasePackWithoutTwoway` | `go test ./cmd/qa-api/... -run Skills_AC1` | pending |
| AC-2 | `TestSkills_AC2_disablingTwowayGatesVoiceAndPublishesEvent` | `go test ./cmd/qa-api/... -run Skills_AC2` | pending |
| AC-3 | `TestSkills_AC3_importWithoutRunnerIs422AndStoresNothing` | `go test ./cmd/qa-api/... -run Skills_AC3` | pending |
| AC-4 | `TestSkills_AC4_deleteIsGuardedByReferences` | `go test ./cmd/qa-api/... -run Skills_AC4` | pending |
| AC-5 | `TestSkills_AC5_selftestRunsInTheSandboxAndStreamsCompletion` | `go test ./cmd/qa-api/... -run Skills_AC5` | pending |
| AC-6 | every `TestSkills_*` case | `go test ./cmd/qa-api/... -run Skills` | pending |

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
- [ ] 2. Types, `Store` port and in-memory store.
- [ ] 3. Manifest validator (zip/folder to `schemas/skill.json`) and git fetcher over `ports.Sandbox`.
- [ ] 4. Handlers: catalog, project list, patch, import, selftest + SSE, manifest, delete, voice gate.
- [ ] 5. Route mount, auth rules, OpenAPI, migration, schema addendum.
- [ ] 6. Tests per AC.
- [ ] 7. Docs page.
- [ ] 8. Verify (`go test`, vet, lint gates), RESULT.json, PR.

## Decisions
- `pkg/lib/skills` (K-001) is not on `main`. The handlers depend on narrow interfaces declared in the handler package (`Store`, `Validator`, `Fetcher`) and on existing ports (`ports.Skills` for the self-test runtime, `ports.Approvals`, `ports.ConfigReader`, `bus.Publisher`). K-001 supplies the production `Store`/`Validator`; until then an in-memory store and a schema-backed validator serve tests and dev.
- Import validation uses `schemas/skill.json` through `pkg/util/jsonschema`; a missing `maturity` is filled with `proposed` before validation because an import always lands as `proposed`.
- Enabling a `costClass: high` skill when `skills.costCeiling` is below `high` applies the pin and records a `costly_skill` approval; the response carries `approvalId`.
- `PATCH` also accepts `{maturity: "deprecated"}`, platform_admin only (the ticket's "deprecated via PATCH maturity").
- `GET /v1/skills/{skillKey}/selftest` returns the latest self-test row (the ticket says "when polled" without naming a route).
- Delete counts `qa_project_skills` rows in every project as references (the ticket lists the table), so a pinned imported skill must be unpinned first.
- The routes mount only when `routeDeps.Skills` is set; wiring the production `Store` waits for K-001 (see Blockers).

## Blockers
- K-001 (`pkg/lib/skills`) is not on `main`: the production `Store` and `Validator` adapters, and the `router.go`/`wire.go` construction of the service, land with it. The mount point and every contract are in place.
- `qa_skills.skill_key` is `UNIQUE` in `001_init.sql`; "duplicate key+version" and multi-version pins need `UNIQUE (skill_key, version)`. Left to the K-001 store migration; recorded as an open question.

## Re-plans
<!-- none yet -->

## Verification
<!-- filled before the PR -->
