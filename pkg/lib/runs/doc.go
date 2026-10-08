// Package runs is the run lifecycle behind the runs API: start a run under the
// per-ticket lock with its pass number, start one phase, read runs, stream
// their progress, cancel and resume.
//
// Service writes qa_runs, qa_work_queue, qa_locks and qa_audit inside a
// db.WithTenant transaction, so row level security scopes every query to the
// caller's tenant, and publishes com.forgeqa.run.started, run.resumed and
// run.finished on the bus after the transaction commits. Hub is the in-process
// fan-out that the qa-api bus subscriber feeds with stage.completed,
// run.awaiting and run.finished events and that SSE streams read.
//
// A run that the caller may not see is ErrNotFound, whether it exists in
// another project or not at all, so an id never confirms that a run exists.
package runs
