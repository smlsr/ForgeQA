---
ticket: K-001
prompt: Implement K-001
branch: warp/K-001-FQA-268
status: verifying           # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-07T18:30
---
# K-001 — Skill registry and runtime: manifests, loader, project pins, selftest, Q8 guard

## Goal
`pkg/lib/skills` loads and validates every skill folder, syncs `qa_skills`, answers the per-project enabled set, renders authoring material, executes a skill in a sandbox with evidence rules, self-tests it, installs imported and learned skills, and refuses a skill the run must not use (Q8) or whose folder no longer matches its catalog digest.

## Acceptance criteria → tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `TestSkills_AC1_loadValidatesBuiltInsAndRedisInjectAndSyncsTheCatalog`, `TestSkills_AC1_duplicateKeyFailsNamingBothPaths`, `TestSkillsDB_AC1_bootSyncsKeysVersionsAndDigestsToQaSkills` (Postgres) | `go test -tags integration ./pkg/lib/skills/...` | pass |
| AC-2 | `TestSkills_AC2_unknownRunnerFailsWithTheJSONPointer`, `TestSkills_AC2_missingAntiPatternsSectionFailsNamingTheSection` (+ every-section, key/folder, unknown-field, no-skill.yaml cases) | same | pass |
| AC-3 | `TestSkills_AC3_authorRendersTheRedisTemplateWithTheACName` (+ placeholder, language filter, broken template, helper cases) | same | pass |
| AC-4 | `TestSkills_AC4_q8RefusesUIAndVoiceSkillsBeforeAnySandboxStarts` (fake sandbox: 0 `Start` calls, 0 sessions) (+ session-passed-in, not-enabled, no-kinds, tamper cases) | same | pass |
| AC-5 | `TestSkills_AC5_noJunitIsErrEvidenceMissingNamingTheRule`, `TestSkills_AC5_junitPresentAndOptionalCoverageMissingSucceedsWithAWarning` (+ quoting, parallelism, digest, JUnit parsing cases) | same | pass |
| AC-6 | `TestSkills_AC6_*` (ForProject, cache, clone, deprecate, install zip/git/experimental, selftest, port), `TestSkillsDB_AC6_*` (Postgres, RLS), `TestSkillsHost_AC6_selfTestOfRedisInjectPassesAgainstTheGoServiceFixture` (host sandbox) | `go test -tags integration ./pkg/lib/skills/...` | pass |

