package approvals

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
)

// systemActor decides approvals that expire.
const systemActor = "system"

// Deps are the collaborators of a Service.
type Deps struct {
	// Store and Bus are required.
	Store Store
	Bus   bus.Publisher
	// Registry holds the kind handlers; Default when nil.
	Registry *Registry
	// Settings supplies approvals.ttlHours; the default (72 hours) when nil.
	Settings SettingsFunc
	// Clock stamps requests and decisions; the real clock when nil.
	Clock clock.Clock
}

// Service is the approval inbox. It implements ports.Approvals.
type Service struct {
	deps Deps
}

var _ ports.Approvals = (*Service)(nil)

// New builds a Service and reports every missing required collaborator.
func New(deps Deps) (*Service, error) {
	var missing []string
	if deps.Store == nil {
		missing = append(missing, "Store")
	}
	if deps.Bus == nil {
		missing = append(missing, "Bus")
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("%w: approvals.Deps missing %v", ports.ErrInvalid, missing)
	}
	if deps.Registry == nil {
		deps.Registry = Default
	}
	if deps.Clock == nil {
		deps.Clock = clock.Real{}
	}
	return &Service{deps: deps}, nil
}

// Registry returns the registry whose handlers the service calls.
func (s *Service) Registry() *Registry { return s.deps.Registry }

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ports.ErrInvalid, fmt.Sprintf(format, args...))
}

// Request opens a pending approval and publishes approval.requested. When the
// event cannot be published the stored approval is returned with an error that
// wraps ErrPublish.
func (s *Service) Request(ctx context.Context, req common.ApprovalRequest) (common.Approval, error) {
	switch {
	case strings.TrimSpace(req.ProjectID) == "":
		return common.Approval{}, invalid("projectId is required")
	case !req.Kind.Valid():
		return common.Approval{}, invalid("kind %q is not an approval kind", req.Kind)
	case strings.TrimSpace(req.Subject) == "":
		return common.Approval{}, invalid("subject is required")
	}
	settings, err := resolveSettings(ctx, s.deps.Settings, req.ProjectID)
	if err != nil {
		return common.Approval{}, fmt.Errorf("approvals: read settings: %w", err)
	}
	now := s.deps.Clock.Now()
	created := common.NewTimestamp(now)
	requestedBy := strings.TrimSpace(req.RequestedBy)
	if requestedBy == "" {
		requestedBy = systemActor
	}
	rec := Record{
		Approval: common.Approval{
			ID: ids.New(), ProjectID: req.ProjectID, RunID: req.RunID, Kind: req.Kind, Subject: req.Subject,
			State: common.ApprovalPending, RequestedBy: requestedBy, CreatedAt: &created,
		},
		Payload:   req.Payload,
		ExpiresAt: now.Add(settings.TTL),
	}
	if err := s.deps.Store.Insert(ctx, rec); err != nil {
		return common.Approval{}, fmt.Errorf("approvals: store request: %w", err)
	}
	data := map[string]any{
		"approvalId": rec.ID, "kind": string(rec.Kind), "projectId": rec.ProjectID, "subject": rec.Subject,
	}
	if rec.RunID != "" {
		data["runId"] = rec.RunID
	}
	if err := s.deps.Bus.Publish(ctx, bus.Event{Type: bus.TypeApprovalRequested, Data: data}); err != nil {
		return rec.Approval, fmt.Errorf("%w: %s: %w", ErrPublish, bus.TypeApprovalRequested, err)
	}
	return rec.Approval, nil
}

// Get returns one approval with its payload, or ports.ErrNotFound.
func (s *Service) Get(ctx context.Context, id string) (Record, error) {
	return s.deps.Store.Get(ctx, id)
}

// List returns the approvals of a project that match f, newest first.
func (s *Service) List(ctx context.Context, projectID string, f Filter) ([]Record, error) {
	return s.deps.Store.List(ctx, projectID, f)
}

