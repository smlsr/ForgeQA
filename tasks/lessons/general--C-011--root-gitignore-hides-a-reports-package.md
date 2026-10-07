---
area: general
ticket: C-011
trigger: self-review
severity: medium
status: new
seen-before: []
date: 2026-10-07
---
# `reports/` in the root .gitignore also hides `pkg/lib/reports` and `templates/reports`

**Pattern.** The root `.gitignore` lists `reports/` for the CI output folder (`CI_REPORTS_DIR ?= reports`). An unanchored directory pattern matches at any depth, so `git add -A` silently skipped every new file of `pkg/lib/reports/` and `templates/reports/`. Only `tasks/C-011/PLAN.md` was staged; the code would have been missing from the commit.

**Rule.** After the first `git add -A`, compare `git status --short` with the files you wrote (`git status --short --ignored | grep '!!'`). A new directory that shows as ignored is added with `git add -f <dir>`. The proper fix is to anchor the pattern as `/reports/` in `.gitignore`, a one-line change for a ticket that owns that file; a ticket that does not own it force-adds and says so in its PR.

**Check.** `git check-ignore -v <new file>` prints nothing, or the files appear in `git diff --cached --stat` after `git add -f`.
