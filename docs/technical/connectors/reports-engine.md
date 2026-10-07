---
title: Reports engine
ticket: C-011
audience: technical
related: [P-007, P-018, K-013]
updated: 2026-10-07
---
# Reports engine

`pkg/lib/reports` turns stored QA rows into the reports leaders read: spend per PR, ticket, stage, model and skill; the monthly quality report as HTML and PDF; the weekly changelog built from ticket release notes; and CSV exports of the console tables. Every figure is a sum over rows in the database, so the number in a meeting equals the number in Jira. The API ticket (A-020) exposes it; the scheduler ticket (C-007) runs the weekly and monthly jobs.

## How it works

```mermaid
flowchart LR
  API[A-020 handlers] --> E[reports.Engine]
  SCH[C-007 schedules] --> E
  E --> S[Source: ledger, runs, flaky, queue, strategies, merged tickets]
  E --> T[templates/reports]
  E --> P[PDFRenderer]
  E --> ST[Store: qa_changelog_entries, qa_output_renders]
  E --> R[RowSource: paged table reads]
  P --> C[forge-qa-pdf: headless Chromium]
```

- **Ledger.** `Ledger(project, from, to, groupBy)` sums `qa_work_ledger` rows created in `[from, to)` by `pr`, `ticket`, `run`, `stage`, `model`, `skill` or `day`. Money stays in micros (`int64`) until the last step; `FormatUSD` writes at least two and at most six decimals. Groups are ordered by spend, then key. The totals are summed from the rows, so they equal the sum of the groups to the micro.
- **Monthly.** `Monthly(project, "2026-09")` builds a `MonthlyModel` (runs, `byOverall`, kicked-back rate, mean time to verdict, cost by stage, model and skill, top flaky tests, weekly coverage trend, integrity failures, manual queue SLA stats, strategy outcomes, top areas) and renders `monthly.html.tmpl`: print CSS, no external asset, no person named. The PDF comes from the `PDFRenderer`.
- **Cache.** A closed month is rendered once. HTML is stored in `qa_output_renders` as kind `monthly_report`, the PDF (base64) as `monthly_report_pdf`, both keyed by project and month. The next call returns them without calling the renderer. The current month is never cached.
- **Changelog.** `Changelog(project, "2026-W39", audience)` asks the `Source` for tickets with a merge time in the ISO week, keeps those that passed QA, drops `silent` notes and notes for another audience, caps the description at 280 characters and the impacts at 3, saves the entries to `qa_changelog_entries` (upsert by project, ticket and week) and renders `changelog.md.tmpl` and `changelog.html.tmpl` grouped by area. A passed and merged ticket without a release-notes block is listed under **Missing release notes** with its key, so its author can fix it.
- **CSV.** `CSV(w, project, table, filters)` writes the header, then streams rows from a `RowSource` that reads 500 rows per query by id. The writer flushes every 500 rows, so memory does not grow with the table. Cells that start with `=`, `+`, `-` or `@` and are not numbers get a leading apostrophe so a spreadsheet does not run them.

```mermaid
sequenceDiagram
  participant Caller
  participant E as Engine
  participant St as Store
  participant P as PDFRenderer
  Caller->>E: Monthly(project, 2026-09)
  E->>E: build model from Source rows
  E->>St: GetRender(monthly_report, 2026-09)
  alt cached
    St-->>E: html and pdf
  else miss
    E->>P: HTMLToPDF(html)
    P-->>E: pdf
    E->>St: PutRender(html), PutRender(pdf)
  end
  E-->>Caller: model, html, pdf
```

## Interfaces

| Call | Returns |
|---|---|
| `Engine.Ledger(ctx, project, from, to, groupBy)` | `LedgerReport{Groups, Totals}` |
| `Engine.Monthly(ctx, project, month)` | `MonthlyReport{Model, HTML, PDF, Cached}` |
| `Engine.Changelog(ctx, project, week, audience)` | `ChangelogResult{Entries, Areas, Missing, Markdown, HTML}` |
| `Engine.CSV(ctx, w, project, table, filters)` | rows written |

