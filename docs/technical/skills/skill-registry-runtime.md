---
title: Skill registry and runtime
ticket: K-001
audience: technical
related: [K-013, P-017, P-018, A-001, A-005, W-026]
updated: 2026-10-07
---
# Skill registry and runtime

A skill is data: a folder with a manifest, a guide and templates. `pkg/lib/skills` is the code that makes those folders usable. It loads and validates every folder, syncs the catalog to `qa_skills`, answers which skills a project may use, renders authoring material, executes a skill in a sandbox, runs its self-test, installs imported and learned skills, and refuses any skill a run must not use. Nothing in the code names a skill.

## How it works

```mermaid
flowchart TD
  F[skills/&lt;key&gt;/skill.yaml + SKILL.md] --> L[Registry.Load<br/>schema, key, sections, digest]
  L --> S[Registry.Sync<br/>qa_skills platform rows]
  S --> P[ForProject<br/>catalog ∩ qa_project_skills]
  P --> A[Runtime.Author<br/>render templates]
  P --> G{Q8 guard}
  G -- enabled and proves an applicable kind --> D{digest = catalog row?}
  G -- otherwise --> N[ErrNotApplicable<br/>integrity note, no sandbox]
  D -- yes --> X[Runtime.Execute<br/>sh -c in the sandbox]
  D -- no --> T[ErrDigestMismatch]
  X --> E[evidenceRules<br/>required missing -> ErrEvidenceMissing]
  E --> R[SuiteResult + Report]
```

### Loading

`Registry.Load(dirs...)` reads `<dir>/<key>/skill.yaml` for every folder that has one (a folder without it, such as `skills/roles`, is not a skill). Each folder must pass four checks, and `Load` reports every failure at once and registers nothing when any fails:

| Check | Failure names |
|---|---|
| `skill.yaml` validates against `schemas/skill.json` (unknown runner, missing field, bad enum), then decodes with unknown fields refused | the file and the JSON pointer, for example `skills/x/skill.yaml: /execution/runner: value must be one of ...` |
| `key` equals the folder name | `/key` |
| `SKILL.md` has the six sections and each has a body | `SKILL.md section "Anti-patterns"` |
| No other folder declares the same key | both folder paths |

The six sections are When to use, Setup, Pattern, What to assert, Anti-patterns and Example. The built-in guides do not all use those exact headings, so a section is present when any of these holds: a heading matches the section (`## Anti-patterns`; `## Author` and `## How to use it` count as both Setup and Pattern; `## Assert` counts as What to assert); for When to use, the introduction says "Use when" or "Use this skill"; for What to assert, a line of the guide starts with "Assert"; for Example, the skill has a non-empty `examples/` folder. Headings inside code fences are ignored and a heading with an empty body does not count. Anti-patterns has no alias: it must be a heading.

The folder digest is `sha256:` over the relative path and content hash of every regular file, in path order, skipping `.git`, `node_modules` and `__pycache__`.

### Catalog sync

`Registry.Sync` (`Boot` is `Load` then `Sync`) writes one `qa_skills` row per bundled skill with `skill_key`, `version`, `maturity`, `manifest`, `source_digest` and `origin=bundled`. Platform rows have `project_id NULL` and are writable only by the table owner (`005_rls.sql`), so `DBStore` takes an `OwnerFunc` for them. Maturity belongs to the learning engine once a skill is in the catalog: at the same version a row keeps its maturity, a new version takes the manifest's, and `deprecated` is never reverted by a sync.

### Per-project enabled set

`ForProject(ctx, projectID)` returns the catalog skills the project has enabled in `qa_project_skills` at the version it pinned, sorted by key. A pin at another version than the catalog's is skipped (and logged) until the project pins again; a deprecated skill is never returned; an imported or learned skill appears only for the project that owns it. The answer is cached for 30 s. `Registry.Subscribe` registers `HandleSkillChanged` for `com.forgeqa.skill.changed`, which drops the project's cache; `Enable`, `CloneBasePack`, `InstallImported` and `Deprecate` publish that event when a bus is configured.

`CloneBasePack(ctx, projectID, keys)` is what project create calls (A-001). `keys` is `qa.yaml skills.basePack[]`; empty means `DefaultBasePack` (gotest-unit, vitest-unit, pytest-unit, playwright-ui, playwright-api, openapi-schemathesis, spectral-oasdiff, k6-perf, axe-a11y, observability-logs-metrics, synthetic-data, custom-verifier, manual), skipping members the catalog lacks. `twoway-voice-e2e` in `keys` is refused: it is never part of the base pack. It is idempotent.

### Authoring

