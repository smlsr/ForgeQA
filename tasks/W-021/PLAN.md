---
ticket: W-021
prompt: Implement W-021
branch: warp/W-021-FQA-312
status: building            # planning | building | verifying | pr-open | partial (see Blockers)
updated: 2026-10-07T02:10
---
# W-021 — S11 dispose: render engine, Jira/PR write plan, queue XOR kick-back, assets

## Goal
S11 turns the S10 verdict into every output of the run (Jira comment, PR comment, verdict JSON, write plan, notifications), applies the disposition rule (FAIL/kicked_back go to engineering, pass/risk enter the manual queue), registers authored tests as library candidates and closes the run, all from bundle data only.

## Acceptance criteria → tests
| AC | Test name | Command (exactly as in the ticket) | Status |
|---|---|---|---|
| AC-1 | `TestS11_AC1_PassRendersPlansQueuesAndFinishes` | `go test ./pkg/lib/render/... ./pkg/lib/stages/s11dispose/...` | todo |
| AC-2 | `TestS11_AC2_FailKicksBackAndNeverQueues` | same | todo |
| AC-3 | `TestS11_AC3_RiskQueuesAndSkipWhenSkipsCleanPass` | same | todo |
| AC-4 | `TestS11_AC4_TicketlessPlansWouldWriteOnly` | same | todo |
| AC-5 | `TestS11_AC5_RegistersAuthoredTestsAsCandidates` | same | todo |
| AC-6 | `TestRender_AC6_Golden*`, `TestRender_AC6_LabelExclusiveForEveryOverall`, `TestS11_AC6_*` | same | todo |

## Files (all inside my lock units)
- `templates/render/` — embedded `jira_comment.md.tmpl`, `pr_comment.md.tmpl`, `check_summary.tmpl`, `slack.tmpl`
- `pkg/lib/render/` — engine (implements `ports.Renderer`), view model, labels, goldens
- `pkg/lib/stages/s11dispose/` — the stage, write plan, stores/ports it needs, tests
- `docs/technical/worker/s11-dispose.md`, `tasks/W-021/`

## Steps
- [x] 1. Plan, read spec (OUTPUTS, JIRA, BUS_EVENTS), W-001 runner contract
- [ ] 2. `templates/render` + `pkg/lib/render` engine, goldens for pass/fail/risk/kicked_back/ticketless
- [ ] 3. `s11dispose`: verdict decode, render + persist, write plan, label exclusivity
- [ ] 4. Disposition XOR (kick-back vs manual queue, skipWhen), events
- [ ] 5. Assets (library candidates), inventory ac map, ledger finalize, learner hook
- [ ] Docs: `docs/technical/worker/s11-dispose.md`
- [ ] Verify: AC command, `make check`, self-review
- [ ] RESULT.json filled, PR opened

## Decisions
- **Runner owns lock release and `run.finished`.** `pipeline.Runner.finish` already releases the ticket lock and publishes `run.finished` exactly once (W-001 AC1, integration test asserts 1). A stage that did the same would double-publish, and a `RunContext` carries no lock store. S11 therefore sets up everything those depend on (verdict, work-queue final state for FAIL) and the stage tests run through `pipelinetest` to prove the lock is gone and `run.finished` is published once with the verdict's overall and `prRef`.
- **Work-queue move for FAIL/kicked_back is done by S11** (`running -> kicked-back`); the runner's final-state guard then leaves it. For pass/risk the runner's own `done` move stands (same result), S11 does not pre-empt it.
- **Label for pass/risk is the verdict label** (`qa:pass` / `qa:risk`), as AC-1/AC-3 say, even when the run enters the manual queue; `qa:queued-manual` stays in the remove list.
- **Ticketless** = the run's ticket has no tracker key (`Ticket.Key == ""`, or no stored ticket and `TicketRef` is not shaped like a tracker key). Tracker plan is omitted, would-write entries list what a linked run would do, the PR comment is planned only when `ref.prUrl` is set, the check only when a commit is known.
- **Manual-queue `skipWhen`** is evaluated in S11 (`pass_and_no_risk`: overall pass and no per-AC `risk`), because the `ports.ManualQueue` contract only enqueues.
- **`queue.enqueued`** is published by S11 (BUS_EVENTS names qa-worker as publisher); `slaDueAt` = now + `manualQueue.slaHours` (default 24).
- **Asset content** comes from a `ContentSource` (default: `ports.Scm.GetFile` at the run's branch, else commit); provenance acIds and skill come from the S06 plan case whose `path` equals the added test path.
- **Pass history** is supplied by a `History` source (previous verdicts); without one the table says there are no earlier passes.
- Real writes (comment ids, check ids) belong to qa-poller (C-007), so `commentIds`/`checkIds` of 11-report.json stay empty; `labels`, `transitions` and `renderIds` list what the plan sets.

## Blockers
- GORM stores for `qa_output_renders`, `qa_inventory_ac_map` and verdict history, and the `cmd/qa-worker` wiring that registers S11, are not part of this ticket's lock units and no Postgres is available here; the stage depends on narrow interfaces (`RenderStore`, `Inventory`, `History`) with in-memory implementations.
- A-007 (manual queue implementation) and W-026 (learner) are not on `main`; S11 uses `ports.ManualQueue` and a `Learner` hook interface.

## Re-plans

## Verification

## Review
