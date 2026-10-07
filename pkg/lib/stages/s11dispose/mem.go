package s11dispose

import (
	"context"
	"fmt"
	"sort"
	"sync"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
)

// MemRenderStore is a RenderStore in memory, for tests and for processes with
// no database.
type MemRenderStore struct {
	mu   sync.Mutex
	rows map[string]memRender
	ord  []string
}

type memRender struct{ id, projectID, runID, kind, body string }

var _ RenderStore = (*MemRenderStore)(nil)

// NewMemRenderStore returns an empty store.
func NewMemRenderStore() *MemRenderStore { return &MemRenderStore{rows: map[string]memRender{}} }

// Put implements RenderStore.
func (s *MemRenderStore) Put(_ context.Context, projectID, runID, kind, body string) (string, error) {
	if runID == "" || kind == "" {
		return "", fmt.Errorf("s11dispose: render needs a run id and a kind")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	key := runID + "|" + kind
	row, ok := s.rows[key]
	if !ok {
		row = memRender{id: ids.New(), projectID: projectID, runID: runID, kind: kind}
		s.ord = append(s.ord, key)
	}
	row.body = body
	s.rows[key] = row
	return row.id, nil
}

// Body returns the stored render of kind for a run.
func (s *MemRenderStore) Body(runID, kind string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	row, ok := s.rows[runID+"|"+kind]
	return row.body, ok
}

// Kinds returns the kinds stored for a run, sorted.
func (s *MemRenderStore) Kinds(runID string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for _, row := range s.rows {
		if row.runID == runID {
			out = append(out, row.kind)
		}
	}
	sort.Strings(out)
	return out
}

// MemInventory is an Inventory in memory.
type MemInventory struct {
	mu    sync.Mutex
	links map[string]map[string]bool
}

var _ Inventory = (*MemInventory)(nil)

// NewMemInventory returns an empty inventory.
func NewMemInventory() *MemInventory { return &MemInventory{links: map[string]map[string]bool{}} }

// MapTests implements Inventory.
func (m *MemInventory) MapTests(_ context.Context, projectID, ticketRef string, links []TestLink) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, l := range links {
		key := projectID + "|" + l.Path
		if m.links[key] == nil {
			m.links[key] = map[string]bool{}
		}
		for _, ac := range l.ACIDs {
			m.links[key][ticketRef+"|"+ac] = true
		}
	}
	return nil
}

// ACs returns the "ticketRef|acId" links of a file, sorted.
func (m *MemInventory) ACs(projectID, path string) []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []string
	for k := range m.links[projectID+"|"+path] {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Files returns the number of files in the inventory.
func (m *MemInventory) Files() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.links)
}
