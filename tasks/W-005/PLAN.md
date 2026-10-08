---
ticket: W-005
prompt: IMPLEMENT W-005
branch: warp/W-005-FQA-284
status: verifying            # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-07T18:10
---
# W-005 — S02 AC sufficiency judge: rubric scoring, rewrites, proposed ACs, auto-apply

## Goal
`pkg/lib/stages/s02judge`: score every countable AC with `qa-judge` (temperature 0) on five dimensions, derive verdicts and the set pass/fail from `thresholds.acSufficiency`, propose Given/When/Then rewrites and missing negative/edge/NFR ACs, then kick back with `pipeline.KickBack` or, when allowed, edit the description in place and continue. Reuse stored assessments on the next pass.

## Acceptance criteria → tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `TestS02Judge_AC1_goldenSetVerdictsMatchLabels` (+ `..._everyChunkReadsTheWholeSetAtTemperatureZero`) | `go test ./pkg/lib/stages/s02judge/... -run S02Judge_AC1` | pass |
| AC-2 | `TestS02Judge_AC2_happyPathOnlyIsKickedBackWithProposedNegative` | `go test ./pkg/lib/stages/s02judge/... -run S02Judge_AC2` | pass |
| AC-3 | `TestS02Judge_AC3_autoApplyRewritesOnlyTheFailingACsAndContinues` (+ trust L2 / switch off / set issue variants) | `go test ./pkg/lib/stages/s02judge/... -run S02Judge_AC3` | pass |
| AC-4 | `TestS02Judge_AC4_unchangedACsReuseThePreviousAssessmentWithoutModelCalls` (+ changed-AC and ok-row variants) | `go test ./pkg/lib/stages/s02judge/... -run S02Judge_AC4` | pass |
| AC-5 | `TestS02Judge_AC5_*` (scoring rule, thresholds, regex, numbering, rendering, auto-apply, reuse) | `go test ./pkg/lib/stages/s02judge/...` | pass |

## Files (all inside the lock units)
- `pkg/lib/stages/s02judge/` — stage, judge (`ModelJudge`), rules, comment rendering, tests, `testdata/golden.json`.
- `skills/roles/qa/s02/` — `S02-ac-sufficiency.md` prompt and its `embed.go`.
- `templates/comments/ac-rewrites/` — `ac-rewrites.md` comment template and its `embed.go`.
- `docs/technical/worker/s02-ac-sufficiency-judge.md`.
- `tasks/W-005/`.

## Steps
- [x] 1. Read ticket, spec, pipeline (`KickBack`, `RunContext`), ports (`Models`, `Tracker`), S10 stage as pattern.
- [x] 2. Prompt, comment template, embeds.
- [x] 3. Rules: scoring, set checks, regex, numbering.
- [x] 4. `ModelJudge` with batching and answer validation.
- [x] 5. Stage: reuse, assemble, proposals, kick-back, auto-apply.
- [x] 6. Tests per AC and golden set.
- [x] 7. Technical page.
- [x] 8. Verify and RESULT.json.

## Decisions
- The templates lock is `templates/comments/ac-rewrites`, a directory: the comment lives at `templates/comments/ac-rewrites/ac-rewrites.md` with its `embed.go`, not at `templates/comments/ac-rewrites.md`. Likewise the prompt is `skills/roles/qa/s02/S02-ac-sufficiency.md` (lock `skills/roles/qa/s02`), the same layout as S10.
- The model answer schema is an object `{items: AcAssessmentItem[], proposedNewAcs[]}`: the ticket asks for the AcAssessmentItem array, and the proposals need a home in the same call.
- `schemas/stage-S02.json` allows proposal kinds happy/negative/edge/flag_on/flag_off/nfr only. The judge may say `security` or `a11y` (ticket and PIPELINE.md); they are stored as `negative` and `nfr`.
- The ticket renders proposals `AC-<next>: (proposed) Given ...`; `common.ParseAcceptanceCriterion` reads tags before the colon (`AC-6 (proposed): ...`). The ticket wins for its scope, so the comment and `proposedNewAcs[].text` use the ticket form (see openQuestions).
- Verdict per AC is derived from the scores (never trusted from the judge), coverage is set-level and is not part of an AC's own verdict; the set fails on coverage through `missing_negative`, `missing_edge` or `coverage_below_threshold`.
- Set checks are deterministic on top of the judge (kind, tag or text reading for negative and edge; number + unit (+ percentile for durations) for NFRs; "works correctly"), so the rule does not hang on one model answer. A set that fails them has coverage capped at 2.
- A vague phrase is a set issue only when its AC has no valid rewrite, otherwise auto-apply could never fix the very ACs the rule names.
- Auto-apply needs: switch on, trust level >= 3, no set issue, every failing AC has a valid rewrite and its line is found in the description. Otherwise kick back. The stage status is `ok` with `passed: false` and `rewritesApplied` (the rule text of `passed` is about the assessed set); `rc.Ticket` gets the new texts for later stages.
- `acSufficiency.autoApplyRewrites` and the trust level are not in `common.ProjectConfig`; they arrive through `Options.AutoApply`, which the composition root fills. No new config key is added here.
- Reuse is keyed by sha256 of the AC text and stores the rewrite body (not the numbered line), so a renumbered AC still reuses it. Kicked-back rows carry the full assessment next to `reason` and `missing`, and `Options.Store` lets the stage read them (the runner's `RunContext.Output` only exposes ok rows).
- Coverage of reused ACs: the lowest coverage the judge gave in the current pass applies to all ACs; with nothing scored the stored values are used.

## Blockers
- W-033 (determinism eval on the real model) is not built; the golden test here uses the mock judge only.
- The production composition root (`cmd/qa-worker`) does not register S02 yet; registering it and supplying `Options.AutoApply`/`Options.Store` is wiring outside this ticket's locks.

## Re-plans
<!-- none -->

## Verification
- `go test -race -count=1 -cover ./pkg/lib/stages/s02judge/...` ok, 92% statements; `go test ./pkg/lib/pipeline/... ./pkg/lib/stages/...` ok.
- `go vet` over the new packages ok; `gofmt -l` empty; `make forbidden` ok; `go run ./cmd/docs-check` ok.
- The pipeline runner validates every ok S02 output of the tests against `schemas/stage-S02.json` (a violation would fail the stage and the AC-3/AC-4 tests).
- `golangci-lint` is not installed on this VM; `make check` as a whole was not run.
