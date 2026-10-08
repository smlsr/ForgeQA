# Writing a skill

A skill is a folder. The QA worker reads its guide, the runtime reads its manifest, and no code names it. Adding a way to test is adding a folder here. `pkg/lib/skills` loads every `skills/<key>/skill.yaml` at boot (`QA_SKILLS_DIR`); how it works is in `docs/technical/skills/skill-registry-runtime.md`, and the manifest reference is `FORGEQA/spec/SKILLS.md`.

```
skills/<key>/
  skill.yaml      manifest, validated against schemas/skill.json
  SKILL.md        what the authoring worker reads
  templates/      *.tmpl rendered into the project's test paths
  examples/       one complete example per language
  selftest/       what `selfTest.command` runs against its fixture
  CHANGELOG.md
```

## Rules the loader enforces

- The folder name equals `key` (kebab-case) and no other folder uses the key.
- `skill.yaml` passes `schemas/skill.json`: `key`, `version` (semver), `maturity`, `title`, `proves[]`, `applicability.costClass` and `execution.runner` are required; `runner` is one of gotest, vitest, jest, pytest, junit, playwright, schemathesis, spectral, oasdiff, pact, k6, zap, axe, lostpixel, promptfoo, twoway, cli, http, custom. A field the schema does not know is an error.
- `SKILL.md` has the six sections below, each with a body.
- A folder without `skill.yaml` (for example `skills/roles`) is not a skill and is skipped.
- Bumping `version` is how a change reaches projects: projects pin a version, and a pin at another version is left out until the project pins again.

Any failure stops the process at boot and names the file and the JSON pointer or section.

## SKILL.md

| Section | Says | Accepted heading |
|---|---|---|
| When to use | the criteria this skill proves, and when another skill is better | `## When to use`, or an introduction that starts "Use when" |
| Setup | what must exist before a test runs | `## Setup`, `## Author`, `## How to use it` |
| Pattern | the shape of a test, step by step | `## Pattern`, `## Author`, `## How to use it` |
| What to assert | the observable results that count as proof | `## What to assert`, `## Assert`, or a line starting "Assert" |
| Anti-patterns | what reviewers reject | `## Anti-patterns` (no alternative) |
| Example | one worked example, or an `examples/` folder | `## Example`, or a non-empty `examples/` |

## Templates

`templates/<name>.<ext>.tmpl` is rendered with Go `text/template` for the case being authored. A template ending in `.go.tmpl`, `.py.tmpl`, `.ts.tmpl` and so on is rendered only for that language; any other name is rendered for all.

Fields: `AcIds`, `AcId`, `AcName` (`AC1`), `CaseId`, `CaseName` (`Redis_AC1_RetentionTrimsOldEntries`, so `func Test{{ .CaseName }}` follows the test naming rule), `Target`, `Expected`, `Steps`, `Preconditions`, `Environment`, `Data`, `Path`, `Package`, `Area`, `RunId`, `SkillKey`, `Language`. Any other field is filled from the data the caller adds, or rendered as `<Name>` for the worker to complete.

Helpers: `acName`, `snake`, `pascal`, `goPackageFor path`, `lower`, `upper`, `join sep list`, `quote`.

## Execution

`execution.command` runs through `sh -c` in the sandbox `execution.image`, inside the write scope, for at most `timeoutMinutes`, and at most `parallelism` runs of the skill at once. These are substituted before it runs, already shell-quoted:

| Token | Value |
|---|---|
| `{{targets}}` | the test targets of the case |
| `{{envUrl}}` | the base URL of the environment under test |
| `{{outDir}}` | where evidence goes, default `.qa-out/<key>` (also `$QA_OUT_DIR`) |

`evidenceRules.required` names what must exist afterwards for the result to count: a missing one fails the run with `ErrEvidenceMissing`. Common names and the files that satisfy them: `junit` (`junit*.xml`, `TEST-*.xml`), `coverage` (`cover.out`, `coverage*.xml`, `lcov.info`), `log` (`*.log`), `video` (`*.webm`, `*.mp4`), `observations` (`observations*.json`), `har`, `trace`, `report`. Any other name `x` matches `x*`, `x/**` and `*.x`. Put what is useful but not essential in `optional`: missing optional evidence is a warning.

## Self-test

`selfTest.fixture` is a folder of this repository (for example `fixtures/qa/go-service`) and `selfTest.command` runs in it. With `expect: pass` the command must exit 0; with `expect: fail` it must exit non-zero. `forge-qa skills selftest <key>` fails when the outcome differs.

## Guarantees you do not have to build

- A skill the project has not enabled, or that proves none of the run's applicable kinds, is never executed (the sandbox never starts). Do not add your own guards for UI or voice.
- A skill folder that differs from its catalog digest is never executed.
- Imported (`proposed`) and learned (`experimental`) skills are project-scoped and need an explicit enable.
