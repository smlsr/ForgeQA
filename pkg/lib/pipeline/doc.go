// Package pipeline runs the FORGE-QA stage graph S00-S11 (FORGEQA/spec/PIPELINE.md).
//
// The worker (cmd/qa-worker) subscribes run.started and run.resumed on the
// bus and hands each event to a [Runner]. The runner loads the run into a
// [RunContext], decides which stages to run ([Plan]), and for each one:
//
//   - checks that the run was not cancelled and that its budget holds,
//   - moves the qa_work_queue item with pkg/lib/workqueue,
//   - calls [Stage.Run] under a per-stage timeout and an OpenTelemetry span,
//   - validates the output against schemas/stage-<id>.json,
//   - writes exactly one qa_stage_results row and publishes stage.completed,
//   - stops on fail, kicked_back or awaiting.
//
// A stage that cannot continue until a person acts returns [ErrAwaiting]; the
// runner parks the run and a later run.resumed continues from that stage. A
// stage that must stop for the ticket author calls [KickBack]. Stage tickets
// replace a stub with [Register]; [pipelinetest] runs any stage set against
// in-memory fakes.
package pipeline
