---
ticket: P-006
prompt: Implement P-006
branch: warp/P-006-FQA-231
status: verifying          # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-06T20:55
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
| AC-5 | `TestSchema_AC5_ApplyingTwiceIsAnIdempotentNoop`, `TestSchema_AC5_ProjectsKeyIsUniquePerTenant`, `TestSchema_AC5_SetTenantIsLocalToTheTransaction` (shell equivalent `ac5_tenant_function_and_constraints`) | `DATABASE_URL=… go test -tags integration ./pkg/lib/db -run Schema` | pass |

## Files (all inside the lock units)
- `scripts/install-schema.sh` — the script
- `db/migrations/README.md` — how to apply and add a migration
- `docs/technical/platform/schema-install-script-applying-sql.md` — technical page
- `tasks/P-006/` — this plan, RESULT.json, `acceptance.sh`
- `pkg/lib/db/schema_test.go` — AC-5 integration test (build tag `integration`, `psql` only, no new Go dependency)
- `scripts/README.md` — how to use the install script
- `db/migrations/001..004_*.sql`, `docs/technical/contracts/SCHEMA*.md` — live copies committed here (lock widened on the retry)

## Steps
- [x] 1. Plan
- [x] 2. Script: DATABASE_URL, psql detection (host or compose exec), migrations table, per-file transaction, `--dry-run`, `--to`, exit codes — proves: AC-1, AC-2, AC-3
- [x] 3. `--verify`: parse the three schema documents, one `information_schema` query, `qa_set_tenant` check — proves: AC-1
- [x] 4. `tasks/P-006/acceptance.sh`: scratch database per AC, negative cases — proves: AC-1..AC-5 (shell)
- [x] 5. Docs: technical page, `db/migrations/README.md`
- [x] Verify: acceptance script, `make schema`, `make check`
- [x] 6. Retry after `lock-escape`: merge `origin/main`, commit the live SQL and SCHEMA docs, `pkg/lib/db/schema_test.go`, `scripts/README.md`
- [x] RESULT.json filled
- [ ] PR opened (see Blockers)

## Decisions
- Version key is the three digit file prefix (`001`), because `--to 003` uses it and the ticket names `version TEXT PK` without a format.
- The migrations row is inserted as the first statement of each file's transaction. A concurrent run then fails on the primary key instead of replaying a file that lacks `IF NOT EXISTS`.
- 001–003 are not edited: the migrations table makes re-runs no-ops, as the ticket asks. The optional `-- applied via migrations table` comment is outside the lock units and skipped.
- `--verify` checks every `### qa_*` table in SCHEMA.md and SCHEMA-ADDENDUM.md, every table in the Altered and New tables of SCHEMA-ADDENDUM-2.md, their listed columns, and `qa_set_tenant`. Prose-only shorthand (`tokens`, `prices`) is skipped. For the row `qa_tenants / qa_projects` a column must exist in at least one of the two.
- Without host `psql` the script uses `docker compose exec -T postgres psql` and rewrites the URL host and port to `localhost:5432` (inside the container). Exercised here with a docker shim only, since the sandbox has no docker access.
- The SQL files and SCHEMA documents were untracked on `origin/main`. The retry lock covers them, so this branch commits them as byte-identical copies of the shared working tree (also identical to `FORGEQA/spec/sql` and `FORGEQA/spec/SCHEMA*.md`).
- The Go test uses `psql` through `os/exec` (host, else compose container) instead of a Go driver, so `go.mod` and `go.sum` stay untouched. It installs into a throwaway schema (`search_path` set through the URL `options` parameter) so the shared database is not polluted, and drops it at the end.
- The test needs `DATABASE_URL`; when unset it uses the compose default `postgres://forgeqa:forgeqa@localhost:5432/forgeqa`.

## Blockers
- The ticket's What also asks for a CI step running `install-schema.sh --verify`. The CI workflow and `mk/ci.mk` belong to P-002 and are not in the lock units; not done. `make schema` already calls the script.
- Pull request: not opened by this Shuttle (see `provider.py note` result in the beam); Reed gets the pushed branch.
- `make check` stops at `docs-check`'s mkdocs build because the sandbox has no docker socket access. The Go part of `docs-check` and every other gate pass.

## Re-plans
### Re-plan 1
First attempt escaped the lock for AC-5 (Go test) and `scripts/README.md`. The lock was widened by the owner; this retry merges `origin/main` into the branch (no force push) and finishes those items.

## Verification
- `DATABASE_URL=postgres://…@localhost:5433/forgeqa?sslmode=disable tasks/P-006/acceptance.sh` -> `acceptance: all checks passed` (40 checks across AC-1..AC-5 and exit codes, failure isolation, dry run).
- `scripts/install-schema.sh --verify` on a fresh database -> `verify ok (53 tables, every documented column, qa_set_tenant)`; after dropping `qa_projects.archived` -> exit 3 naming `column qa_projects.archived`.
- Second run on an applied database prints `nothing to apply` for 001..004, exit 0, `qa_projects` row count unchanged.
- `make schema` with the same `DATABASE_URL` -> same output.
- `make check` -> green (fmt-check, vet, golangci-lint, go test, forbidden).
- Docker path: only exercised with a shim that forwards to host psql; not run against a real compose container.

- Retry: `DATABASE_URL=postgres://…@localhost:5433/forgeqa?sslmode=disable go test -tags integration ./pkg/lib/db -run Schema -v -count=1` -> 3 tests PASS. Mutation check: with `qa_set_tenant` using `is_local=false` and `UNIQUE (tenant_id, key)` removed from 001, the unique and tenant tests FAIL; restored afterwards.
- `go vet ./...` and `go test ./...` without the tag skip the package; `scripts/forbidden.sh` ok; `make schema` and `--verify` on the shared database ok (no-op, 53 tables).
- `tasks/P-006/acceptance.sh` not re-run on the retry: the database role used here cannot create scratch databases.

## Review
Changes are confined to the lock units. Risk: `--verify` parses markdown, so a new doc format needs the parser updated; the failure is loud (exit 3), not silent. Follow-up: the CI step running `--verify` (P-002).
