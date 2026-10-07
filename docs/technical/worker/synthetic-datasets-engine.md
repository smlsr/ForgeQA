---
title: Synthetic datasets engine
ticket: W-028
audience: technical
related: [P-007, P-018]
updated: 2026-10-07
---
# Synthetic datasets engine

`pkg/lib/datasets` makes the test data the pipeline names, loads and records. A schema lists tables, columns and generators; a seed fixes every random choice. The same schema, seed and generator version give the same bytes on every machine, so a failing test can be replayed and two passes can be compared. Nothing reads real data, the clock, the network or the environment.

Stage S06 names datasets in `TestPlan.data`. The authoring worker loads them through `ports.Datasets`, the `db-seed-and-query` skill loads the SQL, Playwright fixtures read the JSON, and stage S09 records the dataset name, version and fingerprint it used in `artifacts.json`.

## How it works

```mermaid
flowchart TD
  S[schema JSON + seed] --> V[compile: validate, PII guard, relations, parents first]
  V -->|issues| E[ValidationError, nothing stored]
  V --> B[Build: one PCG stream per table, rows in column order]
  B --> D[Data]
  D --> J[data.json canonical]
  D --> C[table.csv per table]
  D --> Q[schema.sql + data.sql, INSERTs parents first]
  J --> F[fingerprint = SHA-256 of data.json]
  F --> R{same schema hash + seed + generator already stored?}
  R -->|yes| X[return the stored version]
  R -->|no| N[catalog row claims version N]
  N --> O[object store: datasets/name/vN/ files + manifest.json]
  O -->|write fails| U[delete the row, return the error]
```

**Generation.** `compile` checks the schema and orders the tables so every parent comes before its children; a foreign key cycle is an error. `Build` then walks the tables in that order. Each table has its own PCG-XSH-RR stream, seeded from the seed and a hash of the table name, so adding a table never changes the rows of the others. The PCG code is in the package, not `math/rand`, so a Go release cannot change old datasets. A row picks its locale once when the schema lists several. A `ref:` column draws from the parent's rows, so a foreign key always resolves; a unique `ref:` column is a shuffled walk through the parent rows.

**Generators.**

| Generator | Value |
|---|---|
| `uuid` | version 4 UUID |
| `name`, `email`, `phone`, `address` | from the embedded tables of the locale (`en_US`, `en_GB`, `es_ES`, `de_DE`); emails use `example.com`, `.org` or `.net`; `en_US` phones use the fictional `555-01xx` range |
| `date`, `datetime` | uniform between `from` and `to` (default 2020-01-01 to 2025-12-31), UTC |
| `int`, `float`, `money` | uniform between `min` and `max`; `money` is whole cents |
| `bool` | true or false |
| `enum` | one of `values` |
| `text`, `lorem` | a short phrase, a few sentences |
| `ref:<table.col>` | a value of an existing parent row |
| `template:'...'` | literal text with `{{row}}`, `{{digits:N}}`, `{{hex:N}}` and any argument-free generator, for example `tok_{{uuid}}` |
| `weighted:[[value, weight], ...]` | one value, chosen by weight |

Column options: `unique` (retries up to 200 times, then `unique_exhausted`), `nullable` (about 10 percent NULL), `pattern` (a mask for `text`), `type` (inferred from the generator; one of text, int, float, bool, date, datetime, uuid, numeric), `relations` as a top-level alternative to `ref:`. A `ref:` target must be unique and not nullable.

**PII guard.** A column whose name parts include `card`, `ssn`, `pan`, `cvv` or `cvc`, or that runs them together (`cardnumber`, `creditcard`, `socialsecuritynumber`), is refused with `pii_column_requires_masked_generator`, unless its generator is a `template:` or it has a `pattern`. Both are masked test patterns the schema author wrote on purpose. The match works on name parts, so `company`, `panel` and `discard` pass. The guard runs in `Validate`, `Build` and `Generate`.

**Versions.** `Engine.Generate` hashes the schema (`schemaHash`, with default row counts filled in) and looks at the stored versions of the name. A version with the same schema hash, seed and generator version is returned as it is. Otherwise the next number is used. `Regenerate(name, newSeed)` re-uses the latest version's schema. Older versions are never touched, so `Load(id)` of version 1 still works after version 2 exists. The catalog row is written first, because `UNIQUE (project_id, name, version)` makes it the claim on the number; the objects follow, and a failed write removes the row.

**Storage.** Every version stores all formats under `{KeyPrefix}datasets/{name}/v{N}/`: `data.json`, `<table>.csv`, `schema.sql`, `data.sql` and `manifest.json`. `Format` only picks which files `Generate` returns. `ObjectKey` in `qa_datasets` is the key of `data.json`.

## Interfaces

