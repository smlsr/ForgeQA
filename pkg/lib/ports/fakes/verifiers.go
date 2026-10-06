package fakes

import (
	"context"
	"fmt"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Verifiers serves manifests registered with AddManifest and returns scripted
// JUnit-like results; an unscripted verifier passes.
type Verifiers struct {
	base
	manifests map[string]common.VerifierManifest
	results   map[string]common.SuiteResult
}

var _ ports.Verifiers = (*Verifiers)(nil)

// NewVerifiers returns an empty set.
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

// OnRun scripts the result of the verifier called name.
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
func (f *Verifiers) Run(_ context.Context, session ports.Session, m common.VerifierManifest, _ map[string]string) (common.SuiteResult, error) {
	unlock, err := f.begin("Run", m.Name)
	if err != nil {
		return common.SuiteResult{}, err
	}
	defer unlock()
	if m.Name == "" || session == nil {
		return common.SuiteResult{}, fmt.Errorf("%w: a verifier needs a name and a session", ports.ErrInvalid)
	}
	if r, ok := f.results[m.Name]; ok {
		return r, nil
	}
	return common.SuiteResult{
		SkillKey: "verifier:" + m.Name, Status: common.TestStatusPass, DurationMs: 1,
		Tests: []common.TestResult{{ID: m.Name, Name: m.Name, Status: common.TestStatusPass}},
	}, nil
}
