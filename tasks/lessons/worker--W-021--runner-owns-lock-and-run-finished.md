---
area: worker
ticket: W-021
trigger: self-review
severity: low
status: new
seen-before: []
date: 2026-10-07
---
# A stage must not repeat what the runner's finish already does

**Pattern.** The ticket text for S11 lists "release lock" and "publish run.finished". `pipeline.Runner.finish` already does both exactly once for every run (W-001 asserts `run.finished == 1`), and a `RunContext` carries no lock store. A stage that did the same would double-publish `run.finished`, so qa-poller and the notifier would act twice.

**Rule.** Before implementing a lifecycle side effect named in a stage ticket, grep `pkg/lib/pipeline/runner.go` for it. If the runner owns it, the stage only prepares what the runner reads (verdict, final work-item state) and the stage test runs through `pipelinetest` to prove the effect happened once.

**Check.** `grep -n "run.finished\|ReleaseLock" pkg/lib/pipeline/runner.go` and a stage test that counts `bus.TypeRunFinished` events through the harness.
