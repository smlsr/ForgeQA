// Package reports turns stored QA data into the reports leaders read: ledger
// aggregations of what QA costs, the monthly printable quality report, the weekly
// changelog built from ticket release notes, and CSV exports of the console
// tables. Every number comes from rows in the database, never from a model, so
// the figure in a meeting matches the figure in Jira.
//
// The Engine reads through three small interfaces. Source returns rows for a
// window, Store persists changelog entries and caches renders, RowSource streams
// the rows of a table. Postgres implements all three on top of pkg/lib/db; tests
// use in-memory versions. The monthly PDF comes from a PDFRenderer, in the worker
// image headless Chromium (ChromiumPDF).
//
// Nothing here writes PII. Reports name tickets, areas, test paths and counts,
// never people.
package reports