`Deps` takes a `Source`, a `Store`, an optional `RowSource` and `PDFRenderer`, and a `clock.Clock`. `NewPostgres(db, mergeLookup)` implements `Source`, `Store` and `RowSource` over `pkg/lib/db` (every call runs through `WithSystem`). `ChromiumPDF` implements `PDFRenderer`. Audience `customer` keeps notes for customers and for both, `internal` keeps internal and both, `both` keeps every announced note.

CSV tables and their columns (the field names of the list endpoint's item schema in `api/openapi/forge-qa.yaml`):

| Table | Columns | Filters |
|---|---|---|
| `runs` | id, projectId, ticketRef, pass, status, mode | ticketRef, status, mode, from, to |
| `ledger` | id, runId, kind, stage, model, skillKey, ticketRef, prRef, tokensIn, tokensOut, costUsdMicros, wallMs, createdAt | stage, model, skill, ticketRef, prRef, from, to |
| `queue` | id, runId, state, slaDueAt | state |
| `library` | id, skillKey, path, name, reusable | skill |
| `inventory` | id, path, kind, flakeScore, lastSeenAt | kind |
| `audit` | id, actor, action, createdAt | actor, action, from, to |

An unknown table or filter returns `ports.ErrInvalid`. `from` and `to` take RFC 3339 or `YYYY-MM-DD`.

## Data

Reads: `qa_work_ledger`, `qa_runs`, `qa_verdicts` (overall, integrity checks, coverage delta), `qa_tickets_local` (areas, release notes, tracker key), `qa_inventory_files` (flake score), `qa_manual_queue` and `qa_manual_reviews` (decision time), `qa_strategy_selections`, `qa_test_assets`, `qa_audit`.

Writes: `qa_changelog_entries` and `qa_output_renders`. No migration. `qa_output_renders` has no project column and needs a run, so a cache row hangs from the project's latest run and its id is `<kind>:<projectId>:<key>`. A project with no run has nothing to cache: the report is still returned and the write is skipped.

Row level security isolates tenants, not projects of one tenant, so every query names the project.

Merge times are not stored. `qa_runs.ref` holds branch, commit and pull request ids only. `NewPostgres` takes a `MergeLookup` backed by the tracker or source-control port (wired in A-020); a ticket without a merge time is not in the changelog, and without a `MergeLookup` the changelog is empty. Only tickets whose last pass lies within 56 days before the week are asked.

## Configuration

No config keys. The project time zone is `Options.Location` (default UTC): months and ISO weeks start at its midnight. The schedules (changelog Monday 06:00 project time, monthly on the 1st) belong to C-007.

## Failure modes

| Failure | Result |
|---|---|
| Bad `month`, `week`, `groupBy`, audience, table or filter | `ports.ErrInvalid`, nothing written |
| `Source` or `Store` error | returned wrapped; nothing is cached |
| Chromium missing, crashed or wrote no PDF | `Monthly` returns the error; HTML is not cached without its PDF |
| Release-notes block that does not parse | the ticket is listed under Missing release notes |
| Row source fails mid-stream | `CSV` returns the rows written so far and the error; the file is incomplete |

## Observability

The engine writes no logs of its own and no spans; the caller owns the request span. Errors carry the failing step (`reports: monthly pdf: ...`). Reports hold ticket keys, area slugs, test paths and counts, never people, prompts or artifact bytes.

## Run and test locally

```bash
go test ./pkg/lib/reports/... -count=1          # no database needed
make schema                                     # compose Postgres with the migrations
go test -tags integration ./pkg/lib/reports/... -count=1   # adds the Postgres tests
go test ./pkg/lib/reports/... -run AC1 -update   # rewrite testdata/monthly-2026-09.golden.html
```

The golden file is compared after the `Generated: <date>` line is normalised. The Postgres tests (`postgres_test.go`) carry the `integration` build tag because they need a database with `db/migrations` applied; `DATABASE_URL` points them at another database.

The PDF layer is `images/qa-worker/pdf`: `install-chromium.sh` installs Chromium and fonts, `forge-qa-pdf IN.html OUT.pdf` runs `chromium --headless --print-to-pdf`, and its `Dockerfile` builds a standalone layer (`docker build -f images/qa-worker/pdf/Dockerfile .`). The worker image takes the layer in K-013's Dockerfile. `--no-sandbox` is set because the worker container is the sandbox.
