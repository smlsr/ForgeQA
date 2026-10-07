---
title: S03 impact analysis and area tagging
ticket: W-006
audience: technical
related: [W-001, W-011, W-020, P-003, P-018]
updated: 2026-10-07
---
# S03 impact analysis and area tagging

Stage S03 answers "what can this change affect, and which product areas does it belong to?". Planning, the applicability engine (S05a) and S10's API gate read the answer, so it has to come from the code and the diff, not from a guess. The work is split in two packages:

- `pkg/lib/code` indexes a repository: symbols, call sites and imports for Go, TypeScript, JavaScript, Python and Java, a call and import graph that can be walked to a depth, a per-commit cache in the object store, a ripgrep wrapper, and an optional remote symbol service. `Engine` serves an index as the `ports.CodeIndex` port.
- `pkg/lib/stages/s03impact` is the stage. It finds seeds, maps the diff to symbols, walks the graph, diffs OpenAPI documents, reads schema, config, integration, route and voice signals, tags areas and writes the bundle.

## How it works

```mermaid
flowchart TD
  T[ticket text] --> R[regex seeds: files, symbols, endpoints, tables]
  R --> Q{fewer than 5 seeds?}
  Q -->|yes, Models present| M[qa-planner extracts seeds]
  Q -->|no| S[seeds]
  M --> S
  W[Source.Open: head tree, merge base, patch] --> I[symbol index at commit, cached]
  W --> P[ParsePatch: changed files and lines]
  P --> CS[changed lines to innermost symbols]
  S --> RS[seeds that exist in the repo]
  CS --> G[graph walk: callers and importers, depth 2]
  RS --> G
  G --> IMP[ImpactSet]
  P --> OA[OpenAPI base vs head: oasdiff or built-in]
  P --> SC[schema, config keys]
  G --> DET[integrations, routes, voice, services, shared modules]
  OA --> IMP
  SC --> IMP
  DET --> IMP
  IMP --> AR[area rules]
  AR -->|unmatched areas| AM[qa-planner tags]
  AR --> TAGS[AreaTags: applied, proposed]
  AM --> TAGS
  TAGS --> L[tracker: add area:slug labels, components]
  IMP --> B[bundle 03-impact.json]
  TAGS --> B2[bundle 03-areas.json]
```

### Workspace and diff

`Options.Source` opens the repository of the run. `GitSource` reads a checkout the worker already made and runs `git merge-base <base> HEAD`, then `git diff -M --unified=0` from the merge base. `BaseRef` defaults to `origin/HEAD`, then `main`. A run with no branch, commit, PR id or PR URL has no diff: `diffAvailable` is false and the impact set is built from the ticket seeds alone. A source can also return only a list of changed names (`Workspace.Files`, for an SCM that does not return patches); every symbol of those files then counts as changed.

`ParsePatch` reads any unified diff into one `FilePatch` per path (status A, M, D or R, the changed line ranges of the new side, the added and removed lines). A removed line that begins with dashes, such as a SQL comment, is content, not a header.

### Seeds

Seeds come from the summary, why, what, notes, acceptance criteria and technical details.

| Seed | Found by |
|---|---|
| file | a path or file name with a known extension |
| symbol | backticked identifiers, `Name()` calls, CamelCase and snake_case words |
| endpoint | `METHOD /path` and bare `/api/...`, `/v1/...` paths |
| table | `table orders`, `orders table`, `qa_*`, SQL verbs followed by a name |

When the regular expressions find fewer than five seeds and a Models port exists, `qa-planner` is asked for files, symbols, endpoints and tables (JSON). Five or more seeds skip the model call. A model that fails or answers something that is not JSON changes nothing; only a budget stop ends the stage.

A seed counts only when it exists: a file in the head tree, a symbol the index defines (at most five definitions, names of three characters or more), and, for an endpoint, every code file that contains the literal part of its path (found with ripgrep when `Workspace.Dir` is set and `rg` runs, with a Go search otherwise).

### Symbols and the graph

The index maps every call site to the innermost symbol that contains it, so a changed line reaches the function it sits in and a function reaches the functions that call it. The call graph is by name: two definitions called `Total` share their callers. That over-approximates and never misses a caller it can see. A function passed as an argument (a handler registered on a router) counts as a reference in Go. Dynamic dispatch, reflection and generated code are invisible to it; `code.Remote` is the seam for a service that sees them (Serena or CodeGraph behind an MCP connector).

The walk goes `Depth` hops (default 2) over two relations:

