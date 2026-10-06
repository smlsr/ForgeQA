---
area: general
ticket: U-020
trigger: re-plan
severity: low
status: new
seen-before: []
date: 2026-10-06
---
# Work in your own git worktree when other agents share the clone

**Pattern.** Several agents ran in one clone at `/workspace`. Another agent switched the checked-out branch, so a plan commit meant for `warp/U-020-FQA-233` landed on `warp/P-002-FQA-228`, and staged files sat in an index every agent shares.

**Rule.** Right after the claim, run `git worktree add /tmp/wt-<TEMP_ID> <branch>` and do all edits, installs and commits there. Never leave staged or untracked work in the shared checkout. Check `git branch --show-current` before every commit.

**Check.** `git -C <your worktree> branch --show-current` prints your ticket branch, and `git log --oneline origin/main..<branch>` lists only your commits.
