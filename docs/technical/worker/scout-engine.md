---
title: Scout engine
ticket: W-025
audience: technical
related: [P-017, P-018, P-014, A-015, A-021, K-001, W-009]
updated: 2026-10-07
---
# Scout engine

`pkg/lib/scout` reads a repository and proposes how to test it, so onboarding a project does not start with hand-written memory, areas, environments and test commands. It finds the facts a person would look up (languages, how the service runs, what its tests are, what it needs to run) and turns each into a proposal that a person applies per line in the console. A nightly run keeps memory current as the code changes and never applies anything.

## How it works

```mermaid
flowchart TD
  R[repos as fs.FS: local cache, sandbox mount or ScmFS] --> W[walk: skip ignored dirs and symlinks, time budget, file and depth limits]
  W --> D[detectors: manifests, Makefile, CI, README/AGENTS/CONTRIBUTING, Dockerfile and compose, OpenAPI, migrations, env examples, test roots, voice paths, service kinds]
  D --> S[signals: language:, framework:, testfw:, capability:, kind:, has:]
  D --> P[proposals: memory, area, environment, connector, test_command]
  S --> K[skill rules from tables.yaml]
  K --> P
  P --> X[diff against Existing: new, unchanged, conflict]
  X --> REP[Report: ScoutReport fields + services, diff, truncated]
  REP --> E{Engine}
  E -->|save| DB[(qa_scout_runs)]
  E -->|nightly only| M[Memory.Propose: status proposed]
  E -->|last| B[[scout.finished]]
```

`Scan(ctx, project, repos, opts) (Report, error)` does the work. A `Repo` carries a read-only `fs.FS`, so the scanner cannot write: pass `os.DirFS` over the repository cache or a read-only sandbox mount, or `ScmFS(ctx, scm, ref)` to scan a hosted repository through the connector (`ports.Scm.ListFiles` and `GetFile`, one call per directory or file). Several repositories are scanned into one report and their paths are prefixed with the repository name.

### What the scan finds

| Fact | Where it comes from | Report field |
|---|---|---|
| Languages, frameworks | `go.mod`, `package.json` (TypeScript when `tsconfig.json` or the `typescript` dependency exists), `pyproject.toml`, `requirements.txt`, `pom.xml`, `build.gradle`, and others; the framework is a dependency in `tables.yaml`. Indirect Go dependencies do not count. | `languages`, `frameworks` |
| CI files and their test steps | GitHub Actions, GitLab, Bitbucket Pipelines, Jenkinsfile, CircleCI, Azure, Drone, Travis, Cloud Build; shell lines under `run`, `script`, `commands` that match the test-command pattern | `ciFiles`, `ciTestSteps` |
| Makefile targets | `Makefile`, `GNUmakefile` and `*.mk` up to three levels deep; the target name picks a role (test, run, build, seed, lint) in preference order | `makeTargets` |
| Commands in documents | Fenced shell blocks under headings that match run, test, setup, start, develop or build in `README.md`, `AGENTS.md`, `CONTRIBUTING.md`; an unlabelled block counts only for lines that start like a command; an install line is role `setup`, never `run` | `runCommands`, `docCommands`, `docs` |
| Containers | `Dockerfile*` (and `EXPOSE`), compose files; each compose service gets capabilities from its image (`postgres` is `db`, `redis` is `redis`, `kafka`, `browser`, `sip`, `observability`, …) | `dockerfiles`, `composeFiles`, `composeServices` |
| OpenAPI | `openapi.*` and `swagger.*` files, or a YAML or JSON file under an `api`, `openapi` or `swagger` folder whose first 4 KB holds `openapi:` or `swagger:`; tags become areas | `openapiFiles` |
| Migrations | A non-empty directory named `migrations`, `migrate`, `alembic`, `flyway` | `migrations` |
| Env examples | `.env.example` and siblings. Variable names only; values are never read into the report. | `envExamples`, `envKeys` |
| Test roots | Directories named `test`, `tests`, `__tests__`, `spec`, `e2e`, `integration`, plus the first two path segments of colocated test files (`*_test.go`, `*.test.ts`, `test_*.py`, `*Test.java`); the frameworks per root come from file patterns and the owning service's dependencies | `testRoots`, `testRootDetails` |
| Voice paths | A whole word `sip`, `rtp`, `twoway`, `voice`, `ivr`, `telephony`, `dtmf`, `pbx` in a path, a voice dependency in a manifest, a `sip` compose image. Test, docs, example and fixture paths never count. | `voicePaths` |
| Service kinds | One service per repository root and per `services/*` or `apps/*` folder with a manifest. Kinds: `api` (HTTP framework or OpenAPI file), `ui` (UI framework, `index.html`, `App.*`), `consumer` (a `consumer`, `subscriber`, `listener` or `stream` path **and** a message-broker dependency or compose service), `worker`, `logger` (a directory or module named `logger`, `logging`, `sink`), `voice` | `services[].kinds` |

