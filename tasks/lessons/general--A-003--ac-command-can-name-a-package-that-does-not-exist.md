---
area: general
ticket: A-003
trigger: re-plan
severity: low
status: new
seen-before: []
date: 2026-10-07
---
# An AC test command can name a package the repo does not have

**Pattern.** A-003's AC-5 runs `go test ./pkg/lib/queue/... ./cmd/qa-api/...`, but the work queue state machine lives in `pkg/lib/workqueue`. `go test` fails with `lstat ./pkg/lib/queue/: no such file or directory` before any test runs, so the AC cannot be proven even with every test green.

**Rule.** Run every AC command exactly as written at the start, not at the end. When it names a path that does not exist, create the smallest real package that belongs there (code and tests, not an empty directory) and record the choice in PLAN.md Decisions.

**Check.** The command in the ticket's AC exits 0 and prints one `ok` line per package it names.
