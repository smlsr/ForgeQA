---
area: general
ticket: A-003
trigger: re-plan
severity: medium
status: new
seen-before: []
date: 2026-10-07
---
# An AC test command that names a directory needs that directory

**Pattern.** AC-5 ran `go test ./pkg/lib/queue/... ./cmd/qa-api/... -run Work|Dashboard`, and I first decided not to create `pkg/lib/queue` because it was outside the lock units, assuming Go would skip a pattern that matches nothing. Go 1.23 stops with `lstat ./pkg/lib/queue/: no such file or directory` and runs no test at all.

**Rule.** Run every AC command exactly as the ticket writes it before settling the file layout. If it names a package path, that path must exist and hold tests that match the `-run` filter; the ticket text wins over a lock list that omits it.

**Check.** The literal command exits 0 and `go test -v` lists at least one test per named package.
