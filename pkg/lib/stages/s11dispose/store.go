package s11dispose

import (
	"context"
	"sort"
	"sync"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
)

// Render is a row of qa_output_renders.
type Render struct {
	ID    string
	RunID string
	Kind  string
	Body  string
}

// ACLink says that a test file proves acceptance criteria of a ticket
// (qa_inventory_ac_map).
type ACLink struct {
	Path      string
	TicketRef string
	ACIDs     []string
}

// Store is the part of the database S11 needs besides the work queue, the
// manual queue and the library, which have ports of their own. Every call
// names the project so an implementation scopes it to its tenant.
type Store interface {
	// SaveRender writes the rendering of kind for a run, replacing an earlier
	// one of the same (run, kind), and returns its id. A stage that runs twice
	// therefore leaves one row per kind.
	SaveRender(ctx context.Context, projectID string, r Render) (string, error)
	// PreviousVerdicts returns the verdicts of the earlier passes of a ticket,
	// oldest first, for the pass history table.
	PreviousVerdicts(ctx context.Context, projectID, ticketRef string, beforePass int) ([]common.Verdict, error)
	// LinkACs records that the test file at path proves acIDs of ticketRef.
	// Linking the same pair again changes nothing.
	LinkACs(ctx context.Context, projectID string, l ACLink) error
}

// MemStore is an in-memory Store for tests.
type MemStore struct {
	mu       sync.Mutex
	renders  map[string]map[string]Render // run -> kind -> row
	verdicts map[string][]common.Verdict  // project/ticket -> verdicts
	links    map[string]ACLink            // project/ticket/path -> link
	projects map[string]string            // project/ticket/path -> project
}

var _ Store = (*MemStore)(nil)

// NewMemStore returns an empty store.
func NewMemStore() *MemStore {
	return &MemStore{renders: map[string]map[string]Render{}, verdicts: map[string][]common.Verdict{}, links: map[string]ACLink{}, projects: map[string]string{}}
}

// AddVerdict seeds the verdict of an earlier pass.
func (m *MemStore) AddVerdict(projectID string, v common.Verdict) {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := projectID + "/" + v.TicketRef
	m.verdicts[k] = append(m.verdicts[k], v)
}

// SaveRender implements Store.
func (m *MemStore) SaveRender(_ context.Context, _ string, r Render) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.renders[r.RunID] == nil {
		m.renders[r.RunID] = map[string]Render{}
	}
	if old, ok := m.renders[r.RunID][r.Kind]; ok {
		r.ID = old.ID
	} else {
		r.ID = ids.New()
	}
	m.renders[r.RunID][r.Kind] = r
	return r.ID, nil
}

// Render returns the stored rendering of kind for a run.
func (m *MemStore) Render(runID, kind string) (Render, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.renders[runID][kind]
	return r, ok
}

// Renders returns every stored rendering of a run, ordered by kind.
func (m *MemStore) Renders(runID string) []Render {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Render
	for _, r := range m.renders[runID] {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Kind < out[j].Kind })
	return out
}

// PreviousVerdicts implements Store.
func (m *MemStore) PreviousVerdicts(_ context.Context, projectID, ticketRef string, beforePass int) ([]common.Verdict, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []common.Verdict
	for _, v := range m.verdicts[projectID+"/"+ticketRef] {
		if v.Pass < beforePass {
			out = append(out, v)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Pass < out[j].Pass })
	return out, nil
}

// LinkACs implements Store.
func (m *MemStore) LinkACs(_ context.Context, projectID string, l ACLink) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := projectID + "/" + l.TicketRef + "/" + l.Path
	cur := m.links[k]
	cur.Path, cur.TicketRef = l.Path, l.TicketRef
	for _, id := range l.ACIDs {
		if !contains(cur.ACIDs, id) {
			cur.ACIDs = append(cur.ACIDs, id)
		}
	}
	sort.Strings(cur.ACIDs)
	m.links[k] = cur
	m.projects[k] = projectID
	return nil
}

// Links returns the recorded AC links of a ticket, ordered by path.
func (m *MemStore) Links(projectID, ticketRef string) []ACLink {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []ACLink
	for k, l := range m.links {
		if l.TicketRef == ticketRef && m.projects[k] == projectID {
			out = append(out, l)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
