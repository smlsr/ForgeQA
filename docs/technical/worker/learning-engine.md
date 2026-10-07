---
title: Learning engine
ticket: W-026
audience: technical
related: [W-012, W-024, W-025, W-027, P-007, P-018, A-016, K-001]
updated: 2026-10-07
---
# Learning engine

`pkg/lib/learn` is how the QA library grows with the software it tests. After every run, and again every night, it looks for five signals: a case no skill could prove, custom verifiers that several runs wrote again and again, the same template edit made by authors in many runs, the same classified failure recurring, and a person's request. Each signal becomes a proposal with evidence and a draft of the change. A person approves, rejects or asks for changes; the engine applies an approval and promotes or demotes experimental skills on their results. It never changes a project on its own, except the maturity of a skill that a person already approved as experimental.

## How it works

```mermaid
flowchart TD
  S06[S06 selection gap] -->|ProposeGap| P
  S11[S11 run finished] -->|OnRunFinished| G[gaps of the run]
  S11 --> F[failure patterns]
  S11 --> PR[promotion and demotion]
  N[nightly job] --> V[repeated verifiers]
  N --> T[template patterns]
  N --> F
  N --> PR
  G --> P[submit: dedupe by kind and signature]
  F --> P
  V --> P
  T --> P
  H[ProposeHuman] --> P
  P -->|new| DB[(qa_strategy_proposals)]
  P --> B[[strategy.proposed]]
  P --> NT[notifier]
  R[reviewer] -->|Decide| D{action}
  D -->|approve| A[apply the draft]
  D -->|reject / request_changes| DB
  A --> DB
  A --> M[MEMORY strategies: decision]
  PR --> M
```

`OnRunFinished(ctx, run)` is the S11 hook. It reads the run's selection gaps from the `Source`, proposes them, checks the project's failures for recurring signatures and promotes or demotes experimental skills. It calls no model, so a run ends quickly. `Nightly(ctx)` does the same for every project and also runs the two detectors that need the embedding model, `repeated_verifier` and `pattern`. `*Engine` implements `strategies.Learner`, so S06 can hand a gap over the moment it finds one (`ProposeGap`); the run hook sees the same gap again and gives the earlier evidence its run id instead of listing the case twice.

### Detectors

| Kind | Signal | Draft |
|---|---|---|
| `gap` | A selection with `gap=true`. All gaps of one test kind in a project share one proposal; each case is one evidence entry. | The best catalog skill that proves the kind and is not enabled: `enableSkill` plus a strategy body that pins it for the kind. When no such skill exists, the reasons the enabled skills lost, or an outline of the missing skill. |
| `repeated_verifier` | At least 3 distinct runs with custom verifiers whose manifests (description, command, inputs, outputs, assertions) have embedding similarity at least 0.85, single-linkage. | A skill folder zipped into the object store (see below). |
| `pattern` | At least 5 distinct runs whose changes to the same template of the same skill have diffs at least 0.85 alike. The largest group wins when a template has several. | A `templatePatch`: the skill, the template path, the diff and the patched file. |
| `failure_pattern` | At least 5 distinct runs with the same classification and normalized message signature. Only `environment` and `infra` (MEMORY `environments`) and `flaky` (`known_flakes`). | A MEMORY entry and a strategy note. `product` and `test_defect` are never hidden behind a memory entry. |
| `human` | `ProposeHuman(project, actor, text)` (CLI `forge-qa strategy propose`, console button). | The planner (`qa-planner`) drafts a strategy body, checked against `schemas/strategy.json`, or a skill outline. |

The failure signature is the first non-empty line of the message, redacted and lower-cased, with UUIDs, timestamps, hex values, durations and numbers of six or more digits replaced. Hosts and ports stay, because they say where it failed.

### Drafting a skill from verifiers

