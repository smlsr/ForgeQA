---
area: platform
ticket: P-014
trigger: red-check
severity: low
status: new
seen-before: []
date: 2026-10-07
---
# scripts/forbidden.sh scans fixture modules too

**Pattern.** The Redis stream consumer of `fixtures/qa/go-service` called `redis.NewClient`, which `scripts/forbidden.sh` rejects outside `pkg/lib/bus`. The script greps every Go file under the repo (only `FORGEQA`, `testdata`, `bin` and similar directories are excluded), so a nested module with its own `go.mod` is still scanned even though `go list ./...` ignores it.

**Rule.** Code under `fixtures/` obeys the same forbidden-token list as product code. Use an equivalent that does not match the token (`redis.NewUniversalClient`) instead of editing the scanner, which is outside the ticket's locks.

**Check.** `scripts/forbidden.sh` exits 0 after adding any Go file under `fixtures/`.
