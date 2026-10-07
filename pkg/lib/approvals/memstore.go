package approvals

import (
	"bytes"
	"context"
	"fmt"
	"sort"
	"sync"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// MemStore is a Store in memory, for tests and for processes with no database.
type MemStore struct {
	mu    sync.Mutex
	recs  map[string]Record
	order []string
}

var _ Store = (*MemStore)(nil)

// NewMemStore returns an empty store.
func NewMemStore() *MemStore { return &MemStore{recs: map[string]Record{}} }

func cloneRecord(r Record) Record {
	r.Payload = bytes.Clone(r.Payload)
	return r
}

// Insert implements Store.
func (s *MemStore) Insert(_ context.Context, rec Record) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, dup := s.recs[rec.ID]; dup {
		return fmt.Errorf("%w: approval %s already exists", ports.ErrConflict, rec.ID)
	}
	s.recs[rec.ID] = cloneRecord(rec)
	s.order = append(s.order, rec.ID)
	return nil
}

// Get implements Store.
func (s *MemStore) Get(_ context.Context, id string) (Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.recs[id]
	if !ok {
		return Record{}, fmt.Errorf("%w: approval %s", ports.ErrNotFound, id)
	}
	return cloneRecord(rec), nil
}

// List implements Store.
func (s *MemStore) List(_ context.Context, projectID string, f Filter) ([]Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Record
	for _, id := range s.order {
		rec := s.recs[id]
		switch {
		case rec.ProjectID != projectID:
		case f.Kind != "" && rec.Kind != f.Kind:
		case f.State != "" && rec.State != f.State:
		case f.RunID != "" && rec.RunID != f.RunID:
		default:
			out = append(out, cloneRecord(rec))
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return created(out[i]).After(created(out[j])) })
	return out, nil
}

func created(r Record) time.Time {
	if r.CreatedAt == nil {
		return time.Time{}
	}
	return r.CreatedAt.Time
}

// Resolve implements Store.
func (s *MemStore) Resolve(_ context.Context, id string, state common.ApprovalState, actor, reason string, at time.Time) (Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.recs[id]
	if !ok {
		return Record{}, fmt.Errorf("%w: approval %s", ports.ErrNotFound, id)
	}
	if rec.State != common.ApprovalPending {
		return cloneRecord(rec), fmt.Errorf("%w: approval %s is %s", ports.ErrAlreadyDecided, id, rec.State)
	}
	ts := common.NewTimestamp(at)
	rec.State, rec.DecidedBy, rec.Reason, rec.DecidedAt = state, actor, reason, &ts
	s.recs[id] = rec
	return cloneRecord(rec), nil
}

// Reopen implements Store.
func (s *MemStore) Reopen(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.recs[id]
	if !ok {
		return fmt.Errorf("%w: approval %s", ports.ErrNotFound, id)
	}
	rec.State, rec.DecidedBy, rec.Reason, rec.DecidedAt = common.ApprovalPending, "", "", nil
	s.recs[id] = rec
	return nil
}

// ExpirePending implements Store.
func (s *MemStore) ExpirePending(_ context.Context, now time.Time) ([]Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Record
	for _, id := range s.order {
		rec := s.recs[id]
		if rec.State != common.ApprovalPending || rec.ExpiresAt.IsZero() || rec.ExpiresAt.After(now) {
			continue
		}
		ts := common.NewTimestamp(now)
		rec.State, rec.DecidedAt = common.ApprovalExpired, &ts
		s.recs[id] = rec
		out = append(out, cloneRecord(rec))
	}
	return out, nil
}
