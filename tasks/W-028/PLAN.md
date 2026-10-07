---
ticket: W-028
prompt: Implement W-028
branch: warp/W-028-FQA-256
status: building          # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-07T00:40
---
# W-028 — Synthetic datasets engine: schema-driven generation, seeds, versions

## Goal
`pkg/lib/datasets` turns a table schema and a seed into the same rows every time, renders them as json, csv and Postgres INSERTs, stores each version under `datasets/{name}/v{N}/` with a manifest, records a `qa_datasets` row, and refuses PII-looking columns unless the generator is a masked test pattern.

## Acceptance criteria → tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `TestDatasets_AC1_sameSeedIsByteIdentical`, `..._AC1_relationsAreValid`, `..._AC1_manifestStoredWithObject` | `go test ./pkg/lib/datasets/... -run AC1` | pending |
| AC-2 | `TestDatasets_AC2_regenerateMakesVersionTwo` | `go test ./pkg/lib/datasets/... -run AC2` | pending |
| AC-3 | `TestDatasets_AC3_piiColumnNeedsMaskedGenerator` | `go test ./pkg/lib/datasets/... -run AC3` | pending |
| AC-4 | `TestDatasets_AC4_sqlInsertsInFKOrder` (unit), `TestDatasets_AC4_loadsIntoPostgres` (tag `integration`) | `go test -tags integration ./pkg/lib/datasets/... -run AC4` | pending |
| AC-5 | the whole package: determinism, per-generator table test, relations, formats, PII guard, versioning | `go test ./pkg/lib/datasets/...` | pending |

## Files (all inside my lock units)
- `pkg/lib/datasets/` — schema, validation, PCG RNG, embedded locale tables, generators, renderers, engine, catalog, tests.
- `skills/synthetic-data/` — skill folder (`SKILL.md`, reference schema `examples/orders-baseline.json`).
- `docs/technical/worker/synthetic-datasets-engine.md` — technical page.
- `tasks/W-028/` — this plan and RESULT.json.

## Steps
- [x] 1. Plan committed.
- [ ] 2. Schema types, parsing, validation, PII guard.
- [ ] 3. PCG RNG, locale tables, generators, row generation with relations.
- [ ] 4. Renderers (json, csv, sql, DDL), manifest, fingerprint.
- [ ] 5. Engine (Generate, Regenerate, Load, Open), catalog (memory + GORM), ports.Datasets adapter.
- [ ] 6. Skill folder and reference schema.
- [ ] 7. Docs page.
- [ ] 8. Verify every AC command, repo gates, self-review.
- [ ] 9. RESULT.json, PR.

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
<!-- filled before the PR -->

## Review
<!-- filled before the PR -->
