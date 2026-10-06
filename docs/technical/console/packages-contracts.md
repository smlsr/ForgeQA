---
title: packages/contracts
ticket: U-016
audience: technical
related: [U-018, U-020, U-017, U-019, A-024]
updated: 2026-10-06
---
# packages/contracts

`@forge-qa/contracts` is the one place where the console learns the shape of the API. Zod schemas are generated from `api/openapi/*.yaml`, checked in, and exposed per resource. A server change that the schemas do not allow fails in `parse()` at the HTTP boundary, with the path of the offending field, instead of as a blank screen deep in a page. CI fails when the spec and the generated files disagree.

The package depends on `@forge-qa/platform/result` and `@forge-qa/platform/utils` and nothing else inside the repository. Like `@forge-qa/platform` it exports TypeScript source, so there is no build step. Import by subpath, never from a barrel.

## How it works

```mermaid
flowchart LR
  subgraph spec["api/openapi (A-024 merge order)"]
    core["forge-qa.yaml"] --> console["forge-qa-console.yaml"] --> manual["forge-qa-manual.yaml"] --> ext["forge-qa-ext.yaml"]
  end
  spec --> merge["merge + normalise<br/>scripts/spec.mjs"]
  merge --> orval["orval 7.13.2<br/>zod mode, one file per tag"]
  orval --> gen["src/generated/&lt;resource&gt;.ts<br/>+ manifest.json"]
  gen --> res["src/&lt;resource&gt;.ts<br/>named schemas + refinements"]
  refine["src/refine/*"] --> res
  res --> http["@forge-qa/platform/http<br/>schema.safeParse"]
  gen -. "pnpm test: regenerate in a temp dir and diff" .-> drift{{"drift?"}}
  drift -->|"yes"| fail["test fails, names the file"]
```

### Generation

`pnpm turbo run gen --filter=@forge-qa/contracts` (or `pnpm --filter @forge-qa/contracts gen`) runs `scripts/gen.mjs`.

1. **Resolve the four files.** `forge-qa.yaml`, `forge-qa-console.yaml`, `forge-qa-manual.yaml`, `forge-qa-ext.yaml`, in that order. A file in `api/openapi/` wins; a file that is not seeded there yet is read from the frozen pack copy in `FORGEQA/spec/openapi/` (read-only). When the live file appears it replaces the pack copy and shows up as drift until `gen` runs.
2. **Merge.** Paths and components are unioned. When two files define the same method and path, the earlier file wins (the live `/readyz` in `forge-qa.yaml` over the frozen stub in `forge-qa-ext.yaml`). Two different definitions of the same component are an error.
3. **Normalise.** The specs are readable by humans but not valid OpenAPI as written, and orval stops on them. The normalised copy lives in memory and a temp file; the source files are never written. It
   - gives every operation an `operationId` (`getRunsByIdStages` for `GET /v1/runs/{id}/stages`) and a tag naming its resource (`/v1/queue/manual/*` is `manual`, `/v1/_debug/*` is `debug`, `/healthz`, `/readyz`, `/openapi.json` are `health`),
   - declares path parameters that only appear in the path template,
   - turns non-string and missing response descriptions into strings, and drops keys left over from malformed flow YAML,
   - adds `items: {}` to arrays without `items`, because orval would emit the invalid `zod.array()`,
   - files the primary success response under `200` (orval only emits a response schema for 200; the original status is recorded as `successStatus` in the manifest),
   - gives a success response that declares no schema an explicit "any JSON" schema, so every JSON operation has a `...Response` export that tightens by itself the day the spec gains a schema. The operations in `NON_JSON_OPERATIONS` (SSE, zip, CSV, redirects, object downloads) are left alone.
4. **Generate.** orval runs in zod mode with `mode: "tags"`, which writes one `src/generated/<resource>.ts`. Each operation yields up to five exports named after its id: `<id>Header`, `<id>Params`, `<id>QueryParams`, `<id>Body`, `<id>Response`.
5. **Manifest.** `src/generated/manifest.json` lists every operation with its resource, success status, and the exports it produced. The coverage test reads it.

orval keeps state for the life of its process: generating twice in one process renames constants (`...Max` becomes `...MaxOne`). Each generation therefore runs in its own child process, so the output depends on the spec alone.

### Pinned generator

orval is pinned to exactly `7.13.2` in the `pnpm-workspace.yaml` catalog, next to `yaml` (the parser). 7.14 and later declare `engines.node >=22.18`, and the workspace sets `engineStrict: true` while cloud runners default to Node 22.14, so a newer orval would fail `pnpm install` for every package. Bump the pin only when the runner Node does. Nothing under `src/` imports `orval` or `yaml`; ESLint enforces it.

### Hand-written layer

Generated files are never edited. Everything the spec cannot express sits on top:

