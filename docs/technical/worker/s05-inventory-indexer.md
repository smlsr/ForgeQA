---
title: S05 inventory indexer
ticket: W-009
audience: technical
related: [W-001, W-010, W-020, A-017, P-007]
updated: 2026-10-07
---
# S05 inventory indexer

Reuse, regression selection and the inventory screen all need to know which tests exist in the repository under test: their framework, kind, areas, acceptance criteria, the symbols they touch and how they behaved in earlier runs. The inventory indexer builds that list. It is two packages:

- `pkg/lib/inventory` is the indexer: framework detection, test parsing, flake scores, persistence and the per-commit cache. It has no dependency on the pipeline.
- `pkg/lib/stages/s05inventory` (`indexer.go`, `requested.go`) is the indexing half of stage S05. The `Indexer` feeds `inventory.Builder` from a run or from the bus request `com.forgeqa.inventory.requested`. The decision half of S05 (library-first reuse, regression selection) reads the index and lives in the same package under W-010.

## How it works

```mermaid
flowchart TD
  T[run, or bus com.forgeqa.inventory.requested] --> I[Indexer.IndexRun / HandleRequested]
  I --> B[Builder.BuildRequest]
  B --> C{cached index for ref?}
  C -->|yes| R[reuse it, nothing to parse]
  C -->|no| L{latest cached commit?}
  L -->|yes| D[changed files: argument or Scm.Diff] --> P2[parse only the changed test files]
  L -->|no| W[walk the repository] --> P1[parse every test file]
  P1 --> E[entries]
  P2 --> E
  R --> E
  E --> H[junit history: median duration, last results, flake score]
  H --> S[(qa_inventory_files, qa_inventory_ac_map)]
  H --> O[(object store qa/tenant/project/inventory/commit.json)]
```

### Build

`Builder.Build(ctx, project, ref, changedFiles)` indexes `ref`, which should be an immutable commit id (the cache key carries it; `Options.ResolveRef` turns a branch into a commit). `BuildRequest` adds `Full` (ignore the cache) and `TicketRef`.

1. **Base.** Unless `Full`, the index cached for `ref` itself is the base; otherwise the index named by `qa/{tenant}/{project}/inventory/latest.json`. With no cache (no object store, or nothing cached yet) the whole repository is walked.
2. **Changed files.** `changedFiles` when the caller knows them (a non-nil slice, possibly empty), else `Scm.Diff(base, ref)` (renames count both paths), else the whole repository. A changed test file is parsed again. A changed config file (`package.json`, `go.mod`, `pytest.ini`, `vitest.config.*`, ...) invalidates the framework detection of its directory, so the test files below it are parsed again. Files under `node_modules`, `vendor`, `dist` and similar are never indexed. A deleted file drops its entries, its `qa_inventory_files` row and its AC links.
3. **Entries.** Every other entry comes from the base unchanged.
4. **History.** Median duration, last results and the flake score of every entry are recomputed from the junit history on every build, because they depend on runs, not on the commit.
5. **Persist and cache.** The files are upserted, removed files are deleted, then the index is written under the commit key and the `latest` pointer moves. A failure in the store or the cache fails the build, so a retry starts clean.

### Frameworks

`detectDir` reads the config files directly under a directory (one listing, then only the files it needs). A test file takes the frameworks of the nearest ancestor directory that declares any.

| Framework | Declared by | Test files |
|---|---|---|
| `gotest` | `go.mod`, any `_test.go` | `*_test.go` |
| `vitest` | `vitest` dependency, `vitest.config.*` | `*.test.*`, `*.spec.*` |
| `jest` | `jest`, `ts-jest` dependency, `jest.config.*`, or `expect()` globals | `*.test.*`, `*.spec.*` |
| `playwright` | `@playwright/test` dependency, `playwright.config.*` | `*.spec.*` |
| `cypress` | `cypress` dependency, `cypress.config.*` | `*.cy.*` |
| `k6` | a script that runs `k6`, `k6/*` imports | `*.k6.js`, files under `k6/` |
| `pytest` | `pytest.ini`, `conftest.py`, `[tool.pytest]`, a `pytest` requirement | `test_*.py`, `*_test.py` |
| `junit` | `junit` in `pom.xml` or `build.gradle*` | `*Test.java`, `*Tests.java`, `*IT.java` |
| `promptfoo` | `promptfoo` dependency, `promptfooconfig.*` | `promptfooconfig.yaml` |
| `nodetest` | `import ... from "node:test"` | `*.test.js` |

