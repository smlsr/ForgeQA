---
ticket: P-006
prompt: Implement P-006
branch: warp/P-006-FQA-231
status: partial            # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-06T18:30
---
# P-006 — Schema install script applying sql/001–004, qa_set_tenant, idempotency

## Goal
`scripts/install-schema.sh` applies `db/migrations/001..004` once each, in order, one transaction per file, records them in `qa_schema_migrations`, and can `--verify` the result against the schema documents.

## Acceptance criteria → tests
| AC | Test | Command | Status |
|---|---|---|---|
| AC-1 | `ac1_empty_database_gets_every_documented_table` | `DATABASE_URL=… tasks/P-006/acceptance.sh` (plain run, then `--verify` exits 0) | pass |
| AC-2 | `ac2_second_run_is_a_noop` | same script | pass |
| AC-3 | `ac3_to_stops_at_the_requested_version` | same script | pass |
| AC-4 | `ac4_no_automigrate_in_go_sources` | the grep from the ticket, plus `scripts/forbidden.sh` | pass |
| AC-5 | `ac5_tenant_function_and_constraints` (shell equivalent) | same script. The ticket's Go command `go test -tags integration ./pkg/lib/db -run Schema` needs `pkg/lib/db/schema_test.go`, outside the lock units | partial, see Blockers |

## Files (all inside the lock units)
- `scripts/install-schema.sh` — the script
- `db/migrations/README.md` — how to apply and add a migration
- `docs/technical/platform/schema-install-script-applying-sql.md` — technical page
- `tasks/P-006/` — this plan, RESULT.json, `acceptance.sh`

## Steps
- [x] 1. Plan
- [x] 2. Script: DATABASE_URL, psql detection (host or compose exec), migrations table, per-file transaction, `--dry-run`, `--to`, exit codes — proves: AC-1, AC-2, AC-3
- [x] 3. `--verify`: parse the three schema documents, one `information_schema` query, `qa_set_tenant` check — proves: AC-1
- [x] 4. `tasks/P-006/acceptance.sh`: scratch database per AC, negative cases — proves: AC-1..AC-5 (shell)
- [x] 5. Docs: technical page, `db/migrations/README.md`
- [x] Verify: acceptance script, `make schema`, `make check`
- [ ] Out-of-lock deliverables (see Blockers)
- [ ] RESULT.json filled, PR opened

## Decisions
- Version key is the three digit file prefix (`001`), because `--to 003` uses it and the ticket names `version TEXT PK` without a format.
- The migrations row is inserted as the first statement of each file's transaction. A concurrent run then fails on the primary key instead of replaying a file that lacks `IF NOT EXISTS`.
- 001–003 are not edited: the migrations table makes re-runs no-ops, as the ticket asks. The optional `-- applied via migrations table` comment is outside the lock units and skipped.
- `--verify` checks every `### qa_*` table in SCHEMA.md and SCHEMA-ADDENDUM.md, every table in the Altered and New tables of SCHEMA-ADDENDUM-2.md, their listed columns, and `qa_set_tenant`. Prose-only shorthand (`tokens`, `prices`) is skipped. For the row `qa_tenants / qa_projects` a column must exist in at least one of the two.
- Without host `psql` the script uses `docker compose exec -T postgres psql` and rewrites the URL host and port to `localhost:5432` (inside the container). Exercised here with a docker shim only, since the sandbox has no docker access.
- `db/migrations/*.sql` and `docs/technical/contracts/SCHEMA*.md` are seeded in the working copy but not tracked on `origin/main`. They are not in this ticket's lock units, so this branch does not add them; the acceptance script needs them present.

## Blockers
- Lock escape: AC-5 names `go test -tags integration ./pkg/lib/db -run Schema`, which needs `pkg/lib/db/schema_test.go`. The ticket's What also asks for `scripts/README.md` and a CI step running `install-schema.sh --verify`. None of `pkg/lib/db/`, `scripts/README.md` or the CI workflow is in the lock units (`scripts/install-schema.sh`, `db/migrations/README.md`, `tasks/P-006`, the technical page). Not widened. The shell equivalent of every AC-5 assertion is in `tasks/P-006/acceptance.sh`.
- `db/migrations/00{1..4}_*.sql` and `docs/technical/contracts/SCHEMA*.md` are untracked in the shared working copy, so CI on a clean checkout of `main` has nothing for the script to apply until they are committed by whoever owns them.

## Re-plans
none

## Verification
- `DATABASE_URL=postgres://…@localhost:5433/forgeqa?sslmode=disable tasks/P-006/acceptance.sh` -> `acceptance: all checks passed` (40 checks across AC-1..AC-5 and exit codes, failure isolation, dry run).
- `scripts/install-schema.sh --verify` on a fresh database -> `verify ok (53 tables, every documented column, qa_set_tenant)`; after dropping `qa_projects.archived` -> exit 3 naming `column qa_projects.archived`.
- Second run on an applied database prints `nothing to apply` for 001..004, exit 0, `qa_projects` row count unchanged.
- `make schema` with the same `DATABASE_URL` -> same output.
- `make check` -> green (fmt-check, vet, golangci-lint, go test, forbidden).
- Docker path: only exercised with a shim that forwards to host psql; not run against a real compose container.

## Review
Changes are confined to the four lock units. Risk: `--verify` parses markdown, so a new doc format needs the parser updated; the failure is loud (exit 3), not silent. Follow-up: the Go integration test, `scripts/README.md` and the CI step once the lock is widened.