// Await returns the decided approval, or the pending one with ports.ErrAwaiting.
func (s *Service) Await(ctx context.Context, id string) (common.Approval, error) {
	rec, err := s.deps.Store.Get(ctx, id)
	if err != nil {
		return common.Approval{}, err
	}
	if rec.State == common.ApprovalPending {
		return rec.Approval, ports.ErrAwaiting
	}
	return rec.Approval, nil
}

// Decide records the decision, runs the handler registered for the kind and
// publishes approval.decided. A second decision returns ports.ErrAlreadyDecided
// with the stored approval; an unknown id returns ports.ErrNotFound. A handler
// that fails puts the approval back to pending and its error is returned. When
// only the event cannot be published the stored approval is returned with an
// error that wraps ErrPublish.
func (s *Service) Decide(ctx context.Context, id string, d common.ApprovalDecision) (common.Approval, error) {
	rec, err := s.deps.Store.Get(ctx, id)
	if err != nil {
		return common.Approval{}, err
	}
	if rec.State == common.ApprovalPending && !rec.ExpiresAt.IsZero() && !s.deps.Clock.Now().Before(rec.ExpiresAt) {
		if _, err := s.Sweep(ctx); err != nil && !errors.Is(err, ErrPublish) {
			return rec.Approval, err
		}
		if rec, err = s.deps.Store.Get(ctx, id); err != nil {
			return common.Approval{}, err
		}
	}
	if rec.State != common.ApprovalPending {
		return rec.Approval, fmt.Errorf("%w: approval %s is %s", ports.ErrAlreadyDecided, id, rec.State)
	}
	actor := strings.TrimSpace(d.Actor)
	if actor == "" {
		return rec.Approval, invalid("actor is required")
	}
	reason := strings.TrimSpace(d.Reason)
	state := common.ApprovalRejected
	if d.Approve {
		state = common.ApprovalApproved
	}
	decided, err := s.deps.Store.Resolve(ctx, id, state, actor, reason, s.deps.Clock.Now())
	if err != nil {
		return decided.Approval, err
	}
	if h := s.deps.Registry.Lookup(decided.Kind); h != nil {
		herr := h(ctx, Decision{Approval: decided.Approval, Payload: decided.Payload, Approve: d.Approve, Actor: actor, Reason: reason})
		if herr != nil {
			if rerr := s.deps.Store.Reopen(ctx, id); rerr != nil {
				herr = errors.Join(herr, fmt.Errorf("approvals: reopen %s: %w", id, rerr))
			}
			return rec.Approval, fmt.Errorf("approvals: %s handler: %w", decided.Kind, herr)
		}
	}
	return decided.Approval, s.publishDecided(ctx, decided.Approval)
}

func (s *Service) publishDecided(ctx context.Context, a common.Approval) error {
	data := map[string]any{
		"approvalId": a.ID, "kind": string(a.Kind), "state": string(a.State), "actor": a.DecidedBy,
		"projectId": a.ProjectID,
	}
	if a.RunID != "" {
		data["runId"] = a.RunID
	}
	if a.State == common.ApprovalExpired {
		data["actor"] = systemActor
	}
	if err := s.deps.Bus.Publish(ctx, bus.Event{Type: bus.TypeApprovalDecided, Data: data}); err != nil {
		return fmt.Errorf("%w: %s: %w", ErrPublish, bus.TypeApprovalDecided, err)
	}
	return nil
}

// Sweep expires every pending approval whose time is up and publishes
// approval.decided for each. It returns how many it expired. The expiry
// sweeper of the poller calls it on a timer; Decide calls it for an approval it
// finds past its time.
func (s *Service) Sweep(ctx context.Context) (int, error) {
	expired, err := s.deps.Store.ExpirePending(ctx, s.deps.Clock.Now())
	if err != nil {
		return 0, fmt.Errorf("approvals: expire: %w", err)
	}
	var errs []error
	for _, rec := range expired {
		if err := s.publishDecided(ctx, rec.Approval); err != nil {
			errs = append(errs, err)
		}
	}
	return len(expired), errors.Join(errs...)
}
