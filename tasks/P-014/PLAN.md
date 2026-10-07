---
ticket: P-014
prompt: Implement P-014
branch: warp/P-014-FQA-245
status: pr-open          # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-07T01:00
---
# P-014 — seed-dev fixtures and fixtures/qa systems under test (6 tiny projects)

## Goal
`scripts/seed-dev.sh` and the Go library `pkg/lib/seed` upsert the synthetic tenants, projects, members, platform model routes, base-pack skills, environments, one reusable test asset and two seeded runs into the schema; `fixtures/data` holds the token, run, webhook, failure-log, ticket and AC-sample fixtures; `fixtures/qa/` holds six tiny runnable systems under test that `make e2e-fixtures-up` boots.

## Acceptance criteria → tests
| AC | Test | Command | Status |
|---|---|---|---|
| AC-1 | `TestSeed_AC1_ProjectsMembersAndModelRoutes` | `go test -tags integration ./pkg/lib/seed -run AC1` | pass |
| AC-2 | `TestSeed_AC2_SecondRunIsAPureUpsert` | `go test -tags integration ./pkg/lib/seed -run AC2` | pass |
| AC-3 | `fixtures/qa/healthcheck.sh` after `make e2e-fixtures-up`; `TestFixtures_AC3_*` (static checks) and the `e2e`-tag boot test | `make e2e-fixtures-up && fixtures/qa/healthcheck.sh` | pass |
| AC-4 | `TestFixtures_AC4_GoServiceBugFailsExactlyAC2` | `go test ./fixtures/qa/... -run AC4` | pass |
| AC-5 | `TestFixtures_AC5_InventoryListsEveryFile`, `go test ./pkg/lib/seed/... ./fixtures/qa/voice-mock/...`, each fixture `make test` | `go test ./pkg/lib/seed/... ./fixtures/qa/...` | pass |

## Files (all inside the lock units except those under Decisions)
- `scripts/seed-dev.sh`, `pkg/lib/seed/**` (library, `cmd/seed-dev` main, tests)
- `fixtures/data/*.json`, `fixtures/data/{events,failures,twoway,tickets}/**`
- `fixtures/qa/{web-app,api-service,go-service,logger-service,voice-mock,python-service}/**`, `fixtures/qa/{up.sh,healthcheck.sh,inventory_test.go}`
- `docs/technical/platform/seed-dev-fixtures-fixtures-qa.md`, `tasks/P-014/`

## Steps
- [x] 1. Plan, read FIXTURES.md, schema, models, dbtest
- [x] 2. fixtures/data: tokens, seed, runs, idor, manual evidence, twoway, events, failures, gate tickets, AC samples
- [x] 3. pkg/lib/seed + cmd/seed-dev + scripts/seed-dev.sh + integration tests (AC-1, AC-2)
- [x] 4. voice-mock (Go) with tests
- [x] 5. go-service, logger-service (Go, own module)
- [x] 6. api-service (Node/Hono), web-app (React+Vite), python-service (FastAPI)
- [x] 7. up/healthcheck scripts, mk/fixtures.mk, `make e2e-fixtures-up`
- [x] 8. Inventory test, AC-4 test
- [x] 9. Technical page, RESULT.json
- [x] 10. make fmt-check vet lint test forbidden, gitleaks, docs-check, PR

## Decisions
- `mk/fixtures.mk` (new file) carries `e2e-fixtures-up|down|test`; the Makefile prescribes `mk/<name>.mk` and the ticket needs `make e2e-fixtures-up`. Outside the listed locks, recorded in RESULT.json.
- Every seeded row has a deterministic id and is written with `ON CONFLICT (id) DO UPDATE`: `qa_model_routes (project_id, logical)` is not unique for NULL project ids in Postgres, so the primary key is the only reliable conflict target.
- Seeding needs a role that RLS does not filter (owner or superuser); `forgeqa_app` cannot write masters or platform routes. Documented.
- `--minimal`: first tenant, its first project and tenant admins as members (a member needs a project).
- Stage results are written for S00, S01, S02, S10 only; outputs go through the model hooks so they are schema-valid. `run-pass.json` is not changed (other tickets read it).
- `go-service` and `logger-service` are nested Go modules; `voice-mock` is in the root module because AC-5 runs `go test ./fixtures/qa/voice-mock/...`.
- Docker healthchecks: python image has no wget, so it uses python's urllib; logger-service uses a heartbeat file touched with every stdout heartbeat.
- The e2e boot test (AC-3) and the seed integration tests are build-tagged, like the other database suites; `make check` runs the static AC-3 test and the AC-4/AC-5 tests.

## Blockers
- Integration (`-tags integration`) and e2e (`-tags e2e`) suites are not run by `make check`/CI, as for `pkg/lib/db`.
- `forge-qa seed` (CLI) is another ticket; `seed.Run` is its entry point.

## Verification
- `make schema && make seed` on a fresh database, then `SELECT key FROM qa_projects` -> HOS, LOOM, OTH; second `make seed` exits 0 with the same counts.
- `go test -tags integration ./pkg/lib/seed/... -count=1` -> ok (AC-1, AC-2).
- `go test ./pkg/lib/seed/... ./fixtures/qa/... -count=1` -> ok (AC-3 static, AC-4, AC-5, voice-mock).
- `go test -tags e2e ./fixtures/qa -run AC3_E2E` -> all six healthchecks ok, 23.6 s.
- `make -C fixtures/qa/<f> test selftest-pass selftest-bug` for all six fixtures -> as designed.
- Mutation: removing `tokens.json` or one failure log makes the inventory test fail; restored.
- `make fmt-check vet lint forbidden test`, `make docs-check`, `go run ./cmd/docs-check`, `pnpm turbo run lint typecheck test` on Node 22.22.2 (33/33), `check-boundaries`, gitleaks on `origin/main..HEAD`: all green.

## Review
All changes are inside the lock units except `mk/fixtures.mk` (new). Risk: nested `go test` in `fixtures/qa/bug_test.go` needs the Go module proxy on the first run; it is narrowed to two tiny modules. Follow-ups: wire the integration and e2e suites into a CI job; call `seed.Run` from the `forge-qa seed` command.
