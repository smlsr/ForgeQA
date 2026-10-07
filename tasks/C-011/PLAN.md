---
ticket: C-011
prompt: Implement C-011
branch: warp/C-011-FQA-260
status: building
updated: 2026-10-07T00:40
---
# C-011 — Reports engine: ledger aggregations, monthly report, weekly changelog, CSV

## Goal
`pkg/lib/reports` computes ledger aggregations, the monthly quality report (data model, HTML, cached PDF), the weekly changelog (selection, filters, persistence, markdown and HTML) and streaming CSV, over small `Source`, `Store` and `RowSource` interfaces with Postgres implementations.

## Acceptance criteria → tests
| AC | Test name | Command | Status |
|---|---|---|---|
| AC-1 | `TestReports_AC1_MonthlyTotalsGoldenAndPDFCache` (+ model, golden, cache cases) | `go test ./pkg/lib/reports/... -run AC1` | todo |
| AC-2 | `TestReports_AC2_ChangelogCustomerWeek` (+ DB persistence) | `go test ./pkg/lib/reports/... -run AC2` | todo |
| AC-3 | `TestReports_AC3_MissingReleaseNotesListed` | `go test ./pkg/lib/reports/... -run AC3` | todo |
| AC-4 | `TestReports_AC4_CSVStreamsBoundedMemory` (+ header equals API fields) | `go test ./pkg/lib/reports/... -run AC4` | todo |
| AC-5 | whole package | `go test ./pkg/lib/reports/...` | todo |

## Files (all inside lock units)
- `pkg/lib/reports/` — engine, aggregation, monthly, changelog, csv, pdf, Postgres store, tests, golden
- `templates/reports/` — embedded `monthly.html.tmpl`, `changelog.md.tmpl`, `changelog.html.tmpl`
- `images/qa-worker/pdf/` — Chromium layer and `forge-qa-pdf` wrapper for the worker image (K-013 owns the Dockerfile)
- `docs/technical/connectors/reports-engine.md`
- `tasks/C-011/`

## Steps
- [x] 1. Plan
- [ ] 2. Money, grouping, ledger aggregation
- [ ] 3. Monthly model, template, PDF port with Chromium runner, cache
- [ ] 4. Changelog selection, filters, persistence, templates
- [ ] 5. CSV streaming writer and table column specs
- [ ] 6. Postgres Source, Store, RowSource over dbtest
- [ ] 7. Image layer, docs page
- [ ] Verify: every AC command, `make check`, self-review

## Decisions
- The pack names `qa_ledger_daily`, which does not exist in `db/migrations`; ledger aggregation reads `qa_work_ledger` only (ticket says no data migration).
- `qa_output_renders` has no project column and a NOT NULL FK to `qa_runs`. Cache rows are anchored on the project's latest run, with id `<kind>:<projectId>:<month>`; a project without runs has nothing worth caching and the write is skipped. PDF bytes are stored base64 under kind `monthly_report_pdf`; HTML under `monthly_report`.
- Only closed months (end <= now) are cached, so the current month is always fresh.
- Merge time is not in the database (`qa_runs.ref` holds branch, commit, prUrl, prId). The Postgres source takes a `MergeLookup` (tracker/SCM backed, wired by A-020) and skips candidates without a merge time.
- `silent` notes are excluded for every audience; audience `customer` keeps customer+both, `internal` keeps internal+both, `all` keeps everything announced.
- CSV cells that start with `=`, `+`, `-`, `@` and are not numbers get a leading apostrophe (spreadsheet formula injection).

## Blockers
none

## Verification
(see RESULT.json)
