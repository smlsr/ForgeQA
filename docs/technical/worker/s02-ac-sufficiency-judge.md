---
title: S02 AC sufficiency judge
ticket: W-005
audience: technical
related: [W-001, W-004, P-018]
updated: 2026-10-07
---
# S02 AC sufficiency judge

A ticket can be complete and still untestable: acceptance criteria (ACs) that are ambiguous, unobservable, unbounded or unmeasurable produce tests that prove nothing. Stage S02 scores every AC, proposes concrete rewrites and the criteria that are missing, and either sends the ticket back to its author or, when the project trusts it, repairs the description itself. The code is `pkg/lib/stages/s02judge`. It calls models only through `ports.Models` (logical model `qa-judge`) and writes the tracker only through `ports.Tracker`, so it runs against the fakes in `pkg/lib/ports/fakes`.

## How it works

```mermaid
flowchart TD
  T[ticket ACs, NFRs] --> C[countable ACs: not proposed, not declined]
  P[previous pass S02 output] --> R{text hash stored?}
  C --> R
  R -->|yes| U[reuse assessment, no model call]
  R -->|no| M[qa-judge, temperature 0, batches of 12]
  U --> A[assemble items, caps, verdicts]
  M --> A
  A --> S[set checks: negative, edge, NFR, vague phrase, mean]
  S --> D{passed?}
  D -->|yes| OK[status ok, continue to S03]
  D -->|no| AP{autoApplyRewrites and trust L3+ and rewrites fix it?}
  AP -->|yes| ED[edit AC lines in place, label qa:ac-rewritten] --> OK
  AP -->|no| KB[comment table, pipeline.KickBack]
```

### Scoring

For each countable AC the judge returns five scores from 0 to 5: `unambiguous`, `observable`, `bounded`, `coverage` (set level) and `measurable` (a number needs a unit, and a duration needs a percentile). The prompt is `skills/roles/qa/s02/S02-ac-sufficiency.md`, embedded by `skills/roles/qa/s02`.

- One call scores up to 12 ACs (`BatchSize`); a larger set is chunked. Every call carries the whole AC set as context, so the coverage score is judged on the set. The stage uses the lowest coverage the judge gave in the pass for every AC.
- The answer must be valid against the `AcAssessmentItem` array schema, give every requested id exactly once and keep every score in 0 to 5. Anything else fails the stage with `ErrInvalidAnswer`.
- The verdict of an AC is derived from its scores, not copied from the judge: `ok` when `unambiguous`, `observable`, `bounded` and `measurable` are all at least `thresholds.acSufficiency.min` (3); `split` when the judge said `split` and `bounded` is below the minimum; otherwise `rewrite`.
- The set passes when no set issue exists, every dimension of every AC (coverage included) is at least `min`, and the mean of all dimension scores is at least `mean` (3.8). `Passes` is the pure rule.

### Set checks

These run in code, on top of the judge, so the rule does not depend on one model answer.

| Issue | When |
|---|---|
| `missing_negative` | The set has a happy criterion and no negative one. Kind, tag (`negative`) and a reading of the text (invalid, rejected, 401, ...) all count. |
| `missing_edge` | The set has a happy criterion and no edge one (empty, exactly, maximum, duplicate, ...). |
| `nfr_not_measurable` | An NFR or an `nfr` AC has no number with a unit, or a duration without a percentile (`p95`, `median`). |
| `vague_phrase` | An AC says "works correctly", "works as expected" or similar and has no valid rewrite. The phrase also caps `unambiguous` at 2. |
| `mean_below_threshold` | Every AC passes alone but the mean is under the mark. |
| `coverage_below_threshold` | The judge scored coverage under the minimum and no rule above explains it. |
| `no_countable_acs` | Every AC is proposed or declined. |

A set with `missing_negative` or `missing_edge` has its coverage score capped at 2, so the pass rule fails for the same reason.

### Rewrites and proposed ACs

A failing AC gets `rewrite`: one Given/When/Then line, rendered `AC-<n>: Given ..., when ..., then ...`. A rewrite that does not match the AC regex (`DefaultACRegex`, `(?i)^AC-\d+\s*(\((proposed|declined)\))?\s*[:.]?\s*given .+ when .+ then .+`, the same default as the S01 gate) is dropped and the comment says so.

