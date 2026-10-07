package learn

import (
	"context"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
)

const projectID = "p-hos"

// bagModels embeds a text as a normalised bag of words, so near-identical
// manifests are close and unrelated ones are not, and answers qa-planner with
// scripted text or JSON.
type bagModels struct {
	mu       sync.Mutex
	requests []common.ModelRequest
	text     string
	jsonOut  string
	failText error
}

var _ ports.Models = (*bagModels)(nil)

func (m *bagModels) Complete(_ context.Context, req common.ModelRequest) (common.ModelResponse, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.requests = append(m.requests, req)
	if m.failText != nil {
		return common.ModelResponse{}, m.failText
	}
	if req.JSONSchema != nil {
		return common.ModelResponse{Text: m.jsonOut, JSON: json.RawMessage(m.jsonOut)}, nil
	}
	return common.ModelResponse{Text: m.text}, nil
}

func (m *bagModels) Embed(_ context.Context, logical string, texts []string) ([][]float32, error) {
	if logical != EmbedModel {
		return nil, fmt.Errorf("%w: embed model %q", ports.ErrInvalid, logical)
	}
	out := make([][]float32, len(texts))
	for i, t := range texts {
		v := make([]float32, 128)
		for _, w := range strings.FieldsFunc(strings.ToLower(t), func(r rune) bool {
			return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
		}) {
			h := fnv.New32a()
			_, _ = h.Write([]byte(w))
			v[h.Sum32()%128]++
		}
		var n float64
		for _, x := range v {
			n += float64(x) * float64(x)
		}
		for j := range v {
			if n > 0 {
				v[j] = float32(float64(v[j]) / math.Sqrt(n))
			}
		}
		out[i] = v
	}
	return out, nil
}

func (m *bagModels) planner() []common.ModelRequest {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]common.ModelRequest(nil), m.requests...)
}

type fakeRegistry struct {
	mu        sync.Mutex
	installed map[string]InstalledSkill
	installs  []string
	failOn    string
}

func newRegistry(skills ...InstalledSkill) *fakeRegistry {
	r := &fakeRegistry{installed: map[string]InstalledSkill{}}
	for _, s := range skills {
		r.installed[s.Key] = s
	}
	return r
}

func (r *fakeRegistry) InstallExperimental(_ context.Context, _, zipKey string) (InstalledSkill, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.failOn == "install" {
		return InstalledSkill{}, fmt.Errorf("registry down")
	}
	r.installs = append(r.installs, zipKey)
	s := InstalledSkill{Key: strings.TrimSuffix(filepath.Base(zipKey), ".zip"), Version: "0.1.0", Maturity: common.MaturityExperimental, Enabled: true, Origin: OriginLearned}
	r.installed[s.Key] = s
	return s, nil
}

func (r *fakeRegistry) Installed(context.Context, string) ([]InstalledSkill, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []InstalledSkill
	for _, k := range sortedKeys(r.installed) {
		out = append(out, r.installed[k])
	}
	return out, nil
}

func (r *fakeRegistry) SetMaturity(_ context.Context, _, key string, m common.Maturity) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.failOn == "setmaturity" {
		return fmt.Errorf("registry down")
	}
	s, ok := r.installed[key]
	if !ok {
		return fmt.Errorf("%w: skill %s", ports.ErrNotFound, key)
	}
	s.Maturity = m
	r.installed[key] = s
	return nil
}

func (r *fakeRegistry) SetEnabled(_ context.Context, _, key string, on bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.failOn == "disable" && !on {
		return fmt.Errorf("registry down")
	}
	s, ok := r.installed[key]
	if !ok {
		return fmt.Errorf("%w: skill %s", ports.ErrNotFound, key)
	}
	s.Enabled = on
	r.installed[key] = s
	return nil
}

func (r *fakeRegistry) get(key string) InstalledSkill {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.installed[key]
}

func sortedKeys[V any](m map[string]V) []string { return slices.Sorted(maps.Keys(m)) }

type fakeCatalog struct {
	byKind map[common.TestKind][]common.SkillManifest
}

func (c fakeCatalog) ForKind(_ context.Context, k common.TestKind) ([]common.SkillManifest, error) {
	return c.byKind[k], nil
}

type fakeStrategies struct {
	mu     sync.Mutex
	bodies []common.StrategyBody
	actors []string
}

func (s *fakeStrategies) ApplyStrategy(_ context.Context, _ string, b common.StrategyBody, actor string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.bodies = append(s.bodies, b)
	s.actors = append(s.actors, actor)
	return nil
}

