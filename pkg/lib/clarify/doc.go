// Package clarify is the clarification engine. When the agent cannot infer how
// to run, seed or reach something it asks numbered questions instead of
// guessing, and it never asks the same thing twice.
//
// The engine keeps five rules:
//
//   - Ask first looks the questions up in MEMORY (qa_answers and every other
//     section) by embedding similarity; a question that already has an answer is
//     answered from MEMORY and recorded as a memory hit, with no row and no ping.
//   - What is left becomes one qa_clarifications row. In mode ask the row is open
//     until clarification.ttlHours pass; it is delivered to the tracker as a
//     numbered comment, to the notifier and to the bus, and Ask returns
//     [ports.ErrAwaiting] so the runner parks the run.
//   - In mode assume_and_flag the row is assumed instead: each question gets a
//     recorded assumption, the run is not parked, and the assumptions come back
//     as RISK notes for the verdict.
//   - Answer stores one answer, writes it to MEMORY as a qa_answers entry of
//     confidence 1.0 and, when the last question is answered, resumes the run
//     exactly once at the stage that asked.
//   - Expire sweeps open rows past expires_at: the row is expired, the tracker
//     gets the unanswered questions, and the run is kicked back.
//
// Persistence is the [Store] interface, the bus is [bus.Publisher] and every
// other collaborator is a port, so the engine runs against the fakes.
package clarify