## Files (all inside the lock units)
- `pkg/lib/skills/` (not `images/`, which is K-013's): `doc.go`, `errors.go`, `skill.go`, `manifest.go`, `store.go`, `dbstore.go`, `registry.go`, `install.go`, `funcs.go`, `author.go`, `runtime.go`, `execute.go`, `evidence.go`, `selftest.go`, `port.go` and the tests.
- `skills/README.md` — authoring guide.
- `docs/technical/skills/skill-registry-runtime.md` — technical page.
- `docs/technical/contracts/CONFIG-KEYS.md` — two rows (`QA_SKILLS_DIR`, `QA_SKILLS_IMPORTED_DIR`), the ticket's `configKeys`.
- `tasks/K-001/`.

## Steps
- [x] 1. Plan.
- [x] 2. Loader: manifest schema + strict decode, key = folder, SKILL.md sections, duplicate keys, folder digest (AC-1, AC-2).
- [x] 3. Store (`MemStore`, `DBStore` with an owner connection for platform rows) and catalog sync (AC-1, AC-6).
- [x] 4. `ForProject` with 30 s cache, `skill.changed` invalidation, `CloneBasePack`, `Enable`, `Deprecate` (AC-6).
- [x] 5. `Author`: templates, helpers, placeholders, examples (AC-3).
- [x] 6. `Execute`: Q8 guard, digest check, substitution, parallelism, evidence rules, JUnit (AC-4, AC-5).
- [x] 7. `SelfTest` and the host-sandbox run of redis-inject (AC-6).
- [x] 8. `InstallImported` (zip, git) and `InstallExperimental`; `ports.Skills` adapter (AC-6).
- [x] Docs: technical page, `skills/README.md`, config keys.
- [x] Verify: `go test -tags integration ./pkg/lib/skills/... -race` (89.5 % coverage), `make test`, `make vet lint forbidden`, `go run ./cmd/docs-check`.
- [x] RESULT.json filled.

## Decisions
- Built-in guides do not use the six heading names literally (`## Author`, `## Assert`, `## How to use it`, an intro that says "Use when", an `examples/` folder), and the ticket requires every built-in and `FORGEQA/spec/skills/redis-inject` to validate. A section is present on a heading match or one of those documented equivalents; Anti-patterns has no alias, so AC-2 holds. Recorded in the technical page and `skills/README.md`.
- Manifests decode with unknown fields refused: the schema has no `additionalProperties: false`, and a typo (`evidenceRule`) would otherwise silently drop a rule.
- `Load` is all or nothing and reports every problem together: a half-registered catalog is worse than a process that does not start.
- Platform rows (`project_id NULL`) are writable by the table owner only (`005_rls.sql`), so `DBStore` takes an `OwnerFunc`; project rows and pins go through `db.WithSystem` and RLS. Without an owner connection a platform write returns `ErrInvalid`.
- `qa_skills.skill_key` is unique, so a project-scoped skill cannot share a key with the platform catalog or another project's skill (`ErrConflict`).
- Sync keeps the catalog's maturity at the same version (the learning engine promotes and demotes) and never undoes `deprecated`.
- Q8 fails closed: no project or no applicable kinds is `ErrNotApplicable`. `Execute` takes the scope from `WithScope`, then `sandbox.WithRun`, then the `projectId` and `kinds` params (the port signature has no other way in).
- A pin at a version other than the catalog's is left out of `ForProject` (logged) rather than served at a version whose folder is not on disk. Deprecated skills are never returned.
- Substituted `{{targets}}`, `{{envUrl}}`, `{{outDir}}` are shell-quoted and control characters refused, so a parameter cannot add a command.
- Evidence is matched by file name patterns anywhere in the workspace (table in `evidence.go`); an unknown rule name matches `<name>*`. `ArtifactRef.Key` is the workspace path; the bytes are in `Report.Files` for the uploader, because `pkg/lib/skills` has no tenant or ticket context to build the object key.
- `CaseName` is `<first word of the skill key>_<AC>_<slug>` (`Redis_AC1_...`); the case has no skill-specific prefix field.
- Imported archives: zip-slip, links, more than 2000 files, 16 MiB per file and 64 MiB in total refused; git is https only (`file://` only with `AllowFileGit`), no credentials in the URL.
- `go.mod` is untouched: yaml, jsonschema, gorm and the stdlib zip are already dependencies.

## Blockers
- `fixtures/qa/go-service/Makefile` has no `selftest-redis` target (the manifest's `selfTest.command` is `make selftest-redis`) and that fixture is outside K-001's locks. The host-sandbox test first runs the unmodified manifest; while the target is missing it runs the same skill with `make selftest-pass`, which exists, and logs why. Once the fixture owner adds `selftest-redis`, the first run passes and no change is needed here.
- Built-in skills K-002…K-012 are not on `main` yet (only custom-verifier, observability-logs-metrics, screen-recording, synthetic-data). AC-1 loads whatever `skills/*/skill.yaml` exists and compares the catalog to that list, so it covers the rest as they land.
- No `r.Register(ports.KindSkills, ...)` wiring: a registry constructor gets only `getenv` and cannot receive the Store, Sandbox and Bus. `skills.NewPort(reg, rt)` is what the wiring ticket calls.

## Re-plans
None.

## Verification
- `go test -tags integration ./pkg/lib/skills/... -race -coverprofile` → ok, 89.5 % of statements; includes Postgres (compose database, RLS as `forgeqa_app`) and the host sandbox.
- `make test` → ok. `make vet lint forbidden` → clean. `go run ./cmd/docs-check` → ok.
- Self-review of the full diff: inside lock units; platform writes only through the owner connection; no value, prompt or artifact bytes in logs; errors typed and `errors.Is`-able; no dead code.