`repeated_verifier` writes a skill folder from the family of verifiers: the key is the longest shared name prefix without a version token (`sip-header-diff`, `-v2`, `-3`), with the suffix `-learned` when the catalog already uses it.

| File | Source |
|---|---|
| `skill.yaml` | Built from the manifests: proves `custom`, runner `custom`, tools from the command, languages from the file extensions, assertion vocabulary from the union of the assertions, `selfTest.fixture` the fixture most members ran against, `learning` from the defaults. Maturity `proposed`. Checked against `schemas/skill.json` before it is stored. |
| `SKILL.md` | The `qa-planner` model, from the verifiers' README and usage text (redacted, never logged). |
| `templates/` | `verifier.json.tmpl` and one template per source file of the most central verifier, with its name replaced by `{{.Name}}`. |
| `examples/<name>/` | That verifier as it was. |
| `selftest/` | `README.md` naming the fixture and `run.sh` that runs the example. |
| `CHANGELOG.md` | One line: drafted from N verifiers in M runs. |

The zip has a fixed timestamp and sorted entries, so the same draft is the same bytes. It is stored at `learn/<projectId>/<key>-<sha256 prefix>.zip`; that key is `draft.skillZipKey`.

### Dedupe

Every draft has a signature (`gap:perf`, `verifier:sip-header-diff`, `pattern:gotest-unit:templates/api_test.go.tmpl`, `failure:environment:<hash>`). `submit` looks up the project's proposals with the same kind and signature under a per-project lock:

- an open one (`proposed`, `in_review`, `changes_requested`) gets the new evidence merged in; nothing is published again;
- an approved one blocks the repeat;
- a rejected one blocks it until a run it did not cite appears;
- otherwise a new proposal is saved, `strategy.proposed` is published and the notifier is told.

The model and the object store are only called when a new proposal is going to be created, so a nightly run over an unchanged history does no work beyond reading it.

### Deciding

`Decide(ctx, projectID, id, Decision{Action, Actor, Comment})` is what the API (A-016) calls. `reject` and `request_changes` need a comment.

| Draft part | Effect of approve |
|---|---|
| `memory` | `Memory.Propose` then `Confirm` by the reviewer. |
| `skillZipKey` | `SkillRegistry.InstallExperimental(projectId, zipKey)`: the skill is project-scoped and experimental. |
| `enableSkill` | `SkillRegistry.Enable`. |
| `strategyBody` | `StrategyWriter.ReviseStrategy` with status `active`: a config revision of kind `strategy`. |
| `templatePatch` | A branch `forge-qa/learn-<proposalId>`, the patched file at `skills/<skill>/<template path>` (a project copy of the skill) and a pull request into the base branch. |

The effects run before the status is saved. A failing effect leaves the proposal open, so the call can be repeated; the MEMORY entry of a draft is deduplicated by the memory engine if an earlier attempt already added it. A decided proposal returns `ErrConflict`. Approve and reject are written to the MEMORY `strategies` section with the reviewer as provenance and confirmed at once; `request_changes` is not a decision and is not recorded. The API publishes `strategy.decided`; the engine publishes only `strategy.proposed`.

### Promotion and demotion

```mermaid
stateDiagram-v2
  [*] --> experimental: approved proposal installs the skill
  experimental --> approved: green runs >= promoteAfterGreenRuns and flake rate < demoteOnFlakeRate
  experimental --> proposed: runs >= 3 and flake rate > demoteOnFlakeRate (disabled)
```

`PromoteSkills(ctx, projectID)` decides every experimental skill from `Source.SkillOutcomes`. The thresholds come from the skill's own `learning` block, then the project's `learning` config, then the defaults (5 green runs, 0.25). Demotion needs at least three runs in the sample so one flaky first run does not disable a skill. Each change is a proposed entry in MEMORY `strategies` (source `run_learning`, actor `learner`) that a person may confirm.

## Interfaces

