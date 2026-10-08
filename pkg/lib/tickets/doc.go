// Package tickets is the one ticket parser of FORGE-QA.
//
// Every ticket source goes through Parse: pasted markdown in template v3,
// expanded JSON (ForgeQaJiraBatchExpanded ticket objects), a Jira issue as the
// tracker returns it (description in ADF or wiki markup), and a local file. The
// result is a normalized common.Ticket, so the structural gate (Structural)
// judges a Jira ticket and a pasted one the same way, and Render writes the
// canonical markdown back for write-back to the tracker.
//
// Parse, Render, Structural and Apply are pure: no database, no clock, no
// network. The worker reuses them. The Store interface and its implementations
// keep tickets in qa_tickets_local.
package tickets
