---
title: Schema install script
ticket: P-006
audience: technical
related: [P-001, P-007]
updated: 2026-10-06
---
# Schema install script

`scripts/install-schema.sh` is the only way the FORGE-QA schema reaches a database, on a laptop, in CI, in the all-in-one install and on GCP. It applies `db/migrations/NNN_*.sql` in order, records what it applied, and can prove the result matches the schema documents. GORM `AutoMigrate` is banned, so every environment ends up with the same tables from the same SQL.

## How it works

```mermaid
flowchart TD
  start([install-schema.sh]) --> env{DATABASE_URL set?}
  env -- no --> e2[exit 2]
  env -- yes --> psql{psql on the host?}
  psql -- yes --> host[use host psql]
  psql -- no --> dock[docker compose exec postgres psql]
  host --> mode{mode}
  dock --> mode
  mode -- --verify --> ver[compare SCHEMA docs with information_schema]
  ver -- all present --> ok0[exit 0]
  ver -- missing --> e3[list them, exit 3]
  mode -- apply or --dry-run --> tbl[create qa_schema_migrations if missing]
  tbl --> loop[for each file, in order, up to --to]
  loop --> rec{version recorded?}
  rec -- yes --> skip[print nothing to apply]
  rec -- no --> tx["one transaction: INSERT version, run file"]
  tx -- ok --> loop
  tx -- error --> e4[rolled back, exit 4]
```

- Each file runs in its own transaction (`psql --single-transaction`). The `INSERT INTO qa_schema_migrations` is the first statement, so two runs racing past the check cannot both apply a file: the loser fails on the primary key and rolls back.
- A version is the three digit prefix of the file name (`001`). Because recorded versions are never replayed, 001 to 003 stay free of `IF NOT EXISTS` and are not edited.
- `--dry-run` reads `qa_schema_migrations` if it exists, prints `would apply` or `nothing to apply` for each file, and creates nothing.
- `--to 003` applies pending files up to and including 003. A later plain run applies the rest.
- `--verify` reads the table and column names from `SCHEMA.md`, `SCHEMA-ADDENDUM.md` and `SCHEMA-ADDENDUM-2.md`, queries `information_schema.columns` once, and checks that the function `qa_set_tenant(text, text)` exists. It prints every missing item and exits 3. In `SCHEMA-ADDENDUM-2.md`, `tokens` and `prices` are shorthand for several columns and are skipped.
- When `psql` is not installed the script runs the one inside the compose `postgres` container and rewrites the host and port of `DATABASE_URL` to `localhost:5432`. It prints which path it took. The password is never printed; the target line shows host and database only.

## Interfaces

| Kind | Name | Notes |
|---|---|---|
| CLI | `scripts/install-schema.sh` | apply every pending migration |
| CLI flag | `--dry-run` | print the plan, change nothing |
| CLI flag | `--to NNN` | stop after version `NNN` (three digits) |
| CLI flag | `--verify` | check the documented tables, columns and `qa_set_tenant` exist; no changes |
| Make | `make schema` | runs the script with the current `DATABASE_URL` |
| Exit code | 0 / 1 / 2 / 3 / 4 | ok / usage / `DATABASE_URL` missing / verify failed / apply failed |

## Data

`qa_schema_migrations (version TEXT PRIMARY KEY, applied_at TIMESTAMPTZ NOT NULL DEFAULT now())` is the only table the script owns. Schema contracts: `docs/technical/contracts/SCHEMA.md`, `SCHEMA-ADDENDUM.md`, `SCHEMA-ADDENDUM-2.md`. The script never drops, truncates or deletes.

## Configuration

| Key | Default | Scope | Secret |
|---|---|---|---|
| `DATABASE_URL` | none, required | script | yes (carries the password) |
| `MIGRATIONS_DIR` | `db/migrations` | script, tests | no |
| `SCHEMA_DOCS_DIR` | `docs/technical/contracts` | script, tests | no |
| `COMPOSE_FILE`, `COMPOSE_ENV` | `deploy/compose/docker-compose.yml`, `deploy/compose/.env` | docker fallback | no |

## Failure modes

| What fails | What the system does | What the operator sees |
|---|---|---|
| `DATABASE_URL` unset | stops before connecting | exit 2 and an example URL |
| a migration file errors | that file's transaction rolls back, its version is not recorded, earlier files stay applied | psql error, `<file> failed and was rolled back`, exit 4 |
| database unreachable | nothing changes | exit 4 (exit 3 under `--verify`) with the psql message |
| a documented table or column is missing | nothing changes | `missing:` list, exit 3 |
| neither `psql` nor `docker` on the host | stops | exit 4 |
| bad flag or `--to` value | stops | usage text, exit 1 |

## Observability

The script prints one line per file (`applying`, `nothing to apply (already recorded)`, `would apply`, `beyond --to`) and a summary. It logs no secrets and no row data.

## Run and test locally

```bash
make compose-up
export DATABASE_URL='postgres://forgeqa:forgeqa@localhost:5432/forgeqa?sslmode=disable'
make schema
scripts/install-schema.sh --verify
```

Integration test (installs twice into a throwaway schema, asserts the no-op, the `(tenant_id, key)` unique constraint on `qa_projects` and that `qa_set_tenant` is transaction-local):

```bash
go test -tags integration ./pkg/lib/db -run Schema
```

It reads `DATABASE_URL` (default: the compose postgres) and uses host `psql`, or the one in the compose container. See `scripts/README.md`.
