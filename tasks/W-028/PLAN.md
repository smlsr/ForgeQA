---
ticket: W-028
prompt: Implement W-028
branch: warp/W-028-FQA-256
status: pr-open           # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-07T00:40
---
# W-028 — Synthetic datasets engine: schema-driven generation, seeds, versions

## Goal
`pkg/lib/datasets` turns a table schema and a seed into the same rows every time, renders them as json, csv and Postgres INSERTs, stores each version under `datasets/{name}/v{N}/` with a manifest, records a `qa_datasets` row, and refuses PII-looking columns unless the generator is a masked test pattern.

## Acceptance criteria → tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `TestDatasets_AC1_sameSeedIsByteIdentical`, `..._AC1_relationsAreValid`, `..._AC1_manifestStoredWithObject` | `go test ./pkg/lib/datasets/... -run AC1` | pass |
| AC-2 | `TestDatasets_AC2_regenerateMakesVersionTwo` | `go test ./pkg/lib/datasets/... -run AC2` | pass |
| AC-3 | `TestDatasets_AC3_piiColumnNeedsMaskedGenerator` | `go test ./pkg/lib/datasets/... -run AC3` | pass |
| AC-4 | `TestDatasets_AC4_sqlInsertsInFKOrder` (unit), `TestDatasets_AC4_loadsIntoPostgres` (tag `integration`) | `go test -tags integration ./pkg/lib/datasets/... -run AC4` | pass |
| AC-5 | the whole package: determinism, per-generator table test, relations, formats, PII guard, versioning | `go test ./pkg/lib/datasets/...` | pass |

## Files (all inside my lock units)
- `pkg/lib/datasets/` — schema, validation, PCG RNG, embedded locale tables, generators, renderers, engine, catalog, tests.
- `skills/synthetic-data/` — skill folder (`SKILL.md`, reference schema `examples/orders-baseline.json`).
- `docs/technical/worker/synthetic-datasets-engine.md` — technical page.
- `tasks/W-028/` — this plan and RESULT.json.

## Steps
- [x] 1. Plan committed.
- [x] 2. Schema types, parsing, validation, PII guard.
- [x] 3. PCG RNG, locale tables, generators, row generation with relations.
- [x] 4. Renderers (json, csv, sql, DDL), manifest, fingerprint.
- [x] 5. Engine (Generate, Regenerate, Load, Open), catalog (memory + GORM), ports.Datasets adapter.
- [x] 6. Skill folder and reference schema.
- [x] 7. Docs page.
- [x] 8. Verify every AC command, repo gates, self-review.
- [x] 9. RESULT.json, PR.

## Decisions
- The pack example `FORGEQA/examples/.forge/qa/datasets/orders-baseline.json` uses an older `entities` shape. The ticket's `what` (tables, columns, generators) wins; the reference schema is written in that shape.
- `examples/` is outside this ticket's lock units, so the reference schema ships at `skills/synthetic-data/examples/orders-baseline.json`. Recorded in `openQuestions`.
- The engine is per project (`Config.ProjectID`), so the GORM catalog runs under `db.WithSystem` and never needs claims in a context.
- Same schema, seed and generator version give the same bytes. `Generate` is idempotent per (schemaHash, seed): the matching version is returned instead of a new one. `Regenerate(newSeed)` allocates the next version.
- Every version stores all formats (canonical `data.json`, per-table CSV, `schema.sql`, `data.sql`) so a re-request never regenerates. `Format` selects which files `Generate` returns.
- Fingerprint = SHA-256 of canonical `data.json`, so it does not depend on the format.
- The catalog row is created first (it claims the version under `UNIQUE (project_id, name, version)`), then the objects are written; a failed write removes the row.
- PII guard: a column whose name tokens include card, ssn, pan (or compounds such as card_number, cvv) passes only with a `template:` generator or a `pattern` mask.

## Blockers
- None.

## Re-plans
<!-- none yet -->

## Verification
- AC-1: `go test ./pkg/lib/datasets/... -run AC1` pass. Two Generate calls and a fresh engine give identical bytes; fingerprint pinned (59fd8f68…4e17); rows 50/200/30; every FK resolves; manifest.json is stored beside the data.
- AC-2: `-run AC2` pass. Regenerate(43) is v2 with another fingerprint; v1 loads and is unchanged; Generate(42) after v2 returns v1.
- AC-3: `-run AC3` pass. `card_number` + `text` fails with `pii_column_requires_masked_generator`; `template:'tok_{{uuid}}'` and a pattern pass; `company`, `panel`, `discard` are not flagged.
- AC-4: `-run AC4` pass (INSERT order, 100 rows per statement, quoting, DDL). `go test -tags integration ./pkg/lib/datasets/...` pass against the compose Postgres 16: schema.sql then data.sql load into a throwaway schema, counts and FK joins are right. With the INSERT order reversed on purpose, the unit test and both integration tests fail (`refunds_order_id_fkey`), so they do test the order.
- AC-5: `go test ./pkg/lib/datasets/...` pass, also with `-race`; statement coverage 85.8 percent. Table-driven subtest per generator and locale, 43 validation cases, relations, formats, PII guard, versioning, port conformance (`portstest.DatasetsSuite`).
- Catalog: `TestDatasets_catalogRowsAreScopedByProject` (tag `integration`) ran against a scratch database with `scripts/install-schema.sh` applied: version claim conflicts, project scoping under row level security.
- Gates: `make fmt-check vet lint forbidden` exit 0; `go test -race -count=1 ./pkg/... ./cmd/...` pass; `go run ./cmd/docs-check` prints `docs-check: ok`. gitleaks is not installed on this VM; the branch holds no secret (only fictional values and the fake `4111-####` mask in a doc comment). `make check` also runs MkDocs through Docker and the frontend gates, which this ticket does not touch.
- Behaviour diff vs `origin/main`: none; the package, skill folder and page are new.

## Review
- Self-reviewed the full diff: inside the lock units (`pkg/lib/datasets`, `skills/synthetic-data`, `docs/technical/worker/synthetic-datasets-engine.md`, `tasks/W-028`); no go.mod change; no commented-out code.
- Determinism risks checked: no map iteration feeds generation or output; own PCG instead of `math/rand`; the float generator forces a float64 conversion so arm64 cannot fuse the multiply-add; no clock in the manifest.
- Errors: every refusal is a `ValidationError` that matches `ports.ErrInvalid`; store and catalog errors are wrapped and returned; a failed write releases the version.
- Logs: none; rows are never logged.
