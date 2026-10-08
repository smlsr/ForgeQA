---
title: S07 authoring ticket
ticket: W-016
audience: technical
related: [W-001, W-020, P-018, C-004]
updated: 2026-10-07
---
# S07 authoring ticket

Stage S07 turns the S06 plan into `TestAuthoringTicket`s: the work orders the authoring worker (S08) follows. A ticket says which cases to author, which exact files the author may write, what "done" means and how the authoring itself is checked. Large plans are split so one authoring run stays within one family of skills. The code is `pkg/lib/stages/s07authoring`; the markdown format is `templates/authoring/ticket.md`.

## How it works

```mermaid
flowchart TD
  S06[S06 output: plan, steps revision, selections] --> B
  SK[Skills port: manifests of the project] --> B
  CFG[Project config: writeScope, authoring.target, maxCasesPerTicket] --> B
  MEM[MEMORY conventions: layout.* lines] --> B
  B[Build] --> X{every output inside the write scope?}
  X -->|no| F[stage fails: output_outside_scope + path]
  X -->|yes| T[tickets Q-ref-1 .. Q-ref-n]
  T --> BUN[bundle 07-authoring-ticket.json]
  T --> O[S07 output: tickets]
  T --> TG{authoring.target}
  TG -->|inline| S08[S08 reads tickets from the S07 output; no tracker call]
  TG -->|jira_subtasks| J[Tracker.CreateSubtask per ticket, idempotent by forgeTaskId]
```

**Which cases get a ticket.** A case needs an authoring ticket unless S05 decided `reuse`, its kind is `manual`, or no skill was chosen for it (a selection `gap`). Those cases are logged and skipped. The skill of a case is the S06 `StrategySelection` for it, else `case.skillKey`; a key the project does not have fails the stage with `unknown_skill`.

**Split.** With at most `authoring.maxCasesPerTicket` cases (default 12) there is one ticket. With more, cases are grouped by kind family, in this order: unit and integration, api and contract, ui and visual and a11y, perf, security, ai, observability, voice, data, cli, custom. A family larger than the maximum is cut into batches of that size. Tickets are numbered from 1 in that order: `Q-{ticketRef}-{n}`, so `Q-HOS-1-1` holds the unit and integration cases and `Q-HOS-1-2` the ui cases of ticket `HOS-1`.

**Outputs.** For each case the file is computed from the skill's `outputPaths` for one language, intersected with `writeScope`:

1. The language is the first of the project's `layout.languages` the skill supports, else the skill's `languages` order, else go, typescript, javascript, node, python, java, kotlin, bash.
2. If the case already has a `path` (an amended asset), that path is used.
3. Otherwise each glob of that language is turned into a file in order: the static leading directories are kept, a file-name pattern (`*_test.go`) gets the case slug in place of `*`, and a bare directory glob gets `<slug><extension>` (`_test.go`, `.spec.ts`, `.test.js`, `_test.py`, `Test.java`, `Test.kt`, `.sh`, `.json` for `data` cases). A `layout.<language>` directory replaces the static directory when it still matches the glob. The first file inside the write scope wins.
4. If none is inside the scope the stage fails with reason `output_outside_scope`, naming the first candidate path. A skill without `outputPaths` (for example one that only produces findings) contributes no test file.

A case that carries `data` also gets `<fixtures dir>/<slug>.json` (`layout.fixtures`, default `tests/fixtures`) when that path is inside the scope. When MEMORY names `layout.ci` and the scope allows it, that CI file is added to the first ticket only. Neither fixtures nor CI fail the stage when out of scope; they are optional.

**Scope check.** `scope.contains` refuses an absolute path, a `..` segment, a path inside `.git` and any `writeScope.deny` match. It then requires the real path to stay under the repository root and an allow entry to cover it. Plain directories and `dir/**` entries are checked with `fsx.WithinAny`, so a symlink that leaves the allowlist is refused; entries with other wildcards (`**/*_test.go`) are matched as globs. With no write scope nothing is allowed.

