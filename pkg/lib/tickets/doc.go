// Package tickets is the one ticket parser of FORGE-QA.
//
// Every ticket source goes through Parse: a Jira issue (ADF or wiki
// description), pasted markdown written to template v3, the expanded JSON of the
// Jira batch schema, or a local .md/.json file. All of them end as the same
// common.Ticket, so the S01 gate behaves the same whatever the source and
// ticketless projects work. Render writes a ticket back as canonical v3
// markdown for write-back and Parse reads that markdown back to an equal ticket.
//
// Structural runs the structural part of the S01 completeness gate. Merge
// applies a workbench edit and assigns AC numbers: an AC number is never
// renumbered or reused, and (proposed) and (declined) ACs stay in place.
//
// The package is pure: no database, no network, no clock. The API handlers
// (cmd/qa-api/handlers/tickets) and the worker both call it.
package tickets
