package connectors

import (
	"context"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
)

// MockTracker is the in-memory tracker connector tests and local runs use.
type MockTracker = fakes.Tracker

// MockScm is the in-memory SCM connector tests and local runs use.
type MockScm = fakes.Scm

// NewMockTracker returns an empty mock tracker.
func NewMockTracker() *MockTracker { return fakes.NewTracker() }

// NewMockScm returns a mock repository with an empty main branch.
func NewMockScm() *MockScm { return fakes.NewScm() }

// RegisterMocks registers t under KindMockTracker and s under KindMockScm, so a
// qa_connectors row of that kind resolves to the given instance.
func RegisterMocks(r *Registry, t *MockTracker, s *MockScm) {
	if t != nil {
		r.Register(Registration{
			Kind: KindMockTracker,
			Tracker: func(context.Context, Spec) (TrackerAdapter, error) {
				return t, nil
			},
		})
	}
	if s != nil {
		r.Register(Registration{
			Kind: KindMockScm,
			Scm: func(context.Context, Spec) (ScmAdapter, error) {
				return s, nil
			},
		})
	}
}
