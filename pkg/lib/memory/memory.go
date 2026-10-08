// Package memory is the project memory engine. Entries live in
// qa_memory_entries behind a Store; the engine selects the ones that fit a
// prompt's token budget, learns new ones from runs, dedupes them, lets people
// confirm or retire them, renders them as MEMORY.md and keeps that file in the
// repository in sync. It implements ports.Memory.
package memory

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/rs/zerolog"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
	qalog "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

const (
	// DefaultInjectTokens is the token budget used when the caller gives none
	// and the project sets no memory.injectTokens.
	DefaultInjectTokens = 6000
	// DefaultCacheTTL is how long a project's entries are served from memory.
	DefaultCacheTTL = 30 * time.Second
	// DefaultConfidence is the confidence of a new proposal.
	DefaultConfidence = 0.5
	// ConfidenceStep is added each time an independent run proposes the same fact.
	ConfidenceStep = 0.2
	// MaxLearnedConfidence caps a proposal's confidence; only a person reaches 1.
	MaxLearnedConfidence = 0.9
	// DefaultStaleAfter is the number of consecutive failing runs that retire a fact.
	DefaultStaleAfter = 2
)

// alwaysSections are injected into every prompt before any other section.
var alwaysSections = []common.MemorySection{
	common.MemorySectionBuildRun,
	common.MemorySectionTestCommands,
	common.MemorySectionDoNot,
}

// Config wires an Engine. Only Store is required.
type Config struct {
	// Store holds the entries.
	Store Store
	// Clock is the time source; nil means the wall clock.
	Clock clock.Clock
	// Settings supplies memory.injectTokens and memory.sync per project. Nil
	// means store_only and DefaultInjectTokens.
	Settings ports.ConfigReader
	// Bus receives com.forgeqa.memory.proposed and .confirmed. Nil sends nothing.
	Bus bus.Publisher
	// Scm and Writer are the repository the MEMORY.md file is synced with.
	Scm    ports.Scm
	Writer RepoWriter
	// BaseRef is the branch MEMORY.md is read from and the PR targets; default main.
	BaseRef string
	// Logger defaults to the memory module logger.
	Logger *zerolog.Logger
	// CacheTTL overrides DefaultCacheTTL.
	CacheTTL time.Duration
	// StaleAfter overrides DefaultStaleAfter.
	StaleAfter int
	// NewID makes entry ids; nil means ULIDs.
	NewID func() string
}

// Engine is the memory engine of one process. It is safe for concurrent use.
type Engine struct {
	cfg Config
	log zerolog.Logger

	mu       sync.Mutex
	cache    map[string]cached
	strikes  map[string]strike
	lastSeen map[string][32]byte
	pushMu   sync.Mutex
}

var _ ports.Memory = (*Engine)(nil)

type cached struct {
	at      time.Time
	entries []common.MemoryEntry
}

type strike struct {
	count   int
	lastRun string
}

// New returns an Engine.
func New(cfg Config) (*Engine, error) {
	if cfg.Store == nil {
		return nil, fmt.Errorf("%w: memory engine needs a Store", ports.ErrInvalid)
	}
	if cfg.Clock == nil {
		cfg.Clock = clock.Real{}
	}
	if cfg.CacheTTL <= 0 {
		cfg.CacheTTL = DefaultCacheTTL
	}
	if cfg.StaleAfter <= 0 {
		cfg.StaleAfter = DefaultStaleAfter
	}
	if cfg.BaseRef == "" {
		cfg.BaseRef = "main"
	}
	if cfg.NewID == nil {
		cfg.NewID = ids.New
	}
	e := &Engine{cfg: cfg, cache: map[string]cached{}, strikes: map[string]strike{}, lastSeen: map[string][32]byte{}}
	if cfg.Logger != nil {
		e.log = *cfg.Logger
	} else {
		e.log = qalog.New("qa-worker", "memory")
	}
	return e, nil
}

