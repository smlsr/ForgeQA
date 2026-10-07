---
ticket: W-021
prompt: Implement W-021
branch: warp/W-021-FQA-312
status: pr-open
updated: 2026-10-07T14:30
---
# W-021 — S11 dispose: render engine, Jira/PR write plan, queue XOR kick-back, assets

## Goal
`pkg/lib/render` renders every output from the bundle; `pkg/lib/stages/s11dispose` stores the renderings, builds the write plan in `11-report.json`, applies the FAIL-vs-manual-queue disposition, registers authored tests as library candidates, finalizes the bundle and calls the learner. The tracker and SCM writes themselves stay with qa-poller (C-007).

## Acceptance criteria → tests
| AC | Tests | Command | Status |
|---|---|---|---|
| AC-1 | `TestS11_AC1_passVerdictRendersEnqueuesAndFinishes`, `TestRender_AC1_jiraCommentCarriesTheLivingSections` | `go test ./pkg/lib/render/... ./pkg/lib/stages/s11dispose/... -run AC1` | pass |
| AC-2 | `TestS11_AC2_failVerdictKicksBackAndNeverEntersTheManualQueue`, `TestLabels_AC2_exactlyOneExclusiveLabelForEveryOverall` | `-run AC2` | pass |
| AC-3 | `TestS11_AC3_riskEntersTheQueueAndSkipWhenKeepsCleanPassOut`, `TestS11_AC3_withoutSkipWhenACleanPassIsQueued` | `-run AC3` | pass |
| AC-4 | `TestS11_AC4_ticketlessPlanIsWouldWrite` (3 cases), `TestRender_AC4_ticketlessCommentSaysWouldWrite` | `-run AC4` | pass |
| AC-5 | `TestS11_AC5_authoredTestsBecomeLibraryCandidates`, `TestS11_AC5_anUnreadableAssetIsAWarningNotAFailure` | `-run AC5` | pass |
| AC-6 | `TestRender_AC6_*` (goldens for pass/fail/risk/kicked_back/ticketless, determinism, redaction), `TestS11_AC6_*` (XOR for every overall, bundle and ledger, learner, signed links, store idempotency), `TestS11Integration_AC1_*` (tag `integration`) | `go test ./pkg/lib/render/... ./pkg/lib/stages/s11dispose/...` | pass |

## Files (all inside the lock units)
- `pkg/lib/render/{doc,render,view,labels}.go`, `render_test.go`, `testdata/*.golden`
- `templates/render/{embed.go,jira_comment.md.tmpl,pr_comment.md.tmpl,check_summary.tmpl,slack.tmpl}`
- `pkg/lib/stages/s11dispose/{doc,dispose,plan,assets,store,store_gorm}.go` and tests
- `docs/technical/worker/s11-dispose.md`, `tasks/W-021/`

## Steps
- [x] 1. Read ticket, OUTPUTS.md, JIRA.md, BUS_EVENTS.md, pipeline runner, ports, library, workqueue
- [x] 2. Templates and `pkg/lib/render` (views, labels, goldens)
- [x] 3. `s11dispose` plan builder, disposition, assets, stores
- [x] 4. Tests per AC against the real runner with in-memory fakes
- [x] 5. Gorm store integration test against the compose Postgres
- [x] 6. Technical page
- [x] 7. Verify: tests with -race, golangci-lint, fmt-check, forbidden, docs-check

## Decisions
- The runner already publishes `run.finished` once and releases the lock after the last stage, and keeps a final work item as it is. S11 therefore moves the work item (`kicked-back` or `done`) but does not publish `run.finished` or release the lock itself; the tests prove both through the real runner.
- `queue.enqueued` is published by the real manual queue (A-007 `Enqueue`). The fake `ports.ManualQueue` does not publish, so the tests use a double that follows the A-007 contract. S11 does not publish it, to avoid a duplicate.
- `skipWhen` is applied in S11 as well as in A-007, because the port fake ignores it and the AC needs "no row".
- `kicked_back` verdict: label `qa:needs-clarification`, transition `needsClarification`; a `running` verdict has no outcome and fails the stage.
- `ports.Scm.SetStatus` has no neutral state: RISK is `pending`.
- A ticketless run is one whose local ticket has no tracker key (or, with no local ticket, S00 source other than `jira`). It plans no tracker part and no check; the PR comment only when `ref.prUrl` exists. A dry-run option is not stored on the run, so dry runs are not detected.
- The pass-history input is a `Store.PreviousVerdicts` read (qa_verdicts joined to qa_runs), the only way to get earlier bundles' verdicts.
- Authored test content is read from the SCM at `ref.commit` (else branch); the skill and criteria come from the S06 case with the same path. Anything unreadable is a warning in `11-report.json`.
- Bugbot 1/3: `bundleOf` now copies `StartedAt`/`EndedAt` (and id, cost) of this run's ok rows onto the stage results the renderer reads. `pipeline.RunContext` keeps its rows private and `pipeline/` is outside the lock, so S11 reads them through the optional `Deps.Stages` (`StageResults`, satisfied by `pipeline.Store`). Rows of the previous pass are not used, so an earlier pass's clock never stretches the duration.
- No new metric: the otel catalog is outside the lock units and rejects unknown names.

## Blockers
- Not registered in `cmd/qa-worker`: the stage needs `s11dispose.NewGormStore(db)`, `Deps.Stages` set to the worker's `pipeline.Store` (else the header has no duration), and a `s11dispose.Register` call; `cmd/` is outside the lock units.
- `queue.enqueued` and the real manual queue depend on A-007; only the port and its fake are on main.
- `learner` is a package interface until W-026 lands.
- qa-poller (C-007) applies the plan; its `11-report.applied.json` is not part of this ticket.

## Verification
- `go test ./pkg/lib/render/... ./pkg/lib/stages/s11dispose/... -race -cover`: ok.
- `go test -tags integration ./pkg/lib/stages/s11dispose/ -run Integration` against the compose Postgres: ok.
- `golangci-lint run` (also with `-tags integration`), `make fmt-check vet forbidden`, `go run ./cmd/docs-check`: clean.
- Bugbot fix: `TestS11_AC1_persistedStageTimingsRenderTheDuration` fails without the copy (no duration) and passes with it (`2m30s`); `TestS11_AC1_noStageSourceKeepsTheHeaderWithoutDuration` covers the unwired case.
- `go test ./pkg/lib/pipeline/... ./cmd/...`: ok.

## Re-plans
<!-- none -->

## Review
Self-review: everything is inside the lock units; no tracker or SCM call is made; rendered text is redacted; no time or map-order dependence (goldens are byte-stable); asset and bundle problems cannot fail a finished verdict.
