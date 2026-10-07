package learn

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"sync"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// MemStore is a Store in memory, for tests and for processes with no database.
type MemStore struct {
	mu        sync.Mutex
	proposals map[string]Proposal
	order     []string
	verifiers map[string]VerifierSighting
	vOrder    []string
	authored  map[string]Authored
	aOrder    []string
	failures  map[string]FailureObs
	fOrder    []string
	runs      map[string]bool
	stats     map[string]SkillStats
}

var _ Store = (*MemStore)(nil)

// NewMemStore returns an empty store.
func NewMemStore() *MemStore {
	return &MemStore{
		proposals: map[string]Proposal{},
		verifiers: map[string]VerifierSighting{},
		authored:  map[string]Authored{},
		failures:  map[string]FailureObs{},
		runs:      map[string]bool{},
		stats:     map[string]SkillStats{},
	}
}

func cloneProposal(p Proposal) Proposal {
	p.Evidence = slices.Clone(p.Evidence)
	p.Draft.Memory = slices.Clone(p.Draft.Memory)
	p.Draft.NeededKinds = slices.Clone(p.Draft.NeededKinds)
	p.Draft.Impact = maps.Clone(p.Draft.Impact)
	p.Draft.Applied = slices.Clone(p.Draft.Applied)
	if p.Draft.StrategyBody != nil {
		b := *p.Draft.StrategyBody
		p.Draft.StrategyBody = &b
	}
	if p.Draft.TemplatePatch != nil {
		t := *p.Draft.TemplatePatch
		p.Draft.TemplatePatch = &t
	}
	return p
}

// Create implements Store.
func (s *MemStore) Create(_ context.Context, p Proposal) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.proposals[p.ID]; ok {
		return fmt.Errorf("%w: proposal %s exists", ports.ErrConflict, p.ID)
	}
	s.proposals[p.ID] = cloneProposal(p)
	s.order = append(s.order, p.ID)
	return nil
}

// Get implements Store.
func (s *MemStore) Get(_ context.Context, id string) (Proposal, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.proposals[id]
	if !ok {
		return Proposal{}, fmt.Errorf("%w: proposal %s", ports.ErrNotFound, id)
	}
	return cloneProposal(p), nil
}

// Save implements Store.
func (s *MemStore) Save(_ context.Context, p Proposal) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.proposals[p.ID]; !ok {
		return fmt.Errorf("%w: proposal %s", ports.ErrNotFound, p.ID)
	}
	s.proposals[p.ID] = cloneProposal(p)
	return nil
}

// List implements Store.
func (s *MemStore) List(_ context.Context, projectID string, statuses ...Status) ([]Proposal, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Proposal
	for _, id := range s.order {
		p := s.proposals[id]
		if p.ProjectID != projectID || (len(statuses) > 0 && !slices.Contains(statuses, p.Status)) {
			continue
		}
		out = append(out, cloneProposal(p))
	}
	return out, nil
}

// AddVerifier implements Store. A verifier name counts once per run.
func (s *MemStore) AddVerifier(_ context.Context, v VerifierSighting) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	k := join(v.ProjectID, v.RunID, v.Manifest.Name)
	if _, ok := s.verifiers[k]; !ok {
		s.vOrder = append(s.vOrder, k)
	}
	s.verifiers[k] = v
	return nil
}

// Verifiers implements Store.
func (s *MemStore) Verifiers(_ context.Context, projectID string) ([]VerifierSighting, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []VerifierSighting
	for _, k := range s.vOrder {
		if v := s.verifiers[k]; v.ProjectID == projectID {
			out = append(out, v)
		}
	}
	return out, nil
}

// AddAuthored implements Store.
func (s *MemStore) AddAuthored(_ context.Context, a Authored) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	k := join(a.ProjectID, a.RunID, a.CaseID, a.SkillKey, a.Path)
	if _, ok := s.authored[k]; !ok {
		s.aOrder = append(s.aOrder, k)
	}
	s.authored[k] = a
	return nil
}

// Authored implements Store.
func (s *MemStore) Authored(_ context.Context, projectID string) ([]Authored, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Authored
	for _, k := range s.aOrder {
		if a := s.authored[k]; a.ProjectID == projectID {
			out = append(out, a)
		}
	}
	return out, nil
}

// AddFailure implements Store.
func (s *MemStore) AddFailure(_ context.Context, f FailureObs) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	k := join(f.ProjectID, f.RunID, f.CaseID, f.Signature)
	if _, ok := s.failures[k]; !ok {
		s.fOrder = append(s.fOrder, k)
	}
	s.failures[k] = f
	return nil
}

// Failures implements Store.
func (s *MemStore) Failures(_ context.Context, projectID string) ([]FailureObs, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []FailureObs
	for _, k := range s.fOrder {
		if f := s.failures[k]; f.ProjectID == projectID {
			out = append(out, f)
		}
	}
	return out, nil
}

// RecordSkillRun implements Store. A run counts once per skill.
func (s *MemStore) RecordSkillRun(_ context.Context, projectID, runID, skillKey string, green, flaky bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	seen := join(projectID, runID, skillKey)
	if s.runs[seen] {
		return nil
	}
	s.runs[seen] = true
	k := join(projectID, skillKey)
	st := s.stats[k]
	st.Runs++
	if green {
		st.Green++
	}
	if flaky {
		st.Flaky++
	}
	s.stats[k] = st
	return nil
}

// SkillStats implements Store.
func (s *MemStore) SkillStats(_ context.Context, projectID, skillKey string) (SkillStats, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.stats[join(projectID, skillKey)], nil
}

// ResetSkillStats implements Store. A run that was counted stays counted, so a
// replayed hook never refills the record.
func (s *MemStore) ResetSkillStats(_ context.Context, projectID, skillKey string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.stats, join(projectID, skillKey))
	return nil
}
