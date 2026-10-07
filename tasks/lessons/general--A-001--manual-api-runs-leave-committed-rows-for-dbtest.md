---
area: general
ticket: A-001
trigger: self-review
severity: low
status: new
seen-before: []
date: 2026-10-07
---
# A manual run against the shared test database makes `dbtest` tests fail

**Pattern.** `dbtest` rolls everything back, but running qa-api by hand against the same `DATABASE_URL` commits rows (a `DEMO` project, an archived `p-hos`). The next `go test` then failed with unique violations and wrong list sizes, which looked like regressions in the code.

**Rule.** Do manual API runs against a second database (`createdb forgeqa_manual`, `DATABASE_URL=.../forgeqa_manual`), or drop and recreate the test database (`scripts/install-schema.sh`) after a manual run.

**Check.** `psql -c 'select count(*) from qa_projects'` on the test database returns 0 before `go test`.
