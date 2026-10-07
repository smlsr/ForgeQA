---
area: console
ticket: U-001
trigger: re-plan
severity: medium
status: new
seen-before: []
date: 2026-10-06
---
# Removing queries on a project switch must spare the new project's queries

**Pattern.** The project-switch hook removed every cache entry that was not tenant-wide, then invalidated. When the first project was selected after sign-in, the page had already started its skills query for that project, so the removal deleted a query that an observer still held. The observer never refetched, the skills list stayed empty and the Voice item never appeared.

**Rule.** On a project switch remove only entries of other projects (`key[0]` is neither `tenant` nor the new project id) and invalidate the rest. Never `removeQueries` for the key you are about to read.

**Check.** `src/app/switcher.test.tsx` (AC-1) asserts the old project's entries are gone and the new project's skills request is sent; `src/app/nav.test.tsx` (AC-3) shows Voice after invalidation.
