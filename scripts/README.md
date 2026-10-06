# scripts

Repo-level helper scripts. Run them from the repo root.

## install-schema.sh

Applies `db/migrations/NNN_*.sql` to the database named by `DATABASE_URL`, in order, one transaction per file. Each applied version (the three digit prefix) is recorded in `qa_schema_migrations`, so a second run changes nothing. `make schema` calls it. GORM `AutoMigrate` is banned (`scripts/forbidden.sh`), so this script is the only way the schema reaches a database.

```bash
make compose-up
export DATABASE_URL='postgres://forgeqa:forgeqa@localhost:5432/forgeqa?sslmode=disable'

scripts/install-schema.sh             # apply every pending migration
scripts/install-schema.sh --dry-run   # print the plan, change nothing
scripts/install-schema.sh --to 003    # apply pending migrations up to and including 003
scripts/install-schema.sh --verify    # every table and column in docs/technical/contracts/SCHEMA*.md exists
```

| Flag | Effect |
|---|---|
| none | apply every pending migration |
| `--dry-run` | print `would apply` or `nothing to apply` per file; creates nothing |
| `--to NNN` | stop after version `NNN` (three digits); a later run applies the rest |
| `--verify` | compare the documented tables, columns and `qa_set_tenant(text, text)` with the database; exit 3 listing what is missing |
| `-h`, `--help` | usage |

| Exit code | Meaning |
|---|---|
| 0 | ok |
| 1 | usage error (unknown flag, bad `--to`) |
| 2 | `DATABASE_URL` is not set |
| 3 | `--verify` found something missing |
| 4 | a migration failed (its transaction rolled back) or the database is unreachable |

| Variable | Default | Purpose |
|---|---|---|
| `DATABASE_URL` | none, required | target database; carries the password, never printed |
| `MIGRATIONS_DIR` | `db/migrations` | where the numbered SQL files live |
| `SCHEMA_DOCS_DIR` | `docs/technical/contracts` | where `--verify` reads `SCHEMA.md`, `SCHEMA-ADDENDUM.md`, `SCHEMA-ADDENDUM-2.md` |
| `COMPOSE_FILE`, `COMPOSE_ENV` | `deploy/compose/docker-compose.yml`, `deploy/compose/.env` | used only when `psql` is not installed |

With `psql` on the host the script uses it. Without it the script runs `psql` inside the compose `postgres` container and rewrites the host and port of `DATABASE_URL` to `localhost:5432`. It prints which path it took.

### Tests

```bash
go test -tags integration ./pkg/lib/db -run Schema     # needs compose postgres (or DATABASE_URL)
DATABASE_URL=... tasks/P-006/acceptance.sh              # shell checks, scratch database per AC
```

The Go test installs the migrations twice into a throwaway schema of `DATABASE_URL` (default: the compose postgres), asserts the second run is a no-op, the `(tenant_id, key)` unique constraint on `qa_projects`, and that `qa_set_tenant` sets `app.tenant_id` and `app.subtenant_id` only inside the transaction. It drops its schema at the end.

How it works: `docs/technical/platform/schema-install-script-applying-sql.md`. The migrations: `db/migrations/README.md`.
