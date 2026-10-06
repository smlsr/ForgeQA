package fakes

import (
	"context"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Observe matches an assertion only when its query was scripted with Match.
type Observe struct {
	base
	matches map[string]bool
}

var _ ports.Observe = (*Observe)(nil)

// NewObserve returns an Observe that matches nothing.
func NewObserve() *Observe { return &Observe{matches: map[string]bool{}} }

// Match scripts the outcome for every assertion with this query.
func (f *Observe) Match(query string, matched bool) *Observe {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.matches[query] = matched
	return f
}

// Verify implements ports.Observe.
func (f *Observe) Verify(_ context.Context, assertions []common.ObserveAssertion) ([]common.Observation, error) {
	unlock, err := f.begin("Verify")
	if err != nil {
		return nil, err
	}
	defer unlock()
	out := make([]common.Observation, 0, len(assertions))
	for _, a := range assertions {
		out = append(out, common.Observation{
			ID: f.id(), CaseID: a.CaseID, Kind: a.Kind, Source: a.Source, Query: a.Query, Matched: f.matches[a.Query],
		})
	}
	return out, nil
}
