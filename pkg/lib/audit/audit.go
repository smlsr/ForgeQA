package audit

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
)

// DefaultLimit is the page size of a Filter without a limit.
const DefaultLimit = 50

var (
	// ErrNoSink is returned by Record when neither the context nor SetDefault
	// supplies a Sink: an audit row that cannot be written is an error, never
	// a silent success.
	ErrNoSink = errors.New("audit: no sink configured")
	// ErrNoClaims is returned by NewEntry when ctx carries no verified claims.
	ErrNoClaims = errors.New("audit: context carries no claims")
	// ErrEmptyAction is returned by NewEntry for an empty action.
	ErrEmptyAction = errors.New("audit: action is required")
)

// Entry is one row of qa_audit.
type Entry struct {
	// ID is a ULID, so id order is creation order.
	ID string `json:"id"`
	// TenantID is the tenant of the actor.
	TenantID string `json:"tenantId"`
	// ProjectID is the project the action touched, or "" for a tenant level action.
	ProjectID string `json:"projectId,omitempty"`
	// Actor is the token subject.
	Actor string `json:"actor"`
	// Action is what happened, for example project.created.
	Action string `json:"action"`
	// Payload is the redacted detail of the action.
	Payload map[string]any `json:"payload,omitempty"`
	// CreatedAt is when the row was written, UTC.
	CreatedAt time.Time `json:"createdAt"`
}

// Filter selects audit rows of one tenant. The tenant is not part of it: it is
// always the caller's, through row level security or the MemoryLog argument.
type Filter struct {
	// Actor keeps rows of one actor when set.
	Actor string
	// Action keeps rows of one action when set.
	Action string
	// From keeps rows created at or after From when it is not zero.
	From time.Time
	// To keeps rows created before To when it is not zero.
	To time.Time
	// TenantWide returns every row of the tenant, including rows that belong to
	// no project. When false only rows of ProjectIDs are returned.
	TenantWide bool
	// ProjectIDs limits the result to these projects; with TenantWide it narrows
	// the tenant to them when non-empty.
	ProjectIDs []string
	// Cursor is the id of the last row of the previous page.
	Cursor string
	// Limit is the page size; zero means DefaultLimit.
	Limit int
}

// PageLimit returns the effective page size.
func (f Filter) PageLimit() int {
	if f.Limit < 1 {
		return DefaultLimit
	}
	return f.Limit
}

// Option changes the Entry NewEntry builds.
type Option func(*Entry)

// ForProject sets the project of the entry when the action targets a project
// that is not the project of the request, for example the project a create
// request has just made.
func ForProject(projectID string) Option { return func(e *Entry) { e.ProjectID = projectID } }

// NewEntry builds the audit row for action. Tenant and actor come from the
// claims on ctx, the project from the one the auth middleware verified
// (override it with ForProject), and the payload is a redacted deep copy.
func NewEntry(ctx context.Context, action string, payload map[string]any, opts ...Option) (Entry, error) {
	if action == "" {
		return Entry{}, ErrEmptyAction
	}
	claims, ok := auth.ClaimsFrom(ctx)
	if !ok {
		return Entry{}, ErrNoClaims
	}
	e := Entry{
		ID:        ids.New(),
		TenantID:  claims.TenantID,
		ProjectID: auth.ProjectFrom(ctx),
		Actor:     claims.Subject,
		Action:    action,
		Payload:   redact.Map(payload),
		CreatedAt: time.Now().UTC(),
	}
	for _, o := range opts {
		o(&e)
	}
	return e, nil
}

// Sink stores audit entries.
type Sink interface {
	// Insert stores e under the tenant of e.
	Insert(ctx context.Context, e Entry) error
}

type sinkKey struct{}

var (
	defaultMu   sync.RWMutex
	defaultSink Sink
)

// WithSink returns ctx carrying s, which Record then prefers over the default.
func WithSink(ctx context.Context, s Sink) context.Context {
	return context.WithValue(ctx, sinkKey{}, s)
}

// SetDefault sets the process wide Sink Record falls back to. qa-api sets it
// once at startup; a test sets it and restores the previous value.
func SetDefault(s Sink) (previous Sink) {
	defaultMu.Lock()
	defer defaultMu.Unlock()
	previous, defaultSink = defaultSink, s
	return previous
}

func sinkFrom(ctx context.Context) Sink {
	if s, ok := ctx.Value(sinkKey{}).(Sink); ok && s != nil {
		return s
	}
	defaultMu.RLock()
	defer defaultMu.RUnlock()
	return defaultSink
}

// Record writes one audit row for action by the caller on ctx. It is the
// helper every write handler uses: pass the action name and the facts that
// identify the change. An error means the row was not written.
func Record(ctx context.Context, action string, payload map[string]any, opts ...Option) error {
	e, err := NewEntry(ctx, action, payload, opts...)
	if err != nil {
		return err
	}
	s := sinkFrom(ctx)
	if s == nil {
		return ErrNoSink
	}
	if err := s.Insert(ctx, e); err != nil {
		return fmt.Errorf("audit: record %s: %w", action, err)
	}
	return nil
}
