// Package render turns a run bundle into the outputs people read: the living
// Jira comment, the pull request comment, the check summary, the Slack message
// and the verdict JSON (FORGEQA/spec/OUTPUTS.md).
//
// The inputs are bundle files only: the verdict (10-verdict.json), the ticket,
// the stage outputs, the verdicts of earlier passes and the ledger totals. The
// same input always gives the same text, so the console, Jira and the pull
// request never disagree. Templates live in templates/render and are embedded.
//
// Labels computes the exclusive qa:* label a verdict gets: exactly one is set
// and the other four are removed.
package render
