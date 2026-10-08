// Package s04scores is pipeline stage S04: three deterministic scores (task
// complexity, testing complexity, blast radius) with the factor table that
// produced each one, a short model rationale, and the three tracker fields.
//
// The numbers are a pure function of [Input] and [Weights]: each score is the
// sum of weight x normalized factor x 100, rounded and clamped to 0..100. The
// model (qa-planner) only writes the rationale; it never sees a way to change a
// number. A rationale that names fewer than three factors is regenerated once,
// then replaced by a template.
package s04scores