### Proposals

Each proposal is `{kind, section?, body, confidence}` in the `ScoutProposal` shape of `schemas/scout-report.json`.

| Kind | Content |
|---|---|
| `memory` / `purpose` | The first descriptive paragraph of the README |
| `memory` / `services` | One line per service: name, kinds, languages and frameworks, ports, path |
| `memory` / `build_run` | One command: the Makefile `run` target (`make run`), else the shallowest compose file (`docker compose up`), else the first run command in the documents. Never invented. |
| `memory` / `test_commands` and `test_command` | From the first source that has any: Makefile `test` target (`make test`, plus `test-integration`, `e2e`), then CI test steps, then documents, then toolchain defaults (`npm test` when `package.json` has a test script, `go test ./...`, `pytest`) |
| `memory` / `seed`, `observe`, `environments`, `voice` | `make seed` and seed scripts; observability services in compose; the environment line; voice paths (only when found) |
| `environment` | `local-compose` from the shallowest compose file, with its capabilities |
| `area` | Top-level directories (children of `cmd`, `internal`, `pkg`, `apps`, `services`, `packages`, `src`, `lib`) and OpenAPI tags |
| `connector` | `scm: github` from the repository remotes; `jira: <KEY>` from the most frequent ticket key in recent commit subjects |
| `skill` | Every skill rule whose signals hold, for example `gotest-unit` for `testfw:gotest`, `redis-inject` for `capability:redis`. `playwright-ui` needs `kind:ui` and `twoway-voice-e2e` needs `has:voice`, so a logger service is never offered a browser or SIP skill. `skillReasons` says why each fired. |

Skill rules, framework dependencies, compose image tokens, voice words and the other detection tables are data in `pkg/lib/scout/tables.yaml` (embedded; `Options.Tables` replaces them). Adding a framework or a skill recommendation is an edit there, not in Go.

### Diff against the project

`Options.Existing` carries what the project already has: active and proposed `MEMORY` entries (retired and stale ones are ignored), area, environment, connector and skill names, and test commands. Every proposal is compared:

| State | Meaning | In `proposals[]` |
|---|---|---|
| `new` | The project does not have it | yes |
| `unchanged` | The project already has the same fact (case, spacing, backticks, list markers and a closing period do not matter) | no |
| `conflict` | A different value for a single-valued setting: `build_run` or `purpose` with another body, a service or environment line with the same name but other text, `scm:` or `jira:` with another value | yes |

`Report.Diff` lists every proposal with its state; a conflict carries `proposed` and `current`, so the console shows both texts.

### Modes, budget and truncation

| Mode | Used by | Default budget | Applies proposals |
|---|---|---|---|
| `setup` | Setup wizard (A-021), synchronous | 60 s | no, the report goes back to the wizard |
| `on_demand` | A person's request through the scout API (A-015); the worker calls `Engine.Run` | 10 min | no |
| `nightly` | Schedule of kind `scout`, only when `scout.nightly` is true | 10 min | **never**; it stores `proposed` memory entries |

`Options.TimeBudget` overrides the default. When the budget runs out, or the walk reaches 10 000 listed files or depth 12, `Scan` returns what it has with `truncated: true` and `truncatedReason` (`time_budget`, `file_limit`, `depth`); it is not an error. `Options.Full` raises the limits to 200 000 files and depth 32; the time budget always applies. A cancelled context returns `ctx.Err()`.

