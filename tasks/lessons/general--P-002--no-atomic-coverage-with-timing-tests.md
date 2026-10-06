---
area: quality
ticket: P-002
trigger: red-ci
severity: low
status: new
seen-before: []
date: 2026-10-06
---
# Do not run the whole repo under `-covermode=atomic` while timing tests exist

**Pattern.** `make ci` ran `go test -covermode=atomic` over every package. Atomic counters slowed the byte-scanning loops in `pkg/util/redact`, and `TestRedact_NFR1_String4KiBp95` failed at 195 us against a 50 us budget (about 6 us without coverage). The test passes with `-covermode=count`.

**Rule.** The CI coverage run uses `-covermode=count` (variable `CI_COVER_MODE`) unless the race detector is on. A test with a latency budget must skip under instrumentation it cannot meet, or CI must not add that instrumentation.

**Check.** `make ci` exits 0 with a coverage profile whose first line is `mode: count`.
