package steps

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Revision is one qa_test_step_sets row: a revision of the English steps of a
// ticket, with what the API stores around the set itself.
type Revision struct {
	// Set is the schemas/test-step-set.json body plus the row's ids and state.
	Set common.TestStepSet
	// ProjectID is the project the revision belongs to.
	ProjectID string
	// Author is the subject of a human revision, or "ai" for a generated one.
	Author string
	// Diff is the change list stored when the revision was created, or nil.
	Diff *common.StepsDiff
	// CreatedAt is when the row was written (UTC).
	CreatedAt time.Time
	// JiraWrittenAt is set by the poller once the accepted steps are in Jira.
	JiraWrittenAt *time.Time
}

// Comment is one qa_step_comments row. StepID is empty for a comment on the
// whole set.
type Comment struct {
	ID                 string
	StepSetID          string
	StepID             string
	Author             string
	Body               string
	ResolvedByRevision *int
	CreatedAt          time.Time
}

// Store is the persistence of the steps API. Every method acts inside one
// project; a revision of another project is ports.ErrNotFound. Methods that
// change state take the time to record so tests control the clock.
type Store interface {
	// List returns every revision of a ticket, oldest revision first.
	List(ctx context.Context, projectID, ticketRef string) ([]Revision, error)
	// Get returns one revision, or ports.ErrNotFound.
	Get(ctx context.Context, projectID, id string) (Revision, error)
	// Create stores rev as a new revision of base's ticket and marks base
	// superseded, in one step. It returns ports.ErrInvalidState when base is no
	// longer in_review, and ports.ErrConflict when a newer revision exists.
	Create(ctx context.Context, projectID, baseID string, rev Revision) error
	// Accept accepts revision id for actor and supersedes every other revision of
	// the ticket that is in_review or accepted. changed is false when id was
	// accepted already. A rejected or superseded revision returns
	// ports.ErrInvalidState.
	Accept(ctx context.Context, projectID, id, actor string, at time.Time) (rev Revision, changed bool, err error)
	// Reject rejects an in_review revision and stores the reason as a comment on
	// the whole set. Any other status returns ports.ErrInvalidState.
	Reject(ctx context.Context, projectID, id string, reason Comment, at time.Time) (Revision, error)
	// AddComment stores c on the revision c.StepSetID.
	AddComment(ctx context.Context, projectID string, c Comment) error
	// Comments returns the comments of every revision of a ticket, oldest first.
	Comments(ctx context.Context, projectID, ticketRef string) ([]Comment, error)
	// ResolveComments marks the unresolved comments of the ticket's revisions
	// older than revision as resolved by it, and returns how many it marked.
	ResolveComments(ctx context.Context, projectID, ticketRef string, revision int) (int, error)
}

// MemStore is the in-memory Store.
type MemStore struct {
	mu       sync.Mutex
	revs     map[string]*Revision
	comments []Comment
}

var _ Store = (*MemStore)(nil)

// NewMemStore returns an empty Store.
func NewMemStore() *MemStore { return &MemStore{revs: map[string]*Revision{}} }

// Seed stores rev as it is, for tests and for the worker's own revisions.
func (m *MemStore) Seed(rev Revision) {
	m.mu.Lock()
	defer m.mu.Unlock()
	rev.Set.Steps = slices.Clone(rev.Set.Steps)
	m.revs[rev.Set.ID] = &rev
}

func clone(r *Revision) Revision {
	out := *r
	out.Set.Steps = slices.Clone(r.Set.Steps)
	return out
}

func (m *MemStore) find(projectID, id string) (*Revision, error) {
	r, ok := m.revs[id]
	if !ok || r.ProjectID != projectID {
		return nil, fmt.Errorf("%w: step set %s", ports.ErrNotFound, id)
	}
	return r, nil
}

func (m *MemStore) ticket(projectID, ticketRef string) []*Revision {
	var out []*Revision
	for _, r := range m.revs {
		if r.ProjectID == projectID && r.Set.TicketRef == ticketRef {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Set.Revision < out[j].Set.Revision })
	return out
}

// List implements Store.
func (m *MemStore) List(_ context.Context, projectID, ticketRef string) ([]Revision, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []Revision{}
	for _, r := range m.ticket(projectID, ticketRef) {
		out = append(out, clone(r))
	}
	return out, nil
}

// Get implements Store.
func (m *MemStore) Get(_ context.Context, projectID, id string) (Revision, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, err := m.find(projectID, id)
	if err != nil {
		return Revision{}, err
	}
	return clone(r), nil
}

