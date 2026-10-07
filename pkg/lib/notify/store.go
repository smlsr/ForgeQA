package notify

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"sync"

	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Subscription is one enabled qa_notifications row.
type Subscription struct {
	ID        string
	ProjectID string
	Channel   string
	Event     string
	// TargetRef names the secret that holds the destination: a webhook URL, or
	// a comma-separated recipient list for email. Empty means the channel's
	// default reference (QA_SLACK_WEBHOOK_REF, QA_TEAMS_WEBHOOK_REF).
	TargetRef string
}

// Store reads notification rows.
type Store interface {
	// Subscriptions returns the project's enabled rows for event, in id order.
	// event is the short name (run.finished), never the bus type.
	Subscriptions(ctx context.Context, projectID, event string) ([]Subscription, error)
	// Get returns one row by id, enabled or not. A row of another project is
	// ErrNotFound.
	Get(ctx context.Context, projectID, id string) (Subscription, error)
}

// MemoryStore is an in-memory Store for tests and local runs.
type MemoryStore struct {
	mu   sync.Mutex
	rows []memoryRow
}

type memoryRow struct {
	sub     Subscription
	enabled bool
}

var _ Store = (*MemoryStore)(nil)

// NewMemoryStore returns an empty store.
func NewMemoryStore() *MemoryStore { return &MemoryStore{} }

// Add stores an enabled row.
func (m *MemoryStore) Add(s Subscription) *MemoryStore { return m.add(s, true) }

// AddDisabled stores a row that Subscriptions never returns.
func (m *MemoryStore) AddDisabled(s Subscription) *MemoryStore { return m.add(s, false) }

func (m *MemoryStore) add(s Subscription, enabled bool) *MemoryStore {
	m.mu.Lock()
	defer m.mu.Unlock()
	s.Event = normalizeEvent(s.Event)
	m.rows = append(m.rows, memoryRow{sub: s, enabled: enabled})
	return m
}

// Subscriptions implements Store.
func (m *MemoryStore) Subscriptions(_ context.Context, projectID, event string) ([]Subscription, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Subscription
	for _, r := range m.rows {
		if r.enabled && r.sub.ProjectID == projectID && r.sub.Event == event {
			out = append(out, r.sub)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// Get implements Store.
func (m *MemoryStore) Get(_ context.Context, projectID, id string) (Subscription, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, r := range m.rows {
		if r.sub.ID == id && r.sub.ProjectID == projectID {
			return r.sub, nil
		}
	}
	return Subscription{}, fmt.Errorf("%w: notification %s", ports.ErrNotFound, id)
}

// Scoper runs fn in a transaction scoped to a project's tenant. *db.DB
// satisfies it with WithSystem.
type Scoper interface {
	WithSystem(ctx context.Context, projectID string, fn func(tx *gorm.DB) error) error
}

// DBStore reads qa_notifications through the tenant-scoped transaction.
type DBStore struct {
	db Scoper
}

var _ Store = (*DBStore)(nil)

// NewDBStore returns a Store over db.
func NewDBStore(db Scoper) *DBStore { return &DBStore{db: db} }

// Subscriptions implements Store. Rows may carry the bus type or the short
// event name; both match.
func (s *DBStore) Subscriptions(ctx context.Context, projectID, event string) ([]Subscription, error) {
	var rows []models.Notification
	err := s.db.WithSystem(ctx, projectID, func(tx *gorm.DB) error {
		return tx.Where("project_id = ? AND enabled = ? AND event IN ?", projectID, true, []string{event, busTypePrefix + event}).
			Order("id").Find(&rows).Error
	})
	if err != nil {
		return nil, fmt.Errorf("notify: read qa_notifications: %w", err)
	}
	out := make([]Subscription, len(rows))
	for i, r := range rows {
		out[i] = fromModel(r)
	}
	return out, nil
}

// Get implements Store.
func (s *DBStore) Get(ctx context.Context, projectID, id string) (Subscription, error) {
	var row models.Notification
	err := s.db.WithSystem(ctx, projectID, func(tx *gorm.DB) error {
		return tx.Where("project_id = ? AND id = ?", projectID, id).Take(&row).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return Subscription{}, fmt.Errorf("%w: notification %s", ports.ErrNotFound, id)
	}
	if err != nil {
		return Subscription{}, fmt.Errorf("notify: read qa_notifications: %w", err)
	}
	return fromModel(row), nil
}

func fromModel(r models.Notification) Subscription {
	return Subscription{ID: r.ID, ProjectID: r.ProjectID, Channel: r.Channel, Event: normalizeEvent(r.Event), TargetRef: r.TargetRef}
}
