// Package learntest holds the in-memory doubles of the learner's interfaces:
// a Store, a Source with settable history, a skill registry, a strategy and a
// repository writer that record their calls, and a deterministic model with a
// bag-of-words embedder. They are for tests and local runs.
package learntest

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"math"
	"sort"
	"strings"
	"sync"
	"unicode"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/learn"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/strategies"
)

// Store is an in-memory learn.Store.
type Store struct {
	mu   sync.Mutex
	rows map[string]learn.Proposal
	seq  []string
	// SaveErr, when set, makes Save fail.
	SaveErr error
}

var _ learn.Store = (*Store)(nil)

// NewStore returns an empty store.
func NewStore() *Store { return &Store{rows: map[string]learn.Proposal{}} }

// Save implements learn.Store.
func (s *Store) Save(_ context.Context, p learn.Proposal) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.SaveErr != nil {
		return s.SaveErr
	}
	if _, ok := s.rows[p.ID]; !ok {
		s.seq = append(s.seq, p.ID)
	}
	s.rows[p.ID] = clone(p)
	return nil
}

// Get implements learn.Store.
func (s *Store) Get(_ context.Context, projectID, id string) (learn.Proposal, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.rows[id]
	if !ok || p.ProjectID != projectID {
		return learn.Proposal{}, fmt.Errorf("%w: proposal %s", ports.ErrNotFound, id)
	}
	return clone(p), nil
}

// List implements learn.Store; proposals come in creation order.
func (s *Store) List(_ context.Context, projectID string) ([]learn.Proposal, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []learn.Proposal
	for _, id := range s.seq {
		if p := s.rows[id]; p.ProjectID == projectID {
			out = append(out, clone(p))
		}
	}
	return out, nil
}

// Count returns how many proposals of kind (any kind when empty) the project has.
func (s *Store) Count(projectID string, kind learn.Kind) int {
	n := 0
	ps, _ := s.List(context.Background(), projectID)
	for _, p := range ps {
		if kind == "" || p.Kind == kind {
			n++
		}
	}
	return n
}

func clone(p learn.Proposal) learn.Proposal {
	p.Evidence = append([]learn.Evidence(nil), p.Evidence...)
	return p
}

// Source is a learn.Source whose history the test sets directly.
type Source struct {
	mu         sync.Mutex
	ProjectIDs []string
	Skills     []common.SkillManifest
	Gaps       map[string][]strategies.Gap
	Verifier   map[string][]learn.VerifierUse
	Diffs      map[string][]learn.AuthoringDiff
	Fails      map[string][]learn.FailureRecord
	Outcomes   map[string]learn.SkillOutcomes
	// Err, when set, makes every read fail.
	Err error
}

var _ learn.Source = (*Source)(nil)

// NewSource returns an empty history.
func NewSource() *Source {
	return &Source{
		Gaps: map[string][]strategies.Gap{}, Verifier: map[string][]learn.VerifierUse{}, Diffs: map[string][]learn.AuthoringDiff{},
		Fails: map[string][]learn.FailureRecord{}, Outcomes: map[string]learn.SkillOutcomes{},
	}
}

// OutcomeKey is the key of Outcomes for a skill in a project.
func OutcomeKey(projectID, skillKey string) string { return projectID + "/" + skillKey }

// Projects implements learn.Source.
func (s *Source) Projects(context.Context) ([]string, error) {
	return append([]string(nil), s.ProjectIDs...), s.Err
}

// Catalog implements learn.Source.
func (s *Source) Catalog(context.Context) ([]common.SkillManifest, error) {
	return append([]common.SkillManifest(nil), s.Skills...), s.Err
}

// RunGaps implements learn.Source.
func (s *Source) RunGaps(_ context.Context, run common.Run) ([]strategies.Gap, error) {
	return append([]strategies.Gap(nil), s.Gaps[run.ID]...), s.Err
}

// VerifierUses implements learn.Source.
func (s *Source) VerifierUses(_ context.Context, projectID string) ([]learn.VerifierUse, error) {
	return append([]learn.VerifierUse(nil), s.Verifier[projectID]...), s.Err
}

// AuthoringDiffs implements learn.Source.
func (s *Source) AuthoringDiffs(_ context.Context, projectID string) ([]learn.AuthoringDiff, error) {
	return append([]learn.AuthoringDiff(nil), s.Diffs[projectID]...), s.Err
}

// Failures implements learn.Source.
func (s *Source) Failures(_ context.Context, projectID string) ([]learn.FailureRecord, error) {
	return append([]learn.FailureRecord(nil), s.Fails[projectID]...), s.Err
}

// SkillOutcomes implements learn.Source.
func (s *Source) SkillOutcomes(_ context.Context, projectID, skillKey string) (learn.SkillOutcomes, error) {
	return s.Outcomes[OutcomeKey(projectID, skillKey)], s.Err
}

// Registry is a learn.SkillRegistry that keeps maturity and enabled flags per project.
type Registry struct {
	mu        sync.Mutex
	skills    map[string]map[string]*entry
	Installed []string
	Enabled   []string
	// Manifest is what InstallExperimental returns.
	Manifest common.SkillManifest
	// Err, when set, makes every write fail.
	Err error
}

type entry struct {
	m       common.SkillManifest
	enabled bool
}

var _ learn.SkillRegistry = (*Registry)(nil)

// NewRegistry returns a registry with no skills.
func NewRegistry() *Registry { return &Registry{skills: map[string]map[string]*entry{}} }

