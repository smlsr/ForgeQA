---
title: Learning engine
ticket: W-026
audience: technical
related: [W-012, W-024, W-027, W-031, P-007, P-018]
updated: 2026-10-07
---
# Learning engine

A QA system that only runs what it was given never gets better. `pkg/lib/learn` watches what the pipeline did, drafts an improvement with the evidence behind it, and hands it to a person. It proposes five kinds of change: enable or pin a skill for a test kind nothing covered (`gap`), turn a custom verifier that keeps being rewritten into a skill (`repeated_verifier`), patch the template of a skill that authors keep reshaping the same way (`pattern`), remember an environment or flaky failure that keeps recurring (`failure_pattern`), and draft what a person asked for in words (`human`). It also promotes experimental skills that earn it and demotes the ones that flake.

Nothing changes a project until a person approves a proposal. Stage S11 calls `OnRunFinished`, the verifier runner (W-031) calls `VerifierUsed`, a nightly job calls `Nightly`, and the proposals API (A-016) calls `Decide`.

## How it works

```mermaid
flowchart TD
  S11[S11 run finished] --> ORF[OnRunFinished]
  VR[verifier run, W-031] --> VU[VerifierUsed]
  ORF --> OBS[(observations: failures, authored templates, skill runs)]
  VU --> OBS
  ORF --> GAP[gap detector]
  ORF --> PR[Promote]
  NIGHT[nightly job] --> NI[Nightly]
  NI --> RV[repeated_verifier]
  NI --> PT[pattern]
  NI --> FP[failure_pattern]
  NI --> PR
  OBS --> RV
  OBS --> PT
  OBS --> FP
  HUM[console or CLI text] --> HP[ProposeHuman, qa-planner]
  GAP --> P{open proposal for this signature or evidence?}
  RV --> P
  PT --> P
  FP --> P
  HP --> P
  P -->|yes| M[add the new evidence]
  P -->|no| C[create proposal: proposed]
  C --> EV[bus strategy.proposed + notifier]
  EV --> REV[person reviews]
  REV --> D[Decide]
  D -->|approve| FX[install skill / enable skill / strategy revision / template patch / MEMORY entries]
  D -->|reject or request changes, with comment| ST[status only]
  FX --> MEM[MEMORY strategies: decision with actor]
  ST --> MEM
  PR --> SK[experimental skill: approve or demote]
  SK --> MEM
```

**Observations.** `OnRunFinished(RunFinished)` stores what later detectors read: every classified failure with its normalised message signature, every template an authoring step wrote for a skill, and how each skill did in the run (green, flaky). `VerifierUsed(verifiers.Usage)` stores a verifier sighting with its manifest and, when `Deps.Folder` is set, the text files of the verifier folder. Each observation has a natural key (run, case, signature or name), so a replayed hook never counts twice.

**Detectors.**

| Kind | Trigger | Draft |
|---|---|---|
| `gap` | A selection has `gap=true`, run at `OnRunFinished`. One open proposal per test kind and project; later gaps add evidence. | The case target as evidence; the cheapest non-deprecated catalog skill that proves the kind, `enableSkill` when the project has not enabled it, and a strategy body that pins it for the kind. With no catalog skill the draft only says so. |
| `repeated_verifier` | At least 3 runs wrote custom verifiers whose manifests embed (`qa-embed`) with cosine similarity of at least 0.85. One verifier per run; the same run twice counts once. | A skill folder zip in the object store, see below. |
| `pattern` | At least 5 runs authored templates for one skill whose structure overlaps (line sets with literals and numbers replaced, Jaccard at least 0.8). | A template patch: the lines every template shares, with placeholders, targeted at `skills/<key>/templates/<name>.tmpl`. |
| `failure_pattern` | The same classification and normalised message signature in at least 5 runs. Product failures are never proposed. | `environment` and `infra`: a MEMORY `environments` entry and a strategy note. `flaky`: a `known_flakes` entry and a weight of 0.8 for the skill. `test_defect`: a weight of 0.5 for the skill. |
| `human` | `ProposeHuman(text)`. | `qa-planner` drafts a strategy body (validated against `schemas/strategy.json`) or a skill outline. |

