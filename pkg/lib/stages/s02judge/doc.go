// Package s02judge is pipeline stage S02, the acceptance-criteria sufficiency
// judge (FORGEQA/spec/PIPELINE.md, "S02 AC sufficiency").
//
// A ticket can be complete and still untestable: criteria that are ambiguous,
// unobservable, unbounded or unmeasurable produce tests that prove nothing. The
// [Stage] asks the qa-judge model (temperature 0) to score every countable AC on
// five dimensions, derives a verdict per AC and for the set from the thresholds
// (every dimension at least 3, mean at least 3.8), proposes Given/When/Then
// rewrites and missing negative, edge and NFR criteria, and then either kicks the
// ticket back with pipeline.KickBack or, when the project allows it, edits the
// description itself.
//
// The stage never calls a vendor SDK: scoring goes through ports.Models and every
// tracker write through ports.Tracker, so it runs against the fakes in
// pkg/lib/ports/fakes.
package s02judge