**Sections.** `Inputs`: the plan (this run), the steps revision, each case id and each skill with its `skills/<key>/SKILL.md` ref. `Outputs`: the sorted file list. `acs`: one line per case ("has a test named after its AC"), `forge-qa integrity` passes, the authored subset is green locally (with each skill's `execution.command`), and the skills' evidence rules are satisfied (`evidenceRules.required`). `tests`: the case ids. The markdown render has the sections Inputs, Outputs, Acceptance criteria and Tests; it depends only on the ticket, so equal tickets render equal text.

**Targets.**

| `authoring.target` | What S07 does |
|---|---|
| `inline` (default) | Nothing outside the stage output. S08 reads `AuthoringTicketsOutput` with `rc.DecodeOutput(S07, ...)`. No tracker call is made. |
| `jira_subtasks` | Also calls `Tracker.CreateSubtask(parent, fields)` once per ticket, then `UpdateDescription` with the rendered markdown. The parent is the ticket's tracker key, else the run's `ticketRef`. |

The sub-task `fields` are: `summary` (`Author tests Q-HOS-1-1: <ticket summary>`), `description`, `labels` (`agent:test-coverage`, `qa:authoring`), `forgeTaskId` (the ticket id; the idempotency key of the port), `forgeMode` (`test-coverage`), `forgeRepo` (the ticket's `forgeRepo`, when set), `forgeBudget` (the run budget in US dollars, else `budget.perRunUsd`, omitted when zero) and `issueLinks` (`[{type: "is tested by", key: <parent>}]`). `forgeMode`, `forgeRepo` and `forgeBudget` are logical names: when `jira.fields.<name>` is configured the custom field id is sent instead. Running S07 twice creates each sub-task once because `forgeTaskId` repeats; the description is refreshed each time so a re-planned run is not stale. A later pass reuses sub-tasks of the same id; sub-tasks of ids that no longer exist are left alone.

## Interfaces

| Kind | Name | Notes |
|---|---|---|
| Stage | `s07authoring.New(Options) *Stage` | Implements `pipeline.Stage`; register it for `S07`. `Options.RepoRoot` is the checkout the write scope is judged against (default: working directory). |
| Go | `s07authoring.Build(Input) (Result, error)` | Pure: plan, selections, skills, write scope and layout in; tickets and skipped cases out. Error type `*s07authoring.Error` with `Reason`, `Path`, `CaseID`, `SkillKey`. |
| Go | `s07authoring.RenderMarkdown(ticket)` | Renders `templates/authoring/ticket.md`. |
| Go | `s07authoring.ParseLayout(memory)` | Reads `layout.*` lines of the active `conventions` entries. |
| Port | `ports.Skills.ForProject`, `ports.Tracker.CreateSubtask`, `UpdateDescription`, `ports.BundleWriter.PutStage` | The only ports used. |
| Output | S07 row | `common.AuthoringTicketsOutput`, validated against `schemas/stage-S07.json`; also written as bundle file `07-authoring-ticket.json`. |

MEMORY convention lines (any `conventions` entry, one per line, `-` and backticks allowed):

```text
layout.languages: go, typescript
layout.go: internal/orders
layout.fixtures: tests/data
layout.ci: .github/workflows/qa.yml
```

## Data

No migration, no new table. The stage row and the bundle file carry the tickets. A failed stage stores `{reason, path, caseId, skillKey, detail}`.

## Configuration

| Key | Default | Scope | Secret |
|---|---|---|---|
| `authoring.target` | `inline` | project | no |
| `authoring.maxCasesPerTicket` | 12 | project | no |
| `writeScope.allow[]`, `writeScope.deny[]` | none (nothing allowed) | project | no |
| `jira.fields.forgeMode`, `forgeRepo`, `forgeBudget` | the logical name | project | no |
| `budget.perRunUsd` | none | project | no |

All keys exist in `CONFIG-KEYS.md`; this ticket adds none.

## Failure modes

| What fails | What the system does | What the operator sees |
|---|---|---|
| A skill output path is outside the write scope | Stage status `fail`, nothing written to the bundle or tracker | Row `reason: output_outside_scope` with the path |
| A case names a skill the project lacks | Stage status `fail` | Row `reason: unknown_skill` with the case and skill |
| S06 output missing | The stage returns an error; the runner records `stage_error` | `no ok output for S06` |
| `jira_subtasks` and no tracker port | Stage error | `the tracker port is not wired` |
| Tracker call fails | Stage error; a retried stage reuses sub-tasks already created | `create sub-task Q-... under <key>` |

## Observability

One log line per run with the ticket count, the number of skipped cases and the target; a refused plan logs reason, path, case and skill. Skipped cases are logged one per line with their reason (`reuse`, `manual`, `no_skill`). The stage spends no model budget. Logs carry no case text or file contents.

## Run and test locally

```bash
go test ./pkg/lib/stages/s07authoring/...
go test ./pkg/lib/stages/s07authoring/... -run Golden -update   # rewrite testdata/Q-*.md after an intended template change
```

Tests are named `TestS07_AC<n>_...`: the 14-case plan with its golden markdown, sub-task idempotency, the scope refusal, the inline target, and path, split and layout cases.