**The skill folder of a repeated verifier.** `skill.yaml` is built from the cluster's manifests (key = the most common verifier name, maturity `proposed`, runner `custom`, the verifier command, the fixture that used it as `selfTest`) and validated against `schemas/skill.json` before anything is stored. `SKILL.md` is written by `qa-planner` from the verifiers' README files and usage. `templates/` holds the first verifier's files as `<file>.tmpl`, redacted. `selftest/` holds `selftest.yaml` (fixture, command, expected `pass`, the runs that used it) and a README. The zip is deterministic and stored at `learn/<projectId>/<proposalId>/<key>.zip`; the proposal draft carries that key as `skillFolderZipKey`. If the model call fails, no proposal is stored and the next nightly run tries again.

**Signatures.** `Signature(message)` lower-cases and redacts the message and replaces timestamps, UUIDs, ULIDs, hex ids of 8 or more characters, durations and `pid`/`port`/`attempt` counters with placeholders. Hosts and ports stay, because the host that refused the connection is the signal: `connection refused 127.0.0.1:6379` is one signature however many runs hit it.

**Deduplication.** A new proposal is not created when an open one (`proposed`, `in_review`, `changes_requested`) of the same kind has the same signature or shares a `(runId, caseId)` evidence key. The new evidence is added to the open proposal instead and nothing is published again. After a decision the signature is free: the next occurrence opens a new proposal.

**Decide.** `Decide(DecideRequest{ProposalID, Actor, Decision, Comment})`:

| Decision | Effect |
|---|---|
| `approve` | Runs the draft: `Registry.InstallExperimental(projectId, zipKey)` for a skill folder; `Registry.SetEnabled` for `enableSkill`; `Strategies.ApplyStrategy` (a configuration revision of kind strategy) for a strategy body; `TemplatePatcher.OpenTemplatePatch` (a pull request that adds a project-scoped copy under `skills/`) for a template patch; `Memory.Propose` then `Confirm` for each MEMORY suggestion. |
| `reject`, `request_changes` | Need a comment. Status becomes `rejected` or `changes_requested`; nothing else changes. A proposal that asked for changes can be decided again. |

Every decision writes a confirmed entry to MEMORY section `strategies` that names the proposal, the outcome, the actor and the comment. A proposal that is already `approved` or `rejected` returns `ports.ErrAlreadyDecided`.

**Order and retries.** Each approval effect is a step. After a step succeeds, `Decide` saves the proposal, still open, with the step's name in `draft.applied` (inside the `draft` JSONB, so no migration). The MEMORY audit entry is the last step, and the decided status is saved after it. When anything fails the error is returned and the proposal stays open; repeating the decision skips every step already listed in `draft.applied`, so a skill is never installed twice, a strategy revision is never written twice, and a proposal is never `approved` or `rejected` without its audit entry. The one window left is a crash between an effect and the save that lists it.

**Promotion and demotion.** `Promote(projectId)` runs after every `OnRunFinished` and every nightly job when a `Registry` is set. For each installed skill that is experimental, or approved with origin `learned`:

- Demote: at least `DemoteMinRuns` (3) runs and flake rate above `learning.demoteOnFlakeRate`: the skill is disabled first, then maturity goes to `proposed`. When the disable fails the maturity is left alone, so the next `Promote` retries and a demoted skill is never left enabled.
- Promote (experimental only): at least `learning.promoteAfterGreenRuns` green runs and flake rate below `learning.demoteOnFlakeRate`: maturity goes to `approved` for the project.

Thresholds come from the project configuration (`learning.*`), then the skill's own `learning` block, then the defaults 5 and 0.25. Bundled skills are never touched. After a change the skill's counters restart, and a run that was counted once is never counted again, so a replayed hook cannot refill them. Each change is written to MEMORY `strategies`.