// Create implements Store.
func (m *MemStore) Create(_ context.Context, projectID, baseID string, rev Revision) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	base, err := m.find(projectID, baseID)
	if err != nil {
		return err
	}
	if base.Set.Status != common.StepSetStatusInReview {
		return fmt.Errorf("%w: step set %s is %s", ports.ErrInvalidState, baseID, base.Set.Status)
	}
	all := m.ticket(projectID, base.Set.TicketRef)
	if last := all[len(all)-1]; last.Set.Revision != base.Set.Revision || rev.Set.Revision != last.Set.Revision+1 {
		return fmt.Errorf("%w: revision %d of %s is not the latest", ports.ErrConflict, base.Set.Revision, base.Set.TicketRef)
	}
	base.Set.Status = common.StepSetStatusSuperseded
	rev.ProjectID = projectID
	rev.Set.Steps = slices.Clone(rev.Set.Steps)
	m.revs[rev.Set.ID] = &rev
	return nil
}

// Accept implements Store.
func (m *MemStore) Accept(_ context.Context, projectID, id, actor string, at time.Time) (Revision, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, err := m.find(projectID, id)
	if err != nil {
		return Revision{}, false, err
	}
	switch r.Set.Status {
	case common.StepSetStatusAccepted:
		return clone(r), false, nil
	case common.StepSetStatusInReview:
	default:
		return Revision{}, false, fmt.Errorf("%w: step set %s is %s", ports.ErrInvalidState, id, r.Set.Status)
	}
	for _, other := range m.ticket(projectID, r.Set.TicketRef) {
		if other != r && (other.Set.Status == common.StepSetStatusInReview || other.Set.Status == common.StepSetStatusAccepted) {
			other.Set.Status = common.StepSetStatusSuperseded
		}
	}
	ts := common.NewTimestamp(at)
	r.Set.Status = common.StepSetStatusAccepted
	r.Set.AcceptedBy = actor
	r.Set.AcceptedAt = &ts
	return clone(r), true, nil
}

// Reject implements Store.
func (m *MemStore) Reject(_ context.Context, projectID, id string, reason Comment, at time.Time) (Revision, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, err := m.find(projectID, id)
	if err != nil {
		return Revision{}, err
	}
	if r.Set.Status != common.StepSetStatusInReview {
		return Revision{}, fmt.Errorf("%w: step set %s is %s", ports.ErrInvalidState, id, r.Set.Status)
	}
	r.Set.Status = common.StepSetStatusRejected
	reason.StepSetID, reason.StepID, reason.CreatedAt = id, "", at
	m.comments = append(m.comments, reason)
	return clone(r), nil
}

// AddComment implements Store.
func (m *MemStore) AddComment(_ context.Context, projectID string, c Comment) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, err := m.find(projectID, c.StepSetID); err != nil {
		return err
	}
	m.comments = append(m.comments, c)
	return nil
}

// Comments implements Store.
func (m *MemStore) Comments(_ context.Context, projectID, ticketRef string) ([]Comment, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	in := map[string]bool{}
	for _, r := range m.ticket(projectID, ticketRef) {
		in[r.Set.ID] = true
	}
	out := []Comment{}
	for _, c := range m.comments {
		if in[c.StepSetID] {
			out = append(out, c)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out, nil
}

// ResolveComments implements Store.
func (m *MemStore) ResolveComments(_ context.Context, projectID, ticketRef string, revision int) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	older := map[string]bool{}
	for _, r := range m.ticket(projectID, ticketRef) {
		if r.Set.Revision < revision {
			older[r.Set.ID] = true
		}
	}
	n := 0
	for i := range m.comments {
		c := &m.comments[i]
		if older[c.StepSetID] && c.ResolvedByRevision == nil {
			rev := revision
			c.ResolvedByRevision = &rev
			n++
		}
	}
	return n, nil
}

// rejectedPrefix starts the comment Reject stores, so a reader can tell the
// reason from an ordinary whole-set comment.
const rejectedPrefix = "Rejected: "

// rejectionReason returns the reason of a rejected revision from its comments.
func rejectionReason(cs []Comment, setID string) string {
	reason := ""
	for _, c := range cs {
		if c.StepSetID == setID && c.StepID == "" && strings.HasPrefix(c.Body, rejectedPrefix) {
			reason = strings.TrimPrefix(c.Body, rejectedPrefix)
		}
	}
	return reason
}