- symbols to their callers, so a changed handler brings its callers and theirs;
- files to the files that import them. Go imports resolve through the `go.mod` module path to a package directory, so every file of a changed package has the importers of the package. TypeScript and JavaScript resolve relative specifiers (extension and `index` probing), Python resolves dotted and relative modules, Java resolves class paths.

`ImpactSet.Files` is the changed files, the seed files and everything the walk reached. `Symbols` is the changed symbols, the seed symbols and their callers, written `Container.Name` for members.

### Parsers

`code.DefaultParser` is chosen at build time.

| Build | Go | TypeScript, JavaScript, Python, Java |
|---|---|---|
| default | `go/parser` | lexical parser: definitions, calls and imports found line by line, JSX tags count as calls |
| `-tags integration` with cgo | tree-sitter (`smacker/go-tree-sitter`) | tree-sitter (`typescript` and `tsx` grammars by extension) |

Both satisfy `code.Parser` and return the same `FileIndex`, and the language tests run against both. The default build never compiles C. The parser's `Version()` is part of the cache key.

### Cache

`code.Indexer.Load(commit, fs)` reads `code-index/<project>/<sha256(commit + parser version)>.json` from the object store and, on a miss, builds the index and writes it. An empty commit or a missing store skips the cache. A cache failure never fails the stage; it is logged. A warm run reads one object and parses nothing. A corrupt entry is rebuilt.

### OpenAPI

Discovery looks in the head tree for `openapi.{yaml,yml,json}`, `swagger.*`, any yaml or json under an `api` directory, and the files in `ProjectConfig.OpenAPI`. A candidate must carry an `openapi` or `swagger` key. Only documents that the diff touched are compared: head from the tree, base from `git show <merge-base>:<path>` (a renamed spec reads its old path). A new spec adds all its operations, a deleted one removes all of them.

Two differs satisfy `APIDiffer`:

- `OasdiffCLI` runs the `oasdiff` binary pinned in `versions.yaml` (`oasdiff changelog` and `oasdiff diff`, JSON). Error level (3) is breaking, so is any removed response property.
- `BuiltinDiffer` compares the documents in Go with local `$ref` values expanded.

The stage uses `Options.APIDiffer` when set, `oasdiff` when its binary runs, and the built-in differ otherwise. Both give the same answer for every case in the test table.

| Change in an operation | Result |
|---|---|
| operation only in head | `added` |
| operation only in base | `removed` (and `apiBreaking`) |
| any difference that is not listed below | `changed` |
| response code removed | `breaking` |
| response property removed (required or optional) or retyped | `breaking` |
| new required parameter, parameter that became required or retyped | `breaking` |
| request property that became required, new required request property, retyped, required request body added | `breaking` |

`Output.APIBreaking` is true when any operation is `breaking` or `removed`; S10 reads it for the `apiBreaking` gate. The ticket text says `modified`; `schemas/stage-S03.json` has `changed` for the same state, so that is what S03 writes.

Operation tags (base and head) feed the area rules. When the repository holds no spec and `Options.EnvURL` and `Fetch` are set, the stage reads `<env>/openapi.json` and uses it for the tags of the operations a ticket names; it does not diff it.

### Other signals

| Field | How |
|---|---|
| `schemaEntities` | tables in changed `*.sql` and `migrations/` files (`CREATE`, `ALTER`, `DROP`, `TRUNCATE`, `CREATE INDEX ... ON`), messages, enums and services of changed `.proto` files, types of changed `.graphql` files, and ORM models: the changed structs and classes of files that carry gorm tags, `TableName()`, JPA, SQLAlchemy or TypeORM markers, plus the `TableName()` value. A ticket table that a migration or `TableName()` declares is added too. |
| `configKeys` | changed lines of `*.env.example`, Helm `values*.yaml`, Terraform `*.tf` and `*.tfvars`, and `flags.*`/`feature-flags*` files |
| `integrations` | outbound client patterns in impacted source files: `http`, `grpc`, `kafka`, `redis`, `sip`, `tts` |
| `uiRoutes` | `<Route path element>` and `{path, element}` entries whose component file is impacted, or whose route table file was edited; file routes under `pages/` and `app/` in a Next.js app (a `next.config` file or a `next` dependency) |
| `voiceSurfaces` | impacted files that match `ProjectConfig.Voice.Paths` (globs, or a directory prefix) |
| `sharedModules` | the directories of touched files that match `pkg/common/**`, `pkg/lib/**`, `pkg/util/**` or `Options.SharedModuleGlobs` |
| `services` | `<x>` of impacted files under `cmd/<x>`, `services/<x>`, `apps/<x>` or `svc/<x>` |

