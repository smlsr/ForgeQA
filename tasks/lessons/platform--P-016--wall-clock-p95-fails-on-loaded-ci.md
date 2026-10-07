---
area: platform
ticket: P-016
trigger: red-ci
severity: medium
status: new
seen-before: []
date: 2026-10-06
---
# A wall-clock p95 budget fails on a loaded CI runner

**Pattern.** `TestPolicy_NFR1_EvaluateP95UnderOneMillisecond` timed each call with the wall clock. `make ci` runs every package's tests in parallel, so on GitHub the best of eight rounds had a p95 of 1.55 ms against a 1 ms budget (0.5 ms unloaded). Retrying rounds does not help when the contention lasts the whole test.

**Rule.** Time a latency budget on the CPU clock of the thread (`CLOCK_THREAD_CPUTIME_ID` with `runtime.LockOSThread`), keep the budget and the percentile, and fall back to the wall clock only where no thread clock exists. A real slowdown burns more CPU per call, so the test still fails.

**Check.** Run the test with 16 busy loops in the background: it must pass; inject a 1.5 ms spin into the code under test: it must fail.