The imports of the file decide first (`vitest`, `@playwright/test`, `cypress`, `k6/http`, `node:test`, `pytest`, `org.junit`), then the language, then the package's frameworks. A package with Vitest and Playwright gives Playwright to specs under `e2e`, `playwright` or `ui` paths and imports decide the rest.

### Parsing

The default parser (`inventory.NewParser`) is a lexical scanner for Go, JavaScript, TypeScript, Python and Java, plus promptfoo YAML. It knows strings, comments and bracket nesting, so a `}` inside a string or comment does not end a test body. Go entries are `Test`, `Fuzz` and `Benchmark` functions; JavaScript entries are `test`, `it`, `specify` calls including `.skip`, `.only`, `.each`, `.fixme` and `test.describe.serial`, named with the enclosing `describe` titles joined by ` > `; Python entries are `test*` functions and methods (`Class::test`); Java entries are methods annotated `@Test`, `@ParameterizedTest`, `@RepeatedTest` or `@TestFactory`; promptfoo entries are the items of `tests:`. A k6 script with no test calls becomes one entry named after the file.

The scanner sits behind the `Parser` interface (`Parse(file, src) (Parsed, error)`). Config's `Parser` replaces it, for example with a tree-sitter implementation (see Decisions in `tasks/W-009/PLAN.md`: the binding is a cgo dependency that needs a `go.mod` change outside this ticket's locks). A file that fails to parse is logged and skipped; it does not fail the build.

### Entry fields

| Field | Source |
|---|---|
| `file`, `name`, `line` | parser |
| `framework` | detection above |
| `kind` | `@kind` annotation, then framework (k6 `perf`, promptfoo `ai`, Playwright and Cypress `e2e`), then build tags and `@tag` words that are kinds (`//go:build integration`), then directories (`integration`, `redis`, `postgres`, `kafka`, `e2e`, `api`, `contract`, `perf`, `security`, `a11y`, `visual`, `voice`, `ai`, `eval`, nearest first), then file name tokens (`orders.integration.test.ts`, `cache_e2e_test.go`), else `unit`. Go benchmarks are `perf`. |
| `tags` | `@tag a b`, pytest marks, JUnit `@Tag`, Go build tags, `ui` for Playwright |
| `areas` | `@area a, b` plus the project's area rules (`pathGlobs`, `**` crosses directories) |
| `acRefs` | `@ac AC-3` (also `@ac AC-1, AC-2`), `[AC-3]`, `AC-3:` in the name, the comments above, on the line of, or inside the test; Python docstrings count |
| `ticket` | `@ticket FQA-12` on the test or in the header comment of the file |
| `symbolsReferenced` | the non-framework imports, plus the call sites in the body that the code index defines (`CodeIndex.Symbols`); without a code index, imports only |
| `durationP50Ms`, `lastResults`, `flakeScore`, `flakeRisk` | junit history |

### Flake scores

The history is the junit documents of the last 20 runs that stored an artifact of kind `junit` (`ArtifactHistory` over `GormArtifactLister` and the object store). Within one run a test is **flaky** when it failed and a later attempt passed (several `testcase` elements with one name, as gotestsum and pytest-rerunfailures write them) or when the document carries a `flakyFailure` or `flakyError` child (Surefire). It **fails** when the last attempt failed, **passes** otherwise, and a skipped test is skipped.

`flakeScore` is the flaky runs divided by the runs of the window in which the test appears: a test that failed then passed in 6 of 20 runs scores 0.3. An entry is flagged (`flakeRisk`, and listed in `Index.Flaky`) when its score is above `thresholds.flakeScoreRisk` (default 0.2). `qa_inventory_files.flake_score` is the worst score of the file. A junit document that cannot be parsed fails the build: a silently wrong flake score would hide a flaky test from S10.

A junit test is matched to an entry by name (the full name, or the part after ` > `, `::` or `/`), and a `classname` breaks ties between tests with one name.

### Persistence