type fakePatcher struct{ patches []TemplatePatch }

func (p *fakePatcher) OpenTemplatePatch(_ context.Context, _ string, patch TemplatePatch, _ string) (string, error) {
	p.patches = append(p.patches, patch)
	return "pr/1", nil
}

// rig is an Engine wired to fakes.
type rig struct {
	*Engine
	store      *MemStore
	models     *bagModels
	memory     *fakes.Memory
	objects    *fakes.ObjectStore
	notifier   *fakes.Notifier
	bus        *bus.FakeBus
	skills     *fakes.Skills
	config     *fakes.ConfigReader
	registry   *fakeRegistry
	strategies *fakeStrategies
	patcher    *fakePatcher
	clock      *clock.Fake
}

func newRig(t *testing.T, catalog map[common.TestKind][]common.SkillManifest, installed ...InstalledSkill) *rig {
	t.Helper()
	r := &rig{
		store:      NewMemStore(),
		models:     &bagModels{text: "# Skill\n\nUse this skill to prove a custom check.\n"},
		memory:     fakes.NewMemory(),
		objects:    fakes.NewObjectStore(),
		notifier:   fakes.NewNotifier(),
		bus:        bus.NewFakeBus("qa-worker"),
		skills:     fakes.NewSkills(),
		config:     fakes.NewConfigReader(),
		registry:   newRegistry(installed...),
		strategies: &fakeStrategies{},
		patcher:    &fakePatcher{},
		clock:      clock.NewFake(time.Date(2026, 10, 7, 3, 0, 0, 0, time.UTC)),
	}
	n := 0
	e, err := New(Deps{
		Store: r.store, Models: r.models, Memory: r.memory, Skills: r.skills, Config: r.config,
		Objects: r.objects, Notifier: r.notifier, Bus: r.bus,
		Catalog: fakeCatalog{catalog}, Registry: r.registry, Strategies: r.strategies, Patcher: r.patcher,
		Clock: r.clock, NewID: func() string { n++; return fmt.Sprintf("prop-%02d", n) },
		Fixture: func(context.Context, string, string) string { return "fixtures/qa/sip-gateway" },
		Folder: func(_ context.Context, _, runID, dir string) (map[string]string, error) {
			d := filepath.Join("testdata", "runs", runID, filepath.Base(dir))
			if _, err := os.Stat(d); err != nil {
				d = filepath.Join("testdata", "runs", "run-1", filepath.Base(dir))
			}
			return readFolder(d)
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	r.Engine = e
	return r
}

func readFolder(dir string) (map[string]string, error) {
	files := map[string]string{}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	for _, en := range entries {
		if en.IsDir() {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, en.Name()))
		if err != nil {
			return nil, err
		}
		files[en.Name()] = string(b)
	}
	return files, nil
}

func k6Skill() common.SkillManifest {
	return common.SkillManifest{
		Key: "k6-perf", Version: "1.0.0", Maturity: common.MaturityApproved, Title: "k6 load tests",
		Proves:        []common.TestKind{common.TestKindPerf},
		Applicability: common.SkillApplicability{CostClass: common.CostClassMedium},
		Execution:     common.SkillExecution{Runner: common.RunnerK6},
	}
}

func run(id string) common.Run { return common.Run{ID: id, ProjectID: projectID, TicketRef: "T-" + id} }

func proposalsOf(t *testing.T, r *rig, kind Kind) []Proposal {
	t.Helper()
	all, err := r.store.List(context.Background(), projectID)
	if err != nil {
		t.Fatal(err)
	}
	var out []Proposal
	for _, p := range all {
		if p.Kind == kind {
			out = append(out, p)
		}
	}
	return out
}

func memoryBodies(t *testing.T, r *rig, section common.MemorySection) []string {
	t.Helper()
	entries, err := r.memory.View(context.Background(), projectID, []common.MemorySection{section}, 100000)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Body)
	}
	return out
}

// saveFailer is a Store whose Save fails for the proposals failSave selects.
type saveFailer struct {
	*MemStore
	failSave func(Proposal) bool
}

func (s *saveFailer) Save(ctx context.Context, p Proposal) error {
	if s.failSave != nil && s.failSave(p) {
		return fmt.Errorf("database down")
	}
	return s.MemStore.Save(ctx, p)
}

// withStore returns the rig's engine rewired to store.
func (r *rig) withStore(t *testing.T, store Store) *Engine {
	t.Helper()
	d := r.Engine.d
	d.Store = store
	e, err := New(d)
	if err != nil {
		t.Fatal(err)
	}
	return e
}
