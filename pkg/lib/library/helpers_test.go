package library_test

import (
	"context"
	"errors"
	"hash/fnv"
	"math"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/library"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
)

const project = "01JLIBPROJECTAAAAAAAAAAAAA1"

var ctx = context.Background()

// bowEmbedder is the mock embedder: a deterministic bag-of-words embedding.
// Every word (lower case, plural s cut) hashes into one of 64 buckets, so two
// texts that share words have a high cosine and unrelated texts have a low one.
type bowEmbedder struct {
	mu    sync.Mutex
	calls [][]string
	fail  error
}

var _ ports.Models = (*bowEmbedder)(nil)

func (e *bowEmbedder) Complete(context.Context, common.ModelRequest) (common.ModelResponse, error) {
	return common.ModelResponse{}, errors.New("not used")
}

func (e *bowEmbedder) Embed(_ context.Context, logical string, texts []string) ([][]float32, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.calls = append(e.calls, append([]string{logical}, texts...))
	if e.fail != nil {
		return nil, e.fail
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

func (e *bowEmbedder) embedCalls() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.calls)
}

// recordingMemory keeps the entries proposed to it.
type recordingMemory struct {
	*fakes.Memory
	mu       sync.Mutex
	proposed []common.MemoryEntry
	fail     error
}

func (m *recordingMemory) Propose(c context.Context, e common.MemoryEntry) (common.MemoryEntry, error) {
	if m.fail != nil {
		return common.MemoryEntry{}, m.fail
	}
	out, err := m.Memory.Propose(c, e)
	m.mu.Lock()
	m.proposed = append(m.proposed, out)
	m.mu.Unlock()
	return out, err
}

func (m *recordingMemory) entries() []common.MemoryEntry {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]common.MemoryEntry(nil), m.proposed...)
}

type memAudit struct {
	mu      sync.Mutex
	entries []library.AuditEntry
	fail    error
}

func (a *memAudit) Audit(_ context.Context, e library.AuditEntry) error {
	if a.fail != nil {
		return a.fail
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.entries = append(a.entries, e)
	return nil
}

type env struct {
	lib    *library.Library
	store  *library.MemStore
	bus    *bus.FakeBus
	memory *recordingMemory
	audit  *memAudit
	embed  *bowEmbedder
	config *fakes.ConfigReader
	clock  *clock.Fake
}

type envOpt func(*library.Deps, *env)

func withoutEmbedder() envOpt {
	return func(d *library.Deps, e *env) { d.Models, e.embed = nil, nil }
}

func withConfig(cfg common.LibraryConfig) envOpt {
	return func(d *library.Deps, e *env) {
		e.config.Set(project, common.ProjectConfig{Library: &cfg}, nil)
		d.Config = e.config
	}
}

func newEnv(t *testing.T, opts ...envOpt) *env {
	t.Helper()
	e := &env{
		store:  library.NewMemStore(),
		bus:    bus.NewFakeBus("qa-worker"),
		memory: &recordingMemory{Memory: fakes.NewMemory()},
		audit:  &memAudit{},
		embed:  &bowEmbedder{},
		config: fakes.NewConfigReader(),
		clock:  clock.NewFake(time.Date(2026, 10, 7, 9, 0, 0, 0, time.UTC)),
	}
	deps := library.Deps{Store: e.store, Bus: e.bus, Memory: e.memory, Audit: e.audit, Models: e.embed, Objects: fakes.NewObjectStore()}
	for _, o := range opts {
		o(&deps, e)
	}
	lib, err := library.New(deps, library.Options{Clock: e.clock})
	if err != nil {
		t.Fatalf("library.New: %v", err)
	}
	e.lib = lib
	return e
}

func run(id string) library.Run {
	return library.Run{ProjectID: project, RunID: id, TicketRef: "FQA-100", StepsRev: 3}
}

const retentionTest = `package redis_test

func TestRetention_AC1_trimsOldEntries(t *testing.T) {
	// entries older than 30 days are trimmed from the stream
	stream.Trim(30 * 24 * time.Hour)
}
`

func retentionAsset() library.Asset {
	return library.Asset{
		Kind: common.AssetKindTest, SkillKey: "redis-inject",
		Path: "tests/redis/retention_ac1_test.go", Name: "TestRetention_AC1_trimsOldEntries",
		Content: []byte(retentionTest),
		ACIDs:   []string{"AC-1"},
		ACTexts: []string{"Entries older than 30 days are trimmed from the stream."},
	}
}

func mustRegister(t *testing.T, e *env, r library.Run, a library.Asset) library.Registration {
	t.Helper()
	reg, err := e.lib.Register(ctx, r, a)
	if err != nil {
		t.Fatalf("Register(%s): %v", a.Name, err)
	}
	return reg
}

func record(t *testing.T, e *env, id string, status common.TestStatus, flaky bool) library.Change {
	t.Helper()
	ch, err := e.lib.RecordResult(ctx, id, status, flaky)
	if err != nil {
		t.Fatalf("RecordResult(%s, %s): %v", id, status, err)
	}
	return ch
}

func stored(t *testing.T, e *env, id string) library.Record {
	t.Helper()
	rec, err := e.store.Get(ctx, id)
	if err != nil {
		t.Fatalf("store.Get(%s): %v", id, err)
	}
	return rec
}

func events(e *env, typ string) []bus.CloudEvent { return e.bus.EventsOfType(typ) }