`proposedNewAcs` come from the judge (`negative`, `edge`, `nfr`, `security`, `a11y`; at most five). `schemas/stage-S02.json` knows `negative`, `edge` and `nfr`, so `security` is stored as `negative` and `a11y` as `nfr`. When the set misses a negative or an edge case and the judge proposed none, the stage adds a template criterion built from the ticket summary. Proposals that repeat an existing AC are dropped. They are numbered from `max(existing)+1`, counting proposed and declined ACs, so no number is reused, and rendered `AC-<n>: (proposed) Given ...`.

### Kick back

On a failure the stage renders `templates/comments/ac-rewrites/ac-rewrites.md` (table AC, problem, proposed rewrite; set issues; proposed ACs) and calls `pipeline.KickBack` exactly as S01 does: the comment, the exclusive label `qa:needs-clarification` (any other `qa:*` label is removed), the transition, QA Status, work item `waiting-author` and `run.kicked_back`. The stored row has status `kicked_back` and carries the full assessment next to `reason` and `missing`, so the next pass can reuse it.

### Auto-apply

When the `Options.AutoApply` hook reports `Rewrites` (`acSufficiency.autoApplyRewrites`) and a trust level of at least 3, and the failing ACs are the only problem (no set issue) and every failing AC has a valid rewrite, the stage reads the description, replaces the body of exactly those AC lines (bullet, number, tags and colon stay, so nothing is renumbered), writes it with `UpdateDescription`, adds the label `qa:ac-rewritten` and returns status `ok`: the run goes on to S03. The output lists `rewritesApplied`, and the ticket in the run context carries the new texts. If an AC line cannot be found in the description, the stage kicks back instead of guessing.

### Reuse

The output stores an `assessments` map keyed by the sha256 of each AC text (whitespace collapsed): scores, verdict, the rewrite body and the reasons. On pass N+1 an AC whose text hash is stored is not sent to the model; if every AC is stored, no model call happens. The output then says `reusedFromPass` (the previous pass number) and lists `reused`. Verdicts and set checks are recomputed from the stored scores with the current thresholds, so a changed threshold or a changed set is honoured. With `Options.Store` set the stage reads the previous pass row whatever its status, which matters because a kicked-back pass is the usual case; without it only an `ok` row of the previous pass is read.

## Interfaces

| Item | Detail |
|---|---|
| Stage | `s02judge.New(Options)` returns a `pipeline.Stage` with ID `S02`. |
| `Options.Judge` | Scores ACs. Nil builds `ModelJudge` over `rc.Adapters.Models`. |
| `Options.Thresholds` | `thresholds.acSufficiency` of a project; nil or zero uses 3 and 3.8. |
| `Options.AutoApply` | Returns `AutoApply{Rewrites, TrustLevel}`; nil never applies. |
| `Options.Store` | `pipeline.Store`, to read the previous pass. |
| `Options.ACRegex` | Overrides the AC line shape. |
| Output | `common.AcAssessment` fields plus `reusedFromPass`, `reused`, `rewritesApplied`, `assessments`. Valid against `schemas/stage-S02.json`. |

## Config

`thresholds.acSufficiency.min` and `.mean` come from `thresholds.yaml`. `acSufficiency.autoApplyRewrites` and the trust level are read by the composition root and passed in `Options.AutoApply`; this stage adds no key to `qa.yaml`.

## Failure modes

- The judge returns invalid JSON, a missing id, a duplicate id or a score outside 0 to 5: the stage fails with `s02judge: invalid judge answer`; the runner records the failure. Prompt and answer bodies are never logged.
- The model call fails or the budget is exhausted: the error is returned and the runner handles it as for any stage.
- The tracker comment or label write fails during a kick-back: the stage fails and a retry writes the same idempotent comment.
- Auto-apply cannot find an AC line in the description: kick back, description untouched.

## Observability

The stage adds no metric of its own; `forgeqa_kicked_back_total` is counted by `pipeline.KickBack` with reason `ac_sufficiency`. The spend of the judge calls is the stage cost on the `qa_stage_results` row. Log lines carry `run_id` and the stage, never AC text.

## How to run it

```bash
go test ./pkg/lib/stages/s02judge/...
```

The tests use `pipelinetest` with a mock judge (`ports.Models` answering from fixtures) and the fake tracker. `testdata/golden.json` is the 30-AC golden set: each AC has a label and the scores the mock judge returns for it. Two entries deliberately disagree with their label, so the test proves the 27-of-30 bar rather than 30-of-30. The determinism eval against a real model is W-033.