`Runtime.Author(ctx, skill, case, lang)` returns `AuthoringMaterial`: `skillMd`, `templatesRendered[]`, `examples[]`, `outputPaths[]` (the manifest's globs for `lang`), `mcpTools[]` and `memorySections[]`. Templates are `templates/*.tmpl`, rendered with Go `text/template`. A template named `x.go.tmpl` is rendered only for Go; one with no language extension is rendered for every language. Template fields:

| Field | Value |
|---|---|
| `AcIds`, `AcId`, `AcName` | the case's criteria joined by `, `; the first; the first as `AC1` |
| `CaseId`, `CaseName` | the case id; `<SkillPrefix>_<AcName>_<Slug>`, for example `Redis_AC1_EntriesOlderThan7Days`, so the template's `Test{{ .CaseName }}` is `TestRedis_AC1_...` |
| `Target`, `Expected`, `Steps`, `Preconditions`, `Environment`, `Data`, `Path` | the case fields (`Expected` joined by `; `) |
| `Package` | `goPackageFor(case.Path)`, or of the first output glob |
| `RunId`, `SkillKey`, `Language`, `Area` | from the run scope and the call |

`AuthorWith(..., AuthorOptions{Data})` adds or overrides fields (`ConsumerCmd`, `Stream`, `DatasetPath`, ...). A field the template uses and nothing supplies renders as `<Name>` for the authoring worker to fill in. Helper functions: `acName`, `snake`, `pascal`, `goPackageFor`, `lower`, `upper`, `join`, `quote`.

### Execution and the Q8 guard

`Runtime.Run(ctx, session, skill, params)` (`Execute` returns only the `SuiteResult`) works in this order and stops at the first refusal:

1. The run scope (`WithScope`, or `sandbox.WithRun`, or the `projectId` and `kinds` params) names a project. No project, or no applicable kinds, refuses: the guard fails closed.
2. The skill must be in `ForProject` for that project (enabled, at the pinned version), else `ErrNotApplicable`.
3. The skill's `proves` must intersect the run's applicable kinds, else `ErrNotApplicable`. A refusal logs an integrity note (`event=integrity_note`, `skill_refused`) and is sent to `RuntimeOptions.Notes` when set. No sandbox has started yet: with the fake sandbox `Sessions()` stays 0.
4. The skill folder must hash to the digest of its catalog row, else `ErrDigestMismatch`. The same check guards `Author` and `SelfTest`.
5. `{{targets}}`, `{{envUrl}}` and `{{outDir}}` are substituted in `execution.command`. Values are shell-quoted unless they are plain words, paths or URLs, control characters are refused, and `outDir` and `cwd` must stay inside the workspace. `outDir` defaults to `.qa-out/<skillKey>` and is exported as `QA_OUT_DIR`, with `QA_ENV_URL` and `QA_TARGETS`.
6. At most `execution.parallelism` runs of one skill are in flight; the others wait (or return the context error).
7. With no session passed, the runtime starts one (image resolved through `skills/images` when configured, ledger entry carries the skill key) and closes it after.
8. The command runs as `sh -c` bounded by `execution.timeoutMinutes`. A non-zero exit is a `fail` result, not an error; a timeout is an error.
9. Evidence: each rule in `evidenceRules.required` must match a file anywhere in the workspace (`junit` is `junit*.xml`, `*junit*.xml`, `TEST-*.xml`; `coverage` is `cover.out`, `coverage*.xml`, ...; see `evidence.go`; an unknown rule `x` matches `x*`, `x/**`, `*.x`). A missing required rule returns `ErrEvidenceMissing` naming it. A missing optional rule is a warning in `Report.Warnings`. JUnit files become `SuiteResult.Tests`; any failed or errored test, or a non-zero exit, makes the suite `fail`.

`SuiteResult.Artifacts[].Key` is the workspace path of the file; the file bytes are in `Report.Files` for the evidence upload.

### Self-test

`Runtime.SelfTest(ctx, skill)` starts a sandbox, copies `selfTest.fixture` (relative to `RuntimeOptions.RepoRoot`) into it, runs `selfTest.command` in the fixture folder and passes when the exit code is the outcome `selfTest.expect` names. `forge-qa skills selftest <key>` and `POST /v1/skills/{key}/selftest` (A-005) call it and record the result in `qa_skill_selftests`.

### Imported and learned skills

`InstallImported(ctx, projectID, ImportSource{Zip | GitURL, Ref, SubDir})` extracts into a staging folder (zip entries that leave the folder, links, more than 2000 files, a file over 16 MiB or 64 MiB in total are refused; git is https only, no credentials in the URL), validates it exactly like a bundled skill, then moves it to `<QA_SKILLS_IMPORTED_DIR>/<project>/<key>/` and writes a `qa_skills` row with `project_id`, `origin=imported` and `maturity=proposed`. A key that exists in the platform catalog or belongs to another project is `ErrConflict`. Nothing is enabled: the project calls `Enable`. The zip (or a zip of the clone) is kept in the object store for redundancy. `InstallExperimental(ctx, projectID, zipKey)` does the same from an object-store zip with `origin=learned` and `maturity=experimental`. `Deprecate(ctx, key)` marks the row and manifest `deprecated`; a skill is never deleted because `qa_run_cases` and `qa_test_assets` reference it.

## Interfaces

| Kind | Name | Notes |
|---|---|---|
| Go | `Registry`: `Load`, `Sync`, `Boot`, `Catalog`, `Get`, `ForProject`, `Enabled`, `Enable`, `CloneBasePack`, `InstallImported`, `InstallExperimental`, `Deprecate`, `Invalidate`, `HandleSkillChanged`, `Subscribe` | `registry.go`, `install.go` |
| Go | `Runtime`: `Author`, `AuthorWith`, `Execute`, `Run`, `SelfTest`, `SelfTestReport` | `author.go`, `execute.go`, `selftest.go` |
| Go | `Store`, `MemStore`, `DBStore`, `OwnerFunc` | `store.go`, `dbstore.go` |
| Go | `NewPort(registry, runtime)` | implements `ports.Skills` |
| Go | `WithScope(ctx, RunScope{ProjectID, RunID, TicketRef, ApplicableKinds})` | what S09 sets before `Execute` |
| Errors | `ErrNotApplicable`, `ErrEvidenceMissing`, `ErrDigestMismatch`, `ErrDuplicateKey`, `ErrInvalidSkill` | all work with `errors.Is`; the typed forms carry the detail |
| Event | `com.forgeqa.skill.changed` | published on enable, import, deprecate; consumed to drop the cache |

## Data

`qa_skills` (`skill_key` unique, `version`, `maturity`, `manifest` JSONB validated against `schemas/skill.json`, `source_digest`, `origin`, `project_id`) and `qa_project_skills` (`project_id`, `skill_key`, `version`, `enabled`, `origin`, `source_digest`, unique per project and key). No migration. Self-test rows are A-005's `qa_skill_selftests`.

## Configuration

| Key | Default | Scope | Secret |
|---|---|---|---|
| `QA_SKILLS_DIR` | `/opt/forge-qa/skills` | api, worker: bundled skills (`COPY skills/` in the images; the repo's `skills/` in dev) | no |
| `QA_SKILLS_IMPORTED_DIR` | `/var/lib/forge-qa/skills-imported` | api, worker: persistent volume of imported and learned skills | no |

`DirsFromEnv` reads both. Config keys under `skills.` in `qa.yaml` (`basePack[]`, `costCeiling`) belong to A-001 and the selector.

## Failure modes

| What fails | What the system does | What the operator sees |
|---|---|---|
| A bundled folder is invalid | `Load` fails, nothing is registered, the process does not start | one line per problem with path and JSON pointer or section |
| Two folders declare a key | `Load` fails | `duplicate skill key: "x" declared by <path> and <path>` |
| Skill not enabled, or proves no applicable kind | `Execute` returns `ErrNotApplicable` before a sandbox starts | integrity note `skill x refused: ...` |
| Folder differs from the catalog digest | `Execute`, `Author`, `SelfTest` return `ErrDigestMismatch` | `skill_digest_mismatch` error log with both digests |
| Required evidence missing | `ErrEvidenceMissing`, the suite is `error` | `skill x produced no junit` |
| Optional evidence missing | success | `Report.Warnings` and a `skill_optional_evidence_missing` warn line |
| Timeout | the sandbox kills the command | `sandbox: command timed out` |
| Pin at an old version | skill left out of `ForProject` | `skill_pin_is_stale` warn line |
| DB without the owner connection | platform writes fail with `ErrInvalid` | the application role cannot write platform rows |

## Observability

Logs (zerolog, never artifact bytes or prompts): `skills_synced`, `skill_installed`, `skill_selftest`, `skill_pin_is_stale`, `skill_digest_mismatch`, `skill_optional_evidence_missing` and the `integrity_note` refusal, with `skill_key`, `project_id` and `run_id`. The sandbox ledgers wall time per session with the skill key.

## Run and test locally

```bash
go test ./pkg/lib/skills/...                          # hermetic: loader, runtime with the fake sandbox, installs
go test -tags integration ./pkg/lib/skills/...        # plus Postgres (make compose-up schema) and the host sandbox
```

The integration run needs `make`, `go` and `git`; it self-tests `redis-inject` against `fixtures/qa/go-service`. The authoring guide for skill folders is `skills/README.md`.
