// Package s11dispose is stage S11 of the pipeline: it turns the S10 verdict
// into the outputs of the run and decides where the run goes next.
//
// It renders the Jira comment, the pull request comment and the verdict JSON
// from the bundle (pkg/lib/render) and stores them in qa_output_renders. It
// builds a [WritePlan] (comment upsert by marker, fields, the one exclusive
// qa:* label, the transition, the pull request check and comment, the
// notifications) and keeps it in 11-report.json. The stage never calls the
// tracker or the source host: qa-poller performs the plan when run.finished
// arrives, so the worker does not wait on vendor latency. A ticketless run
// gets the same plan marked wouldWrite, with no tracker or SCM call in it.
//
// Disposition is exclusive. FAIL and kicked_back go to engineering: the work
// item becomes kicked-back, run.kicked_back is published and no manual-queue
// row is written. PASS and RISK enter the manual queue (unless
// manualQueue.skipWhen=pass_and_no_risk skips a clean pass) and
// queue.enqueued is published.
//
// The tests the authoring stage added are registered as library candidates
// with their provenance, linked to their acceptance criteria in the inventory,
// and the learner is told about the run. The pipeline runner then releases
// the ticket lock and publishes run.finished once.
package s11dispose
