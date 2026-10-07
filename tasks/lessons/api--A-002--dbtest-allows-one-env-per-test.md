---
area: api
ticket: A-002
trigger: other
severity: low
status: new
seen-before: []
date: 2026-10-07
---
# `dbtest.New` twice in one test hangs on the seeded tenant rows
**Pattern.** A test that looped over cases and called a rig constructor (which calls `dbtest.New`) for each case blocked forever: each `dbtest.New` opens a transaction that upserts the same `qa_tenants` and `qa_projects` rows and holds their locks until the test ends, so the second call waits on the first.
**Rule.** Call `dbtest.New` once per test function. To exercise several inputs, reuse the rig and undo the state between them (for example cancel each run to release its ticket lock), or split the cases into separate tests. A test that must commit and use several connections (a concurrency test) opens its own `db.Open` pool, arranges unique ids and deletes them in `t.Cleanup`.
**Check.** `go test ./pkg/lib/runs/... -count=1` finishes in seconds; a hang with a `Lock transactionid` wait on `INSERT INTO "qa_tenants"` in `pg_stat_activity` is this mistake.
