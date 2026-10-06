---
area: general
ticket: P-003
trigger: re-plan
severity: low
status: new
seen-before: []
date: 2026-10-06
---
# Run `go mod tidy` only in a tree that holds your changes alone

**Pattern.** `go mod tidy` scans every package in the working tree. In the shared checkout it added `github.com/oklog/ulid/v2` because another ticket's untracked `pkg/util/ids` imported it, which would have put a foreign dependency into my PR.

**Rule.** Add dependencies with `go get <module>@<version>` and tidy only inside your own worktree. Read `git diff go.mod go.sum` before committing and keep only lines your code needs.

**Check.** `git diff go.mod` lists only modules your packages import.
