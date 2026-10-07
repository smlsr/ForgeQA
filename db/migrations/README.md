# db/migrations

Versioned SQL for the FORGE-QA system of record. These files are the only schema path: GORM `AutoMigrate` is banned (`scripts/forbidden.sh` fails on it).

| File | Adds |
|---|---|
| `001_init.sql` | masters, runs, audit, locks, `qa_set_tenant(tid, sid)` |
| `002_screens.sql` | tables for the console screens |
| `003_manual_qa.sql` | manual QA reviews, AC results, evidence |
| `004_full_pipeline.sql` | full pipeline tables and columns (idempotent) |
| `006_idempotency.sql` | `qa_idempotency_keys`: stored first responses of creating POSTs, TTL 24 h |
| `009_skills.sql` | `qa_skill_selftests`: skill self-test runs started by `POST /v1/skills/{skillKey}/selftest` |
| `010_artifacts.sql` | `qa_artifacts.created_at` for the evidence TTL sweeper, index `qa_artifacts_run_kind`, unique `(run_id, object_key)` |

## Apply

```bash
export DATABASE_URL='postgres://forgeqa:forgeqa@localhost:5432/forgeqa?sslmode=disable'
scripts/install-schema.sh             # apply every pending file  (make schema)
scripts/install-schema.sh --dry-run   # print the plan, change nothing
scripts/install-schema.sh --to 003    # stop after 003
scripts/install-schema.sh --verify    # every table and column in docs/technical/contracts/SCHEMA*.md exists
```

`install-schema.sh` records each applied file in `qa_schema_migrations (version TEXT PRIMARY KEY, applied_at)` using the three digit prefix as the version, and applies each file in its own transaction. A recorded version is never replayed, so 001 to 003 need no `IF NOT EXISTS`. Exit codes: 0 ok, 1 usage, 2 `DATABASE_URL` missing, 3 verify failed, 4 apply failed. How it works: `docs/technical/platform/schema-install-script-applying-sql.md`.

## Adding a migration

1. Add the next numbered file, `NNN_<slug>.sql`, with three digits and no gaps. Never edit an applied file except to append `-- applied via migrations table`; change the schema with a new file.
2. Write it so a failure halfway rolls back cleanly: no `CREATE INDEX CONCURRENTLY` and no statement that cannot run in a transaction.
3. In the same PR, document the change in a `docs/technical/contracts/SCHEMA-ADDENDUM*.md` file so `--verify` covers it.