| File | Purpose |
|---|---|
| `src/parse.ts` | `parse(schema, data)` returns `Result<T, ContractError>` and never throws. |
| `src/errors.ts` | `ErrorBodySchema`, the `{code, message}` body of every non-2xx response. A test compares it with `components.schemas.Error` in the merged spec. |
| `src/pagination.ts` | `pageSchema(item)` for the `{items[], nextCursor}` envelope, and `CursorSchema`. |
| `src/refine/cursor.ts` | A cursor is an opaque, URL-safe token of 1 to 1024 characters. |
| `src/refine/micros.ts` | Money is integer micros, non-negative and a safe integer, so it never loses precision as a JSON number. |
| `src/refine/run-detail.ts` | `StageResultSchema` and the run-detail refinement (below). |
| `src/<resource>.ts` | Subpath entry. Re-exports the generated module and adds the named domain schemas: `RunSchema`, `RunDetailSchema` (`/runs`), `ProjectSchema` (`/projects`), `ManualItemSchema` (`/manual`), `ProjectSkillSchema` (`/skills`), `TestAssetSchema` (`/library`). |

orval emits one schema per operation, not per component, so the named schemas are aliases of the matching operation response.

`RunDetailSchema` is the generated `GET /v1/runs/{id}` response intersected with `{ overall: string, stages?: StageResult[] }`. The spec marks `overall` optional and has no `stages`; the console needs `overall` on every run it reads and the stage rows from `pkg/common.StageResult`, so the refinement requires the first (a missing `overall` is a `ContractError` at path `overall`) and accepts the second.

### Subpath exports

| Import | Resolves to |
|---|---|
| `@forge-qa/contracts/parse`, `/errors`, `/pagination` | hand-written helpers |
| `@forge-qa/contracts/runs`, `/projects`, `/manual`, `/skills`, `/library` | `src/<resource>.ts`: generated module plus named schemas |
| `@forge-qa/contracts/<resource>` (every other resource: `tickets`, `voice`, `strategies`, ...) | `src/generated/<resource>.ts` |

## Using it

```ts
import { RunDetailSchema } from "@forge-qa/contracts/runs";
import { parse } from "@forge-qa/contracts/parse";

const run = await http.get(`/v1/runs/${id}`, RunDetailSchema); // Result<RunDetail, ApiError>
const checked = parse(RunDetailSchema, someJson);                // Result<RunDetail, ContractError>
if (!checked.ok) console.warn(checked.error.issues);             // [{ path: "stages.2.status", message, code }]
```

`ContractError` is `{ kind: "Contract", message, issues: [{ path, message, code }] }`. `path` is dotted (`overall`, `stages.0.status`) or `(root)`. Messages come from Zod and do not echo the rejected value, so a token in a body never reaches a log.

## Interfaces

| Kind | Name | Notes |
|---|---|---|
| Package | `@forge-qa/contracts/*` | Subpath exports above. |
| Command | `pnpm turbo run gen --filter=@forge-qa/contracts` | Regenerates `src/generated`. Turbo inputs: the four spec files in both locations. |
| Command | `pnpm --filter @forge-qa/contracts exec node scripts/gen.mjs --check` | Prints the drifted files and exits 1, or prints `contracts: no drift`. |
| Reads | `api/openapi/*.yaml`, `FORGEQA/spec/openapi/*.yaml` | Never written. |

## Failure modes

| What fails | What the system does | What the operator sees |
|---|---|---|
| The spec changed and `gen` was not run | `pnpm test` fails in `test/drift.test.ts` | `Generated contracts drifted from api/openapi:` followed by each file and `changed`, `missing` or `stale`. Run `gen` and commit. |
| A spec file is missing in both locations | `gen` exits 1 | `spec file not found: <live> or <frozen>` |
| Two files define the same component differently | `gen` exits 1 | `components.schemas.<name> conflicts with an earlier file` |
| A new operation has no schema export | `test/coverage.test.ts` fails | The `METHOD path` that has none. |
| The server sends a body the schema rejects | `parse` and the HTTP client return an error | `ContractError.issues` with the field path. |
| A later spec change breaks a hand-written alias | `pnpm typecheck` fails | The alias in `src/<resource>.ts` that no longer matches. |

## Observability

None at runtime: the package is pure parsing. It logs nothing; callers log `ContractError.issues` (paths and messages, never the body).

## Run and test locally

```bash
pnpm install
pnpm turbo run gen --filter=@forge-qa/contracts     # regenerate
pnpm --filter @forge-qa/contracts test              # parse, drift, coverage, import tests
pnpm --filter @forge-qa/contracts lint              # import restrictions + boundaries
```

Tests map to the acceptance criteria by name: `AC-1` (run-pass parses, 13 stages), `AC-2` (missing `overall`, never throws), `AC-3` (drift names the changed file, regeneration clears it), `AC-4` (path coverage and import restrictions). The run-pass fixture is `fixtures/data/run-pass.json` when the live fixtures are seeded, else the frozen copy in the pack; the stage rows are added by the test helper when the file has none.