## Area tagging

Rules come from `Options.Areas` (the composition root supplies the `qa_areas` rows with `RuleFromJSON`) or, when it is nil, from `.forge/qa/areas.yaml` in the head tree. A rule has `pathGlobs` (also written `path` or `paths`), `symbolPrefixes`, `openapiTags` and `keywords`.

| Match | Facts looked at | Confidence |
|---|---|---|
| path glob | changed files and seed files | 1.0 |
| symbol prefix | impacted symbols, qualified and bare | 1.0 |
| OpenAPI tag | tags of the touched operations | 1.0 |
| keyword only | ticket text, whole words, case-insensitive | 0.7 |

Rule tags have source `rule`. Areas no rule matched go to `qa-planner` with the area list, the ticket and the top 40 impacted files and symbols. A tag it returns for a known slug is `applied` at 0.6 or more and `proposed` below (source `model`). Slugs it invents are dropped. Without a Models port, or when the model fails, only the rules apply.

Side effects, for the ticket's tracker key: `SetLabels(add: area:<slug>)` for every applied tag (labels are only added, never removed) and, for a slug in `Options.Components`, `SetFields({components})`. Writes are idempotent. `Options.DryRun` logs them as would-write.

## Interfaces

```go
st, err := s03impact.New(s03impact.Options{
    Source: s03impact.GitSource{Dir: checkout, BaseRef: "origin/Main"},
    Areas:  loadAreas,                  // optional; default .forge/qa/areas.yaml
    Components: map[string]string{"billing": "Billing API"},
})
```

`Stage.Run` returns `s03impact.Output`: the P-003 `common.ImpactOutput` (`impact`, `areas`) plus `diffAvailable`, `apiBreaking`, `seeds` and `warnings`. `schemas/stage-S03.json` allows the extra properties and every test validates the output against it. The bundle gets `03-impact.json` (impact, flags, seeds, warnings) and `03-areas.json` (`applied`, `proposed`).

`code.NewEngine(index, commit, remote)` implements `ports.CodeIndex`: `Symbols`, `References` (local callers, then the remote's) and `Impact` (seeds are indexed paths or symbol names; a negative depth is `ErrInvalid`).

## Data and config

No table, bus event or config key is added. `ProjectConfig.OpenAPI` and `ProjectConfig.Voice.Paths` are read. `Options.SharedModuleGlobs` carries the `sharedModuleGlobs` setting until the composition root exposes it as a config key.

## Failure modes

| Failure | What happens |
|---|---|
| repository cannot be opened or `git` fails | the stage fails with the error |
| a file does not parse | it is skipped; the index still builds |
| a spec does not parse or oasdiff fails | a warning in `warnings`; the other specs and signals stand |
| cache read or write fails | logged; the index is built |
| model call fails or answers badly | no model seeds or tags; rules and regex seeds stand |
| budget exceeded on a model call | the stage returns `ErrBudgetExceeded` |
| tracker write fails | the stage fails; a rerun repeats the same idempotent writes |
| call graph names collide | extra callers appear; none is lost |
| no diff | `diffAvailable` is false; impact comes from seeds |

## Observability

One `s03 impact computed` line per run with `diff_available`, counts of files, symbols and operations, `api_breaking`, applied and proposed areas and whether the index came from the cache. Model spend is returned as the stage cost. No file contents, prompt or completion text is logged.

## How to run it

```bash
go test ./pkg/lib/code/... ./pkg/lib/stages/s03impact/...                    # parsers: Go AST and lexical
go test -tags integration ./pkg/lib/code/... ./pkg/lib/stages/s03impact/...  # tree-sitter, oasdiff
PATH=/path/to/oasdiff-dir:$PATH go test -tags integration -run oasdiff ./pkg/lib/stages/s03impact/
images/qa-worker/code-tools/check.sh                                        # inside the qa-worker image
```

The integration tests need cgo and a C compiler. The oasdiff tests skip when the binary is not on `PATH` (or `OASDIFF_BIN`); the qa-worker image has it at the version pinned in `versions.yaml`. `check.sh` verifies `oasdiff`, `rg`, `git` and the five grammars in `/opt/tree-sitter/GRAMMARS`.

Cold analysis of a 50,000 line generated repository takes under a second in the default build; a warm run reads the cached index.
