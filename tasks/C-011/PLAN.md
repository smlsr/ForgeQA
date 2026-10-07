---
ticket: C-011
prompt: Implement C-011
branch: warp/C-011-FQA-260
status: verifying
updated: 2026-10-07T00:40
---
# C-011 — Reports engine: ledger aggregations, monthly report, weekly changelog, CSV

## Goal
`pkg/lib/reports` computes ledger aggregations, the monthly quality report (data model, HTML, cached PDF), the weekly changelog (selection, filters, persistence, markdown and HTML) and streaming CSV, over small `Source`, `Store` and `RowSource` interfaces with Postgres implementations.

## Acceptance criteria → tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `TestReports_AC1_MonthlyTotalsGoldenAndPDFCache` (+ model, golden, cache cases) | `go test -tags integration ./pkg/lib/reports/... -run AC1` | pass |
| AC-2 | `TestReports_AC2_ChangelogCustomerWeek` (+ DB persistence) | `go test -tags integration ./pkg/lib/reports/... -run AC2` | pass |
| AC-3 | `TestReports_AC3_MissingReleaseNotesListed` | `go test ./pkg/lib/reports/... -run AC3` | pass |
| AC-4 | `TestReports_AC4_CSVStreamsBoundedMemory` (+ header equals API fields) | `go test -tags integration ./pkg/lib/reports/... -run AC4` | pass |
| AC-5 | whole package | `go test ./pkg/lib/reports/...` | pass |

## Files (all inside lock units)
- `pkg/lib/reports/` — engine, aggregation, monthly, changelog, csv, pdf, Postgres store, tests, golden
- `templates/reports/` — embedded `monthly.html.tmpl`, `changelog.md.tmpl`, `changelog.html.tmpl`
- `images/qa-worker/pdf/` — Chromium install script, `forge-qa-pdf` wrapper and a standalone layer Dockerfile (K-013 owns `images/qa-worker/Dockerfile`, untouched)
- `docs/technical/connectors/reports-engine.md`
- `tasks/C-011/`

## Steps
- [x] 1. Plan
- [x] 2. Money, grouping, ledger aggregation
- [x] 3. Monthly model, template, PDF port with Chromium runner, cache
- [x] 4. Changelog selection, filters, persistence, templates
- [x] 5. CSV streaming writer and table column specs
- [x] 6. Postgres Source, Store, RowSource over dbtest
- [x] 7. Image layer, docs page
- [x] Verify: every AC command, `make check`, self-review

## Decisions
- The pack names `qa_ledger_daily`, which does not exist in `db/migrations`; ledger aggregation reads `qa_work_ledger` only (ticket says no data migration).
- `qa_output_renders` has no project column and a NOT NULL FK to `qa_runs`. Cache rows are anchored on the project's latest run, with id `<kind>:<projectId>:<month>`; a project without runs has nothing worth caching and the write is skipped. PDF bytes are stored base64 under kind `monthly_report_pdf`; HTML under `monthly_report`.
- Only closed months (end <= now) are cached, so the current month is always fresh.
- Merge time is not in the database (`qa_runs.ref` holds branch, commit, prUrl, prId). The Postgres source takes a `MergeLookup` (tracker/SCM backed, wired by A-020) and skips candidates without a merge time.
- `silent` notes are excluded for every audience; audience `customer` keeps customer+both, `internal` keeps internal+both, `all` keeps everything announced.
- CSV cells that start with `=`, `+`, `-`, `@` and are not numbers get a leading apostrophe (spreadsheet formula injection).

- Library CSV filters `area` and `ac` of `GET /v1/library` have no column path from `qa_test_assets`; only `skill` is implemented.
- `.gitignore` has `reports/` (unanchored), which hides `pkg/lib/reports` and `templates/reports`. The root file is outside the locks, so the files are force-added; see the lesson `general--C-011--root-gitignore-hides-a-reports-package`.

## Blockers
- Merge time of a pull request is in no table. The Postgres source takes a `MergeLookup` (tracker/SCM backed) that A-020 wires; until then the changelog from Postgres is empty. The engine and the fakes are fully tested.
- A pull request could not be opened by this agent (GitHub MCP write calls need approval and `gh` is read-only here); the branch is pushed.

## Verification
- `go test ./pkg/lib/reports/... -count=1` (no database): ok. `go test -tags integration ./pkg/lib/reports/... -count=1` (DATABASE_URL set to a database with db/migrations applied): ok; `-race` ok; 46 tests. Fix: the Postgres tests carry `//go:build integration` because CI Postgres has no schema.
- `go test ./... -count=1`: every package ok. `make fmt-check vet lint forbidden`: exit 0. `go run ./cmd/docs-check`: ok. `gitleaks git --log-opts=origin/main..HEAD`: no leaks.
- `docker build -f images/qa-worker/pdf/Dockerfile .` then `forge-qa-pdf` on the golden report: a 2 page PDF (`%PDF-1.4`, 85726 bytes) rendered by Chromium 154.
- Mutation check: removing the silent filter fails AC2 tests (unit and Postgres).
