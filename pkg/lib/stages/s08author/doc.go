// Package s08author is pipeline stage S08, the authoring worker. For each
// authoring ticket it starts a sandbox session at the ticket's ref, runs a
// coding harness with the ticket, the selected skills, MEMORY and the write
// rules, reads RESULT.json, runs the subset of tests the harness wrote, checks
// the change with integrity, registers the new tests as library candidates,
// commits them on qa/{ticketRef}/pass{N} with the Forge-Ticket and
// Forge-QA-Pass trailers, pushes and opens or updates the pull request.
//
// The change leaves the sandbox as plain files: the worker copies each changed
// file into its own checkout of the repository, where integrity re-derives the
// diff from git, and only that checkout is committed and pushed. A violation
// reverts the checkout and nothing is pushed. In test_fix mode only the files
// the instruction names may change; any other file is reverted and the run is
// RISK.
//
// Worker holds the logic and knows nothing about the pipeline; Stage adapts it
// to pipeline.Stage.
package s08author
