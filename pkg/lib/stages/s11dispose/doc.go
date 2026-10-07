// Package s11dispose is stage S11 of the pipeline (FORGEQA/spec/PIPELINE.md):
// the last stage of a run.
//
// It renders every output from the S10 verdict (pkg/lib/render), stores the
// Jira comment, the pull request comment and the verdict JSON in
// qa_output_renders, and builds the [WritePlan]: the comment upsert, tracker
// fields, the one exclusive qa:* label, the transition, the pull request check
// and comment, and the notifications. The plan goes into 11-report.json.
// qa-poller (C-007) applies it when run.finished arrives, so the worker never
// waits on a tracker or SCM vendor. A ticketless run plans no tracker write and
// lists what it would have written.
//
// S11 then applies the disposition rule: FAIL and kicked-back verdicts go to
// engineering (work item kicked-back, run.kicked_back published, no manual
// queue row), PASS and RISK enter the manual queue unless manualQueue.skipWhen
// keeps a clean PASS out and the work item is done. Tests authored in S08
// become library candidates with provenance, the inventory learns which
// criteria they prove, the bundle gets ledger.json and bundle.json, and the
// learner is told. run.finished and the ticket lock are the runner's: it
// publishes the event once and releases the lock after S11 returns.
package s11dispose