## Interfaces

| Kind | Name | Notes |
|---|---|---|
| Go | `learn.New(Deps) (*Engine, error)` | `Store` is required; every other dependency is needed only by the operation that uses it, which returns `ports.ErrInvalidState` naming what is missing. |
| Go | `Engine.OnRunFinished(ctx, RunFinished) ([]Proposal, error)` | S11 hook. Records, proposes gaps, promotes. Errors of one step do not stop the others. |
| Go | `Engine.VerifierUsed(ctx, verifiers.Usage)` | Implements `verifiers.Learner`; a failure is logged, never returned. |
| Go | `Engine.RecordVerifier`, `Nightly`, `ProposeHuman`, `Decide`, `Promote` | As above. |
| Port | `ports.Models`, `Memory`, `Skills`, `ConfigReader`, `ObjectStore`, `Notifier` | Used as given. Models: `qa-planner` for drafts, `qa-embed` for manifest similarity. |
| Package | `Store`, `Registry`, `Catalog`, `Strategies`, `TemplatePatcher` | Narrow interfaces for what no port covers yet. `MemStore` implements `Store`; the table store (`qa_strategy_proposals`) and the registry belong to A-016 and A-005. |

`pkg/lib/strategies` is not edited or imported. The skills this engine installs reach the selector through the registry, and the selector's `gap` selections are what feed `OnRunFinished`.

## Data

`qa_strategy_proposals` (migration 004): `kind`, `evidence` (JSONB, `[{runId, caseId, excerpt}]`), `draft` (JSONB, the `Draft` struct), `status`, `reviewer`, `review_comment`, `decided_at`. The table has no signature column, so the dedupe signature is the `signature` field inside `draft`. This ticket adds no migration and no API.

## Configuration

| Key | Default | Notes |
|---|---|---|
| `learning.promoteAfterGreenRuns` | 5 | Project configuration, then the skill's `learning` block. |
| `learning.demoteOnFlakeRate` | 0.25 | As above. |

The detector thresholds (3 verifier runs, similarity 0.85, 5 pattern runs, 5 failure runs, 3 runs before a demotion) are `learn.Config` fields with those defaults; no configuration key is added.

## Failure modes

| Situation | Result |
|---|---|
| `qa-planner` fails while drafting `SKILL.md` | The cluster is skipped, nothing is stored, the error is returned from `Nightly`; the next run retries. |
| Bus publish or notifier fails after the proposal is stored | The proposal stays; the error is returned and joined with the others. |
| A detector fails | The other detectors still run; errors are joined. |
| Approval effect, progress save, audit entry or decision save fails | The proposal stays open; the error is returned; a repeat skips the steps in `draft.applied`. |
| Disabling a demoted skill fails | Maturity is unchanged; the error is returned; the next `Promote` retries. |
| `Decide` on a decided proposal | `ports.ErrAlreadyDecided`. |
| Reject or request changes without a comment | `ports.ErrInvalid`. |
| Unknown project in `ConfigReader` | Defaults apply; the thresholds are not an error. |

## Observability

The signals are the events: `com.forgeqa.strategy.proposed` (`proposalId`, `projectId`, `kind`) on the bus and `strategy.proposed` to the notifier when one is set (leave `Deps.Notifier` nil where the notifier already consumes the bus event). The engine logs only when the verifier hook cannot read a folder or record a sighting, with `module=learn`, `project_id`, `run_id` and the verifier name. Evidence excerpts are redacted and clipped to 300 characters; prompts, completions and artifact bytes are never logged or published.

## How to run it

```bash
go test ./pkg/lib/learn/... ./pkg/lib/strategies/... -run Learn
go test -race ./pkg/lib/learn/...
```

The repeated-verifier fixtures are the three `sip-header-diff` variants and one unrelated verifier under `pkg/lib/learn/testdata/runs/`; the tests use a bag-of-words embedder, so no model is called.