| Kind | Name | Notes |
|---|---|---|
| Go | `datasets.Validate(schema) error` | `*ValidationError` listing every issue; `errors.Is(err, ports.ErrInvalid)` is true; `datasets.HasCode(err, code)` matches a code. |
| Go | `datasets.Build(schema, seed) (*Data, error)` | Pure generation. `Data.JSON()`, `SQL()`, `DDL()`, `Files()`, `Fingerprint()`, `RowCounts()`, `Tables[i].CSV()`. |
| Go | `datasets.New(Config) (*Engine, error)` | One engine per project: `Generate(ctx, schema, seed, format)`, `Regenerate(ctx, name, seed)`, `Load(ctx, id)` (the `data.json` reader), `Open(ctx, id, file)`, `Manifest`, `Record`, `Versions`. |
| Go | `datasets.Catalog` | `MemoryCatalog` for tests, `GormCatalog` on `qa_datasets` through `db.WithSystem`. |
| Port | `datasets.NewPort(engine)` (`ports.Datasets`) | `Generate(schema map, seed)` and `Load(id)` return `common.GeneratedDataset`. The older port shape `{"tables": {"t": {"rows": 3, "columns": {"id": "int"}}}}` is accepted. |

A schema file:

```json
{
  "name": "orders-baseline",
  "locales": ["en_US"],
  "tables": [
    { "name": "customers", "rows": 50, "columns": [
      { "name": "id", "generator": "uuid", "unique": true },
      { "name": "payment_token", "generator": "template:'tok_{{uuid}}'" } ] },
    { "name": "orders", "rows": 200, "columns": [
      { "name": "id", "generator": "uuid", "unique": true },
      { "name": "customer_id", "generator": "ref:customers.id" } ] }
  ]
}
```

The reference schema is `skills/synthetic-data/examples/orders-baseline.json` (customers, orders, refunds). The skill folder is `skills/synthetic-data/`.

The manifest:

```json
{
  "name": "orders-baseline", "version": 1, "schemaHash": "…", "seed": 42,
  "rowCounts": {"customers": 50, "orders": 200, "refunds": 30},
  "fingerprint": "…", "generator": "1",
  "files": [{"name": "data.json", "size": 123, "sha256": "…"}]
}
```

It holds no timestamp, so equal inputs give equal bytes. The creation time is `qa_datasets.created_at`.

**Formats.** `data.json` is `{"tables": {"customers": [{…}], …}}`, tables parents first, keys in column order, one row per line; this is also the Playwright fixture. CSV has a header row and an empty cell for NULL. `schema.sql` holds `CREATE TABLE` statements with `NOT NULL`, `UNIQUE` and `REFERENCES`; `data.sql` holds `INSERT` statements, 100 rows each, parents first, with `'` doubled. Load with `psql -f schema.sql -f data.sql`.

## Data

`qa_datasets` (migration 004, no change): `id`, `project_id`, `name`, `version`, `schema` (JSONB), `seed`, `row_counts`, `object_key`, `fingerprint`, `created_at`, unique on `(project_id, name, version)`. The `schema` column holds the schema document plus a `generator` field with the generator version, because the table has no column for it. Row level security applies through `db.WithSystem`.

## Configuration

| Key | Default | Scope | Secret |
|---|---|---|---|
| `datasets.defaultRows` (`Config.DefaultRows`) | 200 | project | no |
| `Config.KeyPrefix` | empty | code | no |

Both already exist or are code options; this ticket adds no config key.

## Failure modes

| What fails | What the system does | What the caller sees |
|---|---|---|
| The schema breaks a rule | Nothing is generated or stored | `ValidationError` with codes such as `pii_column_requires_masked_generator`, `unknown_generator`, `ref_unknown_table`, `relation_cycle`, `unique_capacity_exceeded` |
| A unique column cannot find an unused value | Generation stops | `unique_exhausted` naming the column |
| The object store fails | The catalog row is deleted, the error is returned | A wrapped store error; a retry takes the same version number |
| A writer died after the row and before the files | The next `Generate` with the same inputs writes the files again | The stored version, complete |
| Two writers race for a version | The second `Create` conflicts and retries with the next number, three times at most | `ports.ErrConflict` after three tries |
| `Load` of an unknown id, or of an id from another project | Nothing is read | `ports.ErrNotFound` |
| `Open` with a name that has a path separator | Refused | `ports.ErrInvalid` |

## Observability

The package logs nothing and holds no secrets. Generators never read real data, so no value is production PII. Callers log `dataset`, `version` and `fingerprint`; never the rows. Changing a generator, the RNG or a locale table changes every fingerprint: bump `GeneratorVersion`, which makes existing seeds produce a new version instead of silently meaning something else.

## Run and test locally

```bash
go test ./pkg/lib/datasets/...
go test -tags integration ./pkg/lib/datasets/...
```

The `integration` tag needs the compose Postgres (`make compose-up`). It loads `schema.sql` and `data.sql` into a throwaway schema and checks the counts and foreign keys, and it exercises the `qa_datasets` catalog through `dbtest`, which needs `make schema` applied.