// settings returns the project's sync mode and injection budget.
func (e *Engine) settings(ctx context.Context, projectID string) (common.SyncMode, int) {
	mode, budget := common.SyncModeStoreOnly, DefaultInjectTokens
	if e.cfg.Settings == nil {
		return mode, budget
	}
	cfg, _, err := e.cfg.Settings.Effective(ctx, projectID)
	if err != nil {
		if !errors.Is(err, ports.ErrNotFound) {
			e.log.Warn().Err(err).Str("project_id", projectID).Msg("memory settings unreadable, using defaults")
		}
		return mode, budget
	}
	if cfg.Memory != nil {
		if cfg.Memory.Sync.Valid() {
			mode = cfg.Memory.Sync
		}
		if cfg.Memory.InjectTokens > 0 {
			budget = cfg.Memory.InjectTokens
		}
	}
	return mode, budget
}

func (e *Engine) now() time.Time { return e.cfg.Clock.Now().UTC() }

func (e *Engine) stamp() *common.Timestamp {
	ts := common.NewTimestamp(e.now())
	return &ts
}

// Invalidate drops the cached entries of a project. The qa-worker calls it on
// com.forgeqa.memory.confirmed; every write by this engine does it too.
func (e *Engine) Invalidate(projectID string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	delete(e.cache, projectID)
}

// Register subscribes the engine to com.forgeqa.memory.confirmed so a
// confirmation made in another process is visible before the cache expires.
func (e *Engine) Register(sub *bus.Subscriber) error {
	return sub.Handle(bus.TypeMemoryConfirmed, func(_ context.Context, evt bus.CloudEvent) error {
		var d struct {
			ProjectID string `json:"projectId"`
		}
		if err := evt.DecodeData(&d); err != nil {
			return err
		}
		if d.ProjectID != "" {
			e.Invalidate(d.ProjectID)
		}
		return nil
	})
}

// cachedLocked returns the project's entries from the cache, reading the store
// when the cache is empty or older than the TTL. The caller holds e.mu.
func (e *Engine) cachedLocked(ctx context.Context, projectID string) ([]common.MemoryEntry, error) {
	if c, ok := e.cache[projectID]; ok && e.now().Sub(c.at) < e.cfg.CacheTTL {
		return c.entries, nil
	}
	return e.freshLocked(ctx, projectID)
}

// freshLocked reads the project's entries from the store and refreshes the cache.
func (e *Engine) freshLocked(ctx context.Context, projectID string) ([]common.MemoryEntry, error) {
	list, err := e.cfg.Store.List(ctx, projectID)
	if err != nil {
		return nil, fmt.Errorf("memory: list entries: %w", err)
	}
	e.cache[projectID] = cached{at: e.now(), entries: list}
	return list, nil
}

// saveLocked writes an entry and mirrors it into the project's cached list.
func (e *Engine) saveLocked(ctx context.Context, entry common.MemoryEntry) error {
	if err := e.cfg.Store.Save(ctx, entry); err != nil {
		delete(e.cache, entry.ProjectID)
		return fmt.Errorf("memory: save entry: %w", err)
	}
	c, ok := e.cache[entry.ProjectID]
	if !ok {
		return nil
	}
	for i := range c.entries {
		if c.entries[i].ID == entry.ID {
			c.entries[i] = clone(entry)
			return nil
		}
	}
	c.entries = append(c.entries, clone(entry))
	e.cache[entry.ProjectID] = c
	return nil
}

var sectionIndex = func() map[common.MemorySection]int {
	m := map[common.MemorySection]int{}
	for i, s := range common.MemorySection("").Values() {
		m[s] = i
	}
	return m
}()

func isAlways(s common.MemorySection) bool {
	for _, a := range alwaysSections {
		if a == s {
			return true
		}
	}
	return false
}