| Kind | Name | Notes |
|---|---|---|
| Go | `learn.New(Deps, Options)` | `Store` and `Source` are required; every other collaborator is used by the operations that need it and reports `ErrNotConfigured` otherwise. |
| Go | `OnRunFinished`, `Nightly`, `NightlyProject`, `ProposeGap`, `ProposeHuman`, `Decide`, `StartReview`, `PromoteSkills` | Safe for concurrent use; proposals of one project are created one at a time. |
| Port | `ports.Models`, `Memory`, `Skills`, `ConfigReader`, `ObjectStore`, `Scm`, `Notifier` | `qa-embed` and `qa-planner` are logical model names. |
| Interface | `learn.Source` | Read-only run history: projects, catalog, gaps of a run, verifier uses, authoring diffs, failures, skill outcomes. Its window (for example 90 days) is its own. |
| Interface | `learn.SkillRegistry`, `StrategyWriter`, `RepoWriter` | Owned here because `ports.Skills` cannot install or change maturity and `ports.Scm` cannot write file content. The skills catalog and the connectors implement them. |
| Bus | `com.forgeqa.strategy.proposed` | `{proposalId, projectId, kind}`. |
| Notifier | `strategy.proposed` | `{proposalId, kind}`. |
| Doubles | `pkg/lib/learn/learntest` | In-memory store, source, registry, strategy and repo writers, and a model with a bag-of-words embedder. |

## Data

`qa_strategy_proposals` (migration 004, no change): `kind` is `gap | repeated_verifier | pattern | failure_pattern | human`, `status` is `proposed | in_review | approved | rejected | changes_requested`, `evidence` is `[{runId, caseId, excerpt}]` (at most 20, each at most 200 characters, redacted), `draft` holds `signature`, `summary`, `skillKey`, `skillZipKey`, `strategyBody`, `enableSkill`, `templatePatch`, `memory`, `strategyNote`, `skillOutline` and `facts`. `DBStore` reads and writes the table through `db.WithSystem` for the proposal's project, so row level security applies and another project's id is `ErrNotFound`.

## Configuration

No new key. The thresholds `learning.promoteAfterGreenRuns` and `learning.demoteOnFlakeRate` (project config, or a skill's `learning` block) are the only configuration read. The detector thresholds are `Options` fields with the values of the ticket: similarity 0.85, 3 runs for verifiers, 5 for patterns and failures, 3 runs before a demotion.

## Failure modes

| What fails | What the system does | What the operator sees |
|---|---|---|
| The embedding model fails | The detector compares by trigram cosine instead. | A warning `embedding failed, comparing by trigrams`. |
| The planner or the object store fails while drafting | No proposal is saved for that family; the other detectors and projects go on. | `Nightly` returns the joined errors with the proposals it did create. |
| The store fails on save | The proposal is not announced. | The error from the caller. |
| The bus or the notifier fails after the save | The proposal stays; the failure is logged. | An error log with `project_id` and `proposal_id`. |
| An effect of `Decide` fails | The proposal stays open and can be decided again. | The error from `Decide`. |
| `Registry.SetMaturity` fails | No MEMORY entry is written for a change that did not happen. | The error from `PromoteSkills`. |
| The same case id appears in two unfinished runs | The selection-time evidence of the second is read as the first's until a run finishes; the proposal is still one. | Evidence without a run id for a while. |

## Observability

Logs use the `qa-worker` service and the `learn` module with `project_id` and `proposal_id`; excerpts, drafts and prompts are redacted before they are stored and prompt bodies are never logged. The bus counters of `pkg/lib/bus` count `strategy.proposed`. There are no spans: the engine runs inside the S11 stage and the nightly job.

## Run and test locally

```bash
go test ./pkg/lib/learn/... ./pkg/lib/strategies/... -run Learn
scripts/install-schema.sh && go test -tags integration ./pkg/lib/learn/...
```

The integration tag adds the `DBStore` tests against the compose Postgres (`DATABASE_URL`).