// Add puts a skill into a project.
func (r *Registry) Add(projectID string, m common.SkillManifest, enabled bool) *Registry {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.skills[projectID] == nil {
		r.skills[projectID] = map[string]*entry{}
	}
	r.skills[projectID][m.Key] = &entry{m: m, enabled: enabled}
	return r
}

// State returns a skill's maturity and enabled flag in a project.
func (r *Registry) State(projectID, key string) (common.Maturity, bool, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	e, ok := r.skills[projectID][key]
	if !ok {
		return "", false, false
	}
	return e.m.Maturity, e.enabled, true
}

// InstallExperimental implements learn.SkillRegistry.
func (r *Registry) InstallExperimental(_ context.Context, projectID, zipKey string) (common.SkillManifest, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.Err != nil {
		return common.SkillManifest{}, r.Err
	}
	r.Installed = append(r.Installed, projectID+":"+zipKey)
	return r.Manifest, nil
}

// Enable implements learn.SkillRegistry.
func (r *Registry) Enable(_ context.Context, projectID, skillKey string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.Err != nil {
		return r.Err
	}
	r.Enabled = append(r.Enabled, projectID+":"+skillKey)
	return nil
}

// Experimental implements learn.SkillRegistry.
func (r *Registry) Experimental(_ context.Context, projectID string) ([]common.SkillManifest, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []common.SkillManifest
	for _, e := range r.skills[projectID] {
		if e.m.Maturity == common.MaturityExperimental {
			out = append(out, e.m)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out, nil
}

// SetMaturity implements learn.SkillRegistry.
func (r *Registry) SetMaturity(_ context.Context, projectID, skillKey string, m common.Maturity, enabled bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.Err != nil {
		return r.Err
	}
	e, ok := r.skills[projectID][skillKey]
	if !ok {
		return fmt.Errorf("%w: skill %s", ports.ErrNotFound, skillKey)
	}
	e.m.Maturity, e.enabled = m, enabled
	return nil
}

// Strategies is a learn.StrategyWriter that records the bodies it was given.
type Strategies struct {
	mu     sync.Mutex
	Bodies []common.StrategyBody
	Actors []string
	Err    error
}

var _ learn.StrategyWriter = (*Strategies)(nil)

// ReviseStrategy implements learn.StrategyWriter.
func (s *Strategies) ReviseStrategy(_ context.Context, projectID string, body common.StrategyBody, actor string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Err != nil {
		return "", s.Err
	}
	s.Bodies = append(s.Bodies, body)
	s.Actors = append(s.Actors, actor)
	return fmt.Sprintf("rev-%s-%d", projectID, len(s.Bodies)), nil
}

// File is one PutFile call.
type File struct {
	Branch, Path, Content, Message string
}

// Repo is a learn.RepoWriter that records the files it was given.
type Repo struct {
	mu    sync.Mutex
	Files []File
	Err   error
}

var _ learn.RepoWriter = (*Repo)(nil)

// PutFile implements learn.RepoWriter.
func (r *Repo) PutFile(_ context.Context, branch, path string, content []byte, message string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.Err != nil {
		return r.Err
	}
	r.Files = append(r.Files, File{Branch: branch, Path: path, Content: string(content), Message: message})
	return nil
}

// Models is the mock model router. Embed is a bag-of-words embedding: every
// word hashes into one of 64 buckets, so texts that share words have a high
// cosine and unrelated texts a low one. Complete answers with the text or JSON
// scripted for the logical model, or with a short default.
type Models struct {
	mu       sync.Mutex
	Replies  map[string]string
	Requests []common.ModelRequest
	// EmbedErr and CompleteErr make the calls fail.
	EmbedErr, CompleteErr error
	EmbedCalls            int
}

var _ ports.Models = (*Models)(nil)

// NewModels returns a router with no scripted replies.
func NewModels() *Models { return &Models{Replies: map[string]string{}} }

// Complete implements ports.Models.
func (m *Models) Complete(_ context.Context, req common.ModelRequest) (common.ModelResponse, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.Requests = append(m.Requests, req)
	if m.CompleteErr != nil {
		return common.ModelResponse{}, m.CompleteErr
	}
	text, ok := m.Replies[req.Logical]
	if !ok {
		text = "# SKILL\n\nGenerated by " + req.Logical + ".\n"
	}
	resp := common.ModelResponse{Text: text, Model: "mock"}
	if req.JSONSchema != nil {
		resp.JSON = []byte(text)
	}
	return resp, nil
}

// Embed implements ports.Models.
func (m *Models) Embed(_ context.Context, logical string, texts []string) ([][]float32, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.EmbedCalls++
	if m.EmbedErr != nil {
		return nil, m.EmbedErr
	}
	if logical == "" {
		return nil, errors.New("learntest: logical model is required")
	}
	out := make([][]float32, len(texts))
	for i, t := range texts {
		v := make([]float32, 64)
		for _, w := range strings.FieldsFunc(strings.ToLower(t), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
			w = strings.TrimSuffix(w, "s")
			h := fnv.New32a()
			_, _ = h.Write([]byte(w))
			v[h.Sum32()%64]++
		}
		var n float64
		for _, x := range v {
			n += float64(x) * float64(x)
		}
		if n > 0 {
			for j := range v {
				v[j] = float32(float64(v[j]) / math.Sqrt(n))
			}
		}
		out[i] = v
	}
	return out, nil
}

// LastRequest returns the most recent Complete request.
func (m *Models) LastRequest() (common.ModelRequest, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.Requests) == 0 {
		return common.ModelRequest{}, false
	}
	return m.Requests[len(m.Requests)-1], true
}