// score ranks entries inside one priority tier: confidence, boosted by how
// often the entry was injected and halved for every 30 days since it was last
// written or injected.
func score(e common.MemoryEntry, now time.Time) float64 {
	recency := 1.0
	if e.UpdatedAt != nil {
		days := now.Sub(e.UpdatedAt.Time).Hours() / 24
		recency = 1 / (1 + math.Max(days, 0)/30)
	}
	return e.Confidence * (1 + math.Log1p(float64(e.UseCount))) * recency
}

// View implements ports.Memory. It selects the active entries of the project
// that fit budgetTokens (EstimateTokens of each body, summed) and increments
// use_count of exactly those.
//
// Priority: build_run, test_commands and do_not first, then the requested
// sections (all sections when none are named); inside a tier the highest
// confidence x use_count x recency score first. An entry that does not fit is
// skipped and a smaller one after it may still be taken. A budget of zero or
// less means the project's memory.injectTokens.
func (e *Engine) View(ctx context.Context, projectID string, sections []common.MemorySection, budgetTokens int) ([]common.MemoryEntry, error) {
	if projectID == "" {
		return nil, fmt.Errorf("%w: project id is required", ports.ErrInvalid)
	}
	for _, s := range sections {
		if !s.Valid() {
			return nil, fmt.Errorf("%w: unknown memory section %q", ports.ErrInvalid, s)
		}
	}
	if budgetTokens <= 0 {
		_, budgetTokens = e.settings(ctx, projectID)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	entries, err := e.cachedLocked(ctx, projectID)
	if err != nil {
		return nil, err
	}
	now := e.now()
	wanted := map[common.MemorySection]bool{}
	for _, s := range sections {
		wanted[s] = true
	}
	type cand struct {
		idx   int
		tier  int
		score float64
		cost  int
	}
	var cands []cand
	for i, en := range entries {
		if en.Status != common.MemoryStatusActive {
			continue
		}
		tier := 1
		switch {
		case isAlways(en.Section):
			tier = 0
		case len(sections) > 0 && !wanted[en.Section]:
			continue
		}
		cands = append(cands, cand{idx: i, tier: tier, score: score(en, now), cost: EstimateTokens(en.Body)})
	}
	sort.SliceStable(cands, func(a, b int) bool {
		x, y := cands[a], cands[b]
		if x.tier != y.tier {
			return x.tier < y.tier
		}
		if x.score != y.score {
			return x.score > y.score
		}
		ex, ey := entries[x.idx], entries[y.idx]
		if sectionIndex[ex.Section] != sectionIndex[ey.Section] {
			return sectionIndex[ex.Section] < sectionIndex[ey.Section]
		}
		return ex.ID < ey.ID
	})
	var out []common.MemoryEntry
	used := 0
	for _, c := range cands {
		if used+c.cost > budgetTokens {
			continue
		}
		used += c.cost
		picked := clone(entries[c.idx])
		picked.UseCount++
		picked.UpdatedAt = e.stamp()
		if err := e.saveLocked(ctx, picked); err != nil {
			return nil, err
		}
		out = append(out, picked)
	}
	return out, nil
}

func (e *Engine) publish(ctx context.Context, eventType string, data map[string]any) {
	if e.cfg.Bus == nil {
		return
	}
	if err := e.cfg.Bus.Publish(ctx, bus.Event{Type: eventType, Data: data}); err != nil {
		e.log.Error().Err(err).Str("event_type", eventType).Str("project_id", fmt.Sprint(data["projectId"])).Msg("memory event not published")
	}
}

func sourceKind(s *common.MemorySource) string {
	if s == nil {
		return ""
	}
	return string(s.Kind)
}

func provenance(s *common.MemorySource) string {
	if s == nil {
		return "unknown"
	}
	for _, detail := range []string{s.Actor, s.RunID, s.File} {
		if strings.TrimSpace(detail) != "" {
			return string(s.Kind) + ", " + detail
		}
	}
	return string(s.Kind)
}
