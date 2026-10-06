---
ticket: U-016
prompt: Implement U-016
branch: warp/U-016-FQA-241
status: pr-open
updated: 2026-10-06T19:30
---
# U-016 — packages/contracts: Zod schemas generated from spec/openapi, drift check

## Goal
`@forge-qa/contracts` generates Zod schemas from the four OpenAPI files with a pinned orval, checks them in under `src/generated/<resource>.ts`, exposes per-resource subpaths plus `errors`, `pagination` and `parse`, and fails CI when the spec and the generated files drift.

## Acceptance criteria → tests
| AC | Test | Command | Status |
|---|---|---|---|
| AC-1 | `AC-1 parses the run-pass fixture ...` (test/runs.test.ts) | `pnpm --filter @forge-qa/contracts test` | pass |
| AC-2 | `AC-2 a response missing overall ...` (test/runs.test.ts, test/parse.test.ts) | same | pass |
| AC-3 | `AC-3 drift ...` (test/drift.test.ts) | same | pass |
| AC-4 | `AC-4 ...` (test/coverage.test.ts, test/imports.test.ts) + `pnpm --filter @forge-qa/contracts lint` | same | pass |

## Files (all inside my lock units or the append-only list)
- `packages/contracts/` — package, generator scripts, generated output, hand-written refine/parse/errors/pagination, tests
- `docs/technical/console/packages-contracts.md` — technical page
- `tasks/U-016/` — this plan and RESULT.json
- `pnpm-workspace.yaml` (catalog: orval, yaml), `pnpm-lock.yaml` (regenerated) — append-only shared files
- `tasks/lessons/` — new lesson files only

## Steps
- [x] 1. Read ticket, specs, platform package, tooling presets
- [x] 2. Package skeleton, catalog entries, `pnpm install` on the runner's default Node
- [x] 3. Generator: load + merge + normalise the four specs, orval zod, per-resource files, manifest, drift check
- [x] 4. Hand-written layer: parse/ContractError, errors, pagination, refine/, per-resource modules
- [x] 5. Tests for AC-1..AC-4 plus mutation checks
- [x] 6. Docs: technical page
- [x] 7. Verify: ticket command, `pnpm turbo run build lint typecheck test`, `make check`, self-review
- [x] 8. RESULT.json, PR

## Decisions
- Spec files: `api/openapi/<name>` when present, else the frozen pack copy `FORGEQA/spec/openapi/<name>`. origin/main carries only `api/openapi/forge-qa.yaml`; the other three are seeded by bootstrap but not committed. Reading the pack is allowed, writing is not. A live file added later wins automatically and shows as drift until `gen` runs.
- Generator: orval pinned at 7.13.2 (zod mode, `tags` split). Newer orval (7.14+, 8.x) declares `engines.node >=22.18` and `pnpm-workspace.yaml` has `engineStrict: true`; the runner default is Node 22.14 (see lesson console--U-018--jsdom-needs-newer-node). 7.13.2 declares no engine and emits Zod 4 syntax.
- The specs are not valid OpenAPI as written (non-string descriptions, responses without description, path params not declared, stray keys from malformed flow YAML, 2xx responses with no schema). A normalisation step runs before orval and never touches the source files. 2xx responses without content get an explicit "any JSON" schema so every JSON operation has a response export; the SSE, archive, CSV, redirect and download operations are listed in `scripts/spec-config.mjs`.
- Ticket vs spec: AC-1 expects `stages` (13) on `RunDetail` and AC-2 expects `overall` to be required; the spec has neither (`cases` only, `overall` optional). The ticket wins: `src/refine/run-detail.ts` adds required `overall` and optional `stages` (StageResult from `pkg/common/run.go`) on top of the generated schema. Recorded in RESULT.json openQuestions.
- Fixture: `fixtures/data/run-pass.json` is not on main. The test reads `fixtures/data/run-pass.json` when it exists, else `FORGEQA/spec/fixtures/run-pass.json`, and adds the 13 StageResult rows the ticket expects.
- Named domain schemas (`RunDetailSchema`, `ProjectSchema`, ...) are aliases in `src/<resource>.ts` of the generated operation schemas, because orval emits per operation, not per component.

## Blockers
None.

## Re-plans

## Verification
- `pnpm install --frozen-lockfile` on Node 22.14: exit 0.
- `pnpm --filter @forge-qa/contracts test`: 7 files, 41 tests pass (log: u016-ac-test.log, names: u016-test-names.log).
- `pnpm turbo run build lint typecheck test`: 25 tasks successful. `node scripts/check-boundaries.mjs`: clean.
- `pnpm turbo run gen --filter=@forge-qa/contracts` then `git status`: clean, so the checked-in output is what the generator writes.
- Mutation checks: `overall` made optional in `src/refine/run-detail.ts` fails the AC-2 test; editing `src/generated/runs.ts` fails three drift tests naming `runs.ts`.
- `make check`: Go fmt/vet/lint/test, forbidden, schemas-check and the frontend gate pass; `docs-check` runs `go run ./cmd/docs-check` (ok) and then needs Docker for the MkDocs build, which this runner does not have.
- Behaviour on main: package did not exist, so there is no before/after fixture diff.

## Review
Changed: new package `packages/contracts` (generator, generated output, hand-written parse/errors/pagination/refine, tests), technical page, two catalog lines. Risks: the normaliser papers over spec defects (any-JSON responses are `zod.any()` until the spec declares schemas); a live `api/openapi/forge-qa-*.yaml` that differs from the pack copy shows up as drift until `gen` runs. Follow-ups: A-024 owner to add `stages` and required `overall` to RunDetail; U-017 consumes `@forge-qa/contracts/*`; U-019 validates MSW fixtures with the same schemas. Lessons: `console--U-016--generators-must-be-process-isolated`, `console--U-016--pin-tools-to-the-runner-node`.
