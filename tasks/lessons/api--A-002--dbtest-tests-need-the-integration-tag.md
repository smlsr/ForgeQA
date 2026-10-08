---
area: api
ticket: A-002
trigger: red-ci
severity: medium
status: new
seen-before: []
date: 2026-10-07
---
# Tests that call `dbtest.New` fail `make ci` without the `integration` tag
**Pattern.** The runs service and handler tests called `dbtest.New` with no build tag. They passed against the scratch Postgres on the agent's machine, but `make ci` runs `go test ./...` on a runner whose database has no schema, so every case failed with `qa_projects has no row level security policy`.
**Rule.** Every `_test.go` file that needs Postgres (it calls `dbtest.New` or a helper that does) starts with `//go:build integration`. Tests that need only fakes stay untagged so `make ci` still runs them. Document `go test -tags integration ...` as the AC command and run it against a database with `make schema` applied.
**Check.** `go test ./pkg/lib/runs/... ./cmd/qa-api/handlers/runs/... -count=1` passes with `DATABASE_URL` unset and no Postgres running; `grep -L 'go:build integration' $(grep -rl dbtest.New --include=*_test.go .)` prints nothing.
