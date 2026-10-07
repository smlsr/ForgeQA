---
area: general
ticket: P-003
trigger: re-plan
severity: high
status: new
seen-before: []
date: 2026-10-06
---
# Work in your own git worktree, never in the shared /workspace checkout

**Pattern.** Parallel Shuttles share one clone at `/workspace`. Another agent switched the checked-out branch from under me, and its untracked files (`pkg/util/ids`) broke my `go build ./...` and `go mod tidy`. A commit made there would have landed on someone else's branch.

**Rule.** First action after the claim: `git worktree add /tmp/wt-<TEMP_ID> -b <branch> origin/<base>` (or check out the claimed branch there) and do every edit, build and commit inside that directory. Treat `/workspace` as read-only reference (rules, untracked bootstrap files).

**Check.** `git -C <your dir> branch --show-current` equals your branch before each commit, and `git worktree list` shows your path.
