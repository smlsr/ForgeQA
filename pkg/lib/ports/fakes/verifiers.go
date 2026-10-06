package fakes

import (
	"context"
	"fmt"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Verifiers serves scripted manifests and scripted suite results.
type Verifiers struct {
	base
	manifests map[string]common.VerifierManifest
	results   map[string]common.SuiteResult
}

var _ ports.Verifiers = (*Verifiers)(nil)

// NewVerifiers returns a store with no manifests.
func NewVerifiers() *Verifiers {
	return &Verifiers{manifests: map[string]common.VerifierManifest{}, results: map[string]common.SuiteResult{}}
}

// AddManifest makes Load(path) return m.
func (f *Verifiers) AddManifest(path string, m common.VerifierManifest) *Verifiers {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.manifests[path] = m
	return f
}

// OnRun scripts the result Run returns for the verifier named name.
func (f *Verifiers) OnRun(name string, r common.SuiteResult) *Verifiers {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.results[name] = r
	return f
}

// Load implements ports.Verifiers.
func (f *Verifiers) Load(_ context.Context, path string) (common.VerifierManifest, error) {
	unlock, err := f.begin("Load", path)
	if err != nil {
		return common.VerifierManifest{}, err
	}
	defer unlock()
	m, ok := f.manifests[path]
	if !ok {
		return common.VerifierManifest{}, fmt.Errorf("%w: verifier manifest %s", ports.ErrNotFound, path)
	}
	return m, nil
}

// Run implements ports.Verifiers.
func (f *Verifiers) Run(_ context.Context, session ports.Session, m common.VerifierManifest, inputs map[string]string) (common.SuiteResult, error) {
	unlock, err := f.begin("Run", m.Name)
	if err != nil {
		return common.SuiteResult{}, err
	}
	defer unlock()
	if m.Name == "" {
		return common.SuiteResult{}, fmt.Errorf("%w: verifier manifest has no name", ports.ErrInvalid)
	}
	if session == nil {
		return common.SuiteResult{}, fmt.Errorf("%w: Run needs a session", ports.ErrInvalid)
	}
	if r, ok := f.results[m.Name]; ok {
		return r, nil
	}
	return common.SuiteResult{
		SkillKey: m.Name, Status: common.TestStatusPass,
		Tests: []common.TestResult{{ID: f.id(), Name: m.Name, Status: common.TestStatusPass}},
	}, nil
}
