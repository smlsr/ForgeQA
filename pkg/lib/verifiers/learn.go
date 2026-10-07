package verifiers

import (
	"context"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/sandbox"
)

// Usage is the learner signal: one verifier ran. The learner (W-026) counts
// repeated use of the same verifier and proposes a skill for it.
type Usage struct {
	Manifest    Manifest
	Run         sandbox.RunInfo
	Outcome     Outcome
	Reason      Reason
	Approved    bool
	DurationMs  int64
	CompletedAt time.Time
}

// Learner receives a Usage after every Run that got past manifest checks.
// VerifierUsed is learn.VerifierUsed(manifest, run) of W-026; the learner
// package implements this interface. A failing learner never fails the run.
type Learner interface {
	VerifierUsed(ctx context.Context, u Usage)
}

// LearnerFunc adapts a function to Learner.
type LearnerFunc func(ctx context.Context, u Usage)

// VerifierUsed implements Learner.
func (f LearnerFunc) VerifierUsed(ctx context.Context, u Usage) { f(ctx, u) }