### Engine

`Engine.Run(ctx, Request)` runs a scan and records the outcome in this order: save the run, in nightly mode store the memory proposals, publish `scout.finished` (`scoutRunId`, `projectId`, `proposalCount`). The event is last, so a subscriber can read the saved run. Nightly mode needs `Request.Config.Nightly`; otherwise `ErrNightlyDisabled` is returned before any scan.

The nightly path is propose-only by construction. The engine holds a `Proposer` (one method, `Propose`; `ports.Memory` and `memory.Engine` satisfy it), so it cannot confirm, retire or edit an entry. Entries get status `proposed` and source `scout`, and are not injected into prompts until a person confirms them. A second nightly run that is given the proposed entries in `Existing.Memory` finds them `unchanged` and proposes nothing again.

## Interfaces

| Kind | Name | Notes |
|---|---|---|
| Go | `scout.Scan(ctx, project, repos, opts) (Report, error)` | Pure: reads `fs.FS`, writes nothing |
| Go | `scout.ScmFS(ctx, scm, ref) fs.FS` | Adapts `ports.Scm` (or any `ScmReader`) to a read-only file system |
| Go | `scout.Engine`, `Request`, `Result` | Scan, save, propose (nightly), announce |
| Go | `Report.Docs` | README, AGENTS.md, CONTRIBUTING and top-level `docs/*.md`; the caller hands them to the memory engine's onboarding import (`memory.Engine.Onboard`) |
| Go | `scout.Store`, `scout.DBStore` | `DBStore` inserts into `qa_scout_runs` under the project's tenant; the model validates the report against `scout-report.json` |
| Bus | `com.forgeqa.scout.finished` | Published by `qa-worker`; no new event type. The request event for on-demand runs is not in the catalog yet; A-015 adds it with its publisher. |
| Data | `Report` | Embeds `common.ScoutReport`; the extra fields (`mode`, `truncated`, `truncatedReason`, `filesListed`, `services`, `composeServices`, `testRootDetails`, `ciTestSteps`, `docCommands`, `docs`, `envKeys`, `signals`, `skillReasons`, `diff`) are allowed by the schema |

No API route, no migration and no config key is added: the routes belong to A-015 and A-021, `qa_scout_runs` exists in `db/migrations`, and `scout.nightly` exists in `CONFIG-KEYS.md`.

## Failure modes

| What fails | What the system does | What the operator sees |
|---|---|---|
| Time budget, file limit or depth limit reached | Partial report | `truncated: true` with the reason; the console offers a full scan |
| A directory or file cannot be read | It is skipped | The fact is missing from the report |
| A file is not valid YAML or JSON | The file is still listed; its details are skipped | A compose file without services, an OpenAPI file without tags |
| No repositories, or a repository without a file system | `ErrNoRepos`, `ErrInvalidRepo` | Error from the call |
| Nightly requested with `scout.nightly` off | `ErrNightlyDisabled`, nothing scanned | Error from the call |
| Saving the run fails | The run stops; nothing is proposed or announced | Error `scout: save run` |
| `Propose` fails | The run stops after the saved run; the event is not published | Error `scout: propose memory` |

## Observability

The package logs nothing and reads no secrets: env example files yield variable names, never values, and the report holds paths, names and commands only. The caller owns spans and metrics. `scout.finished` carries the counts.

## Run and test locally

```bash
go test ./pkg/lib/scout/...
go test -tags integration ./pkg/lib/scout/...
```

The `integration` tag adds the six-fixture suite, the detection-table checks, the diff states, the nightly propose-only run, the time-budget cases and a `qa_scout_runs` insert through `dbtest` (compose Postgres with `make schema` applied). The six systems under test are in `pkg/lib/scout/testdata/fixtures/` (`web-app`, `api-service`, `go-service`, `logger-service`, `voice-mock`, `python-service`), shaped after `FORGEQA/spec/FIXTURES.md`.
