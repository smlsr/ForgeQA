// Package verdict is the model-free half of stage S10. It classifies failed
// tests with deterministic rules, derives the status of every acceptance
// criterion, evaluates the quality gates, applies accepted risks, computes the
// overall outcome, diffs a pass against the previous one and validates analyst
// notes. Every function is pure: equal inputs give an identical common.Verdict,
// with no clock, no map-order dependence and no I/O.
//
// The stage that feeds it, asks qa-analyst for the failures the rules cannot
// place and stores the result is pkg/lib/stages/s10analyze.
package verdict