`GormStore` upserts `qa_inventory_files` by `(project_id, path)`: `kind`, `flake_score` and `last_seen_at` are updated and the id stays, so links made through the API remain valid. The file `kind` is the most common kind of its entries. `qa_inventory_ac_map` gets one row per acceptance criterion of a file; `ticket_ref` is the `@ticket` annotation, else the run's ticket when the file changed in this ref (the changed files are known: passed in or taken from the diff). A file with neither gets no link. Rows are only added, never removed, except when the file itself is removed.

### Bus request

`Indexer.HandleRequested` is the handler of `com.forgeqa.inventory.requested`. Data: `projectId` (required), `ref`, `full`, `changedFiles`, `ticketRef`. `Indexer.Register(subscriber)` subscribes it and fails with `bus.ErrUnknownType` until A-017 adds the type to the catalog; the constant `s05inventory.TypeInventoryRequested` carries the name meanwhile. A request without `ref` needs `Options.ResolveRef` to name the commit.

## Interfaces

| Kind | Name | Notes |
|---|---|---|
| Go | `inventory.New(Config) (*Builder, error)` | `Source` and `Store` are required. `Cache`, `History`, `Parser`, `CodeIndex`, `Areas`, `FlakeScoreRisk`, `Diff`, `Clock`, `Logger` are optional. |
| Go | `Builder.Build(ctx, Project, ref, changedFiles) (Result, error)` | `Result.Index` is what the cache holds; `Result.Stats` says how many files were parsed, removed, and whether the cache answered. |
| Go | `inventory.FromScm`, `FromFS` | Adapters for a connector and for a folder. |
| Go | `inventory.Store` | `Upsert`, `Remove`. `NewMemStore`, `NewGormStore`. |
| Go | `inventory.History` | `Recent(ctx, project, runs)`. `ArtifactHistory{Lister, Store}`, `GormArtifactLister`. |
| Go | `s05inventory.New(ports.Deps, Options) (*Indexer, error)` | Uses `Scm`, `ObjectStore` and `CodeIndex` of the deps. |
| Go | `Indexer.Build`, `IndexRun`, `HandleRequested`, `Register` | `IndexRun` indexes the commit of the run's `Ref` (the branch when there is no commit). |
| Go | `s05inventory.TenantFromDB(db)` | Tenant lookup over `qa_projects`. |
| Object store | `qa/{tenant}/{project}/inventory/{commit}.json`, `.../latest.json` | The `Index` JSON and the pointer to the newest commit. |

## Data

No migration. Tables written: `qa_inventory_files`, `qa_inventory_ac_map`. Tables read: `qa_artifacts` joined to `qa_runs` (kind `junit`), `qa_projects` (tenant). Every database call runs inside `db.WithSystem` for the project.

## Configuration

No new keys. `thresholds.flakeScoreRisk` (default 0.2) sets the flag; the area rules come from the project's areas.

## Failure modes

| What fails | What the system does | What the operator sees |
|---|---|---|
| Cached index unreadable | It is ignored and the build goes on from the previous base or from scratch | warning `inventory cache entry is unreadable, ignored` |
| SCM diff fails | The whole repository is indexed | warning `diff failed, indexing the whole repository` |
| Code index unavailable | Symbols are limited to imports | warning `code index unavailable` |
| A test file does not parse | The file is skipped | warning `test file skipped, it did not parse` |
| junit history unreadable | The build fails, nothing is stored | error `inventory: junit history of <project>` |
| Store or cache write fails | The build fails; the next build starts from the old cache | error naming the table or key |
| Request without a ref | The handler returns an error; the subscriber retries, then drops it | `s05inventory: no ref to index` |

## Observability

One structured line per build (`service`, `module=inventory`, `project_id`, `commit`, `incremental`, `parsed`, `removed`, `entries`, `flaky`). It never logs source text, test bodies or junit content.

## Run and test locally

```bash
go test ./pkg/lib/inventory/... ./pkg/lib/stages/s05inventory/...
go test -tags integration ./pkg/lib/inventory/... ./pkg/lib/stages/s05inventory/...   # needs the compose Postgres (make schema)
```

`pkg/lib/inventory/testdata/mono` holds one small repository per framework (Go, Vitest and Playwright, pytest, JUnit, Cypress, k6, promptfoo, node:test, Jest). The integration run also indexes the six systems under `fixtures/qa` and checks the 30 s and 5 s budgets.
