---
ticket: P-014
prompt: Implement P-014
branch: warp/P-014-FQA-245
status: building         # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-07T00:40
---
# P-014 — seed-dev fixtures and fixtures/qa systems under test (6 tiny projects)

## Goal
`scripts/seed-dev.sh` and the Go library `pkg/lib/seed` upsert the synthetic tenants, projects, members, platform model routes, base-pack skills, environments, one reusable test asset and two seeded runs into the schema; `fixtures/data` holds the token, run, webhook, failure-log, ticket and AC-sample fixtures; `fixtures/qa/` holds six tiny runnable systems under test that `make e2e-fixtures-up` boots.

## Acceptance criteria → tests
| AC | Test | Command | Status |
|---|---|---|---|
| AC-1 | `TestSeed_AC1_ProjectsMembersAndModelRoutes` | `go test -tags integration ./pkg/lib/seed -run AC1` | pending |
| AC-2 | `TestSeed_AC2_SecondRunIsAPureUpsert` | `go test -tags integration ./pkg/lib/seed -run AC2` | pending |
| AC-3 | `fixtures/qa/healthcheck.sh` after `make e2e-fixtures-up`; `TestFixtures_AC3_*` (static checks of ports, endpoints and `--version`) | `make e2e-fixtures-up && fixtures/qa/healthcheck.sh` | pending |
| AC-4 | `TestFixtures_AC4_GoServiceBugFailsExactlyAC2` | `go test ./fixtures/qa/... -run AC4` | pending |
| AC-5 | `TestFixtures_AC5_InventoryListsEveryFile`, `go test ./pkg/lib/seed/... ./fixtures/qa/voice-mock/...`, each fixture `make test` | `go test ./pkg/lib/seed/... ./fixtures/qa/...` | pending |

## Files (all inside the lock units except those under Decisions)
- `scripts/seed-dev.sh`, `pkg/lib/seed/**` (library, `cmd/seed-dev` main, tests)
- `fixtures/data/*.json`, `fixtures/data/{events,failures,twoway,tickets}/**`
- `fixtures/qa/{web-app,api-service,go-service,logger-service,voice-mock,python-service}/**`, `fixtures/qa/{up.sh,healthcheck.sh,inventory_test.go}`
- `docs/technical/platform/seed-dev-fixtures-fixtures-qa.md`, `tasks/P-014/`

## Steps
- [x] 1. Plan, read FIXTURES.md, schema, models, dbtest
- [ ] 2. fixtures/data: tokens, seed, runs, idor, manual evidence, twoway, events, failures, gate tickets, AC samples
- [ ] 3. pkg/lib/seed + cmd/seed-dev + scripts/seed-dev.sh + integration tests (AC-1, AC-2)
- [ ] 4. voice-mock (Go) with tests
- [ ] 5. go-service, logger-service (Go, own module)
- [ ] 6. api-service (Node/Hono), web-app (React+Vite), python-service (FastAPI)
- [ ] 7. up/healthcheck scripts, mk/fixtures.mk, `make e2e-fixtures-up`
- [ ] 8. Inventory test, AC-4 test
- [ ] 9. Technical page, RESULT.json
- [ ] 10. make fmt-check vet lint test forbidden, gitleaks, docs-check, PR

## Decisions
(see below as they come up)

## Blockers
none yet

## Verification
pending

## Review
pending
