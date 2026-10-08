package clarifications

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Answer is one stored answer: who gave it and when.
type Answer struct {
	N     int
	Text  string
	Actor string
	At    time.Time
}

// Record is a qa_clarifications row as the API sees it.
type Record struct {
	ID        string
	ProjectID string
	TicketRef string
	RunID     string
	Stage     common.StageID
	Questions []common.ClarificationQuestion
	Answers   []Answer
	Status    common.ClarificationStatus
	// Assumptions are what the run proceeds on when nobody answered.
	Assumptions []string
	// Risk is true when the request closed as assumed: the result rests on
	// guesses a person never confirmed.
	Risk      bool
	Channels  []string
	CreatedAt time.Time
	ExpiresAt *time.Time
}

func (r Record) clone() Record {
	r.Questions = slices.Clone(r.Questions)
	r.Answers = slices.Clone(r.Answers)
	r.Assumptions = slices.Clone(r.Assumptions)
	r.Channels = slices.Clone(r.Channels)
	return r
}

// answered reports whether question n has an answer.
func (r Record) answered(n int) bool {
	return slices.ContainsFunc(r.Answers, func(a Answer) bool { return a.N == n })
}

// question returns question n.
func (r Record) question(n int) (common.ClarificationQuestion, bool) {
	for _, q := range r.Questions {
		if q.N == n {
			return q, true
		}
	}
	return common.ClarificationQuestion{}, false
}

// Store persists clarification requests. A SQL implementation over
// qa_clarifications supplies the production version; Update must run fn as one
// read-modify-write so two answers to the same question cannot both succeed.
type Store interface {
	// Get returns the record or ports.ErrNotFound.
	Get(ctx context.Context, id string) (Record, error)
	// List returns the records of a project, oldest first.
	List(ctx context.Context, projectID string) ([]Record, error)
	// Insert stores a new record.
	Insert(ctx context.Context, rec Record) error
	// Update applies fn to the stored record and saves the result. An error from
	// fn leaves the record unchanged and is returned as is.
	Update(ctx context.Context, id string, fn func(*Record) error) (Record, error)
}

// MemStore is the in-memory Store used by tests and the dev profile.
type MemStore struct {
	mu    sync.Mutex
	byID  map[string]*Record
	order []string
}

var _ Store = (*MemStore)(nil)

// NewMemStore returns an empty store.
func NewMemStore() *MemStore { return &MemStore{byID: map[string]*Record{}} }

// Get implements Store.
func (s *MemStore) Get(_ context.Context, id string) (Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.byID[id]
	if !ok {
		return Record{}, fmt.Errorf("%w: clarification %s", ports.ErrNotFound, id)
	}
	return rec.clone(), nil
}

// List implements Store.
func (s *MemStore) List(_ context.Context, projectID string) ([]Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []Record{}
	for _, id := range s.order {
		if rec := s.byID[id]; rec.ProjectID == projectID {
			out = append(out, rec.clone())
		}
	}
	return out, nil
}

// Insert implements Store.
func (s *MemStore) Insert(_ context.Context, rec Record) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, dup := s.byID[rec.ID]; dup {
		return fmt.Errorf("%w: clarification %s exists", ports.ErrConflict, rec.ID)
	}
	c := rec.clone()
	s.byID[rec.ID] = &c
	s.order = append(s.order, rec.ID)
	return nil
}

// Update implements Store.
func (s *MemStore) Update(_ context.Context, id string, fn func(*Record) error) (Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, ok := s.byID[id]
	if !ok {
		return Record{}, fmt.Errorf("%w: clarification %s", ports.ErrNotFound, id)
	}
	next := cur.clone()
	if err := fn(&next); err != nil {
		return Record{}, err
	}
	*cur = next
	return next.clone(), nil
}
