// Package queue serves GET /v1/queue/work, the agent work queue of screen 02:
// running, awaiting_*, waiting-author and kicked-back runs of one project. It is
// not the manual QA inbox (GET /v1/queue/manual). The handler is read-only: the
// state machine in pkg/lib/workqueue owns every transition.
package queue

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	workq "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/queue"
)

const (
	// WorkPath is the route of the work queue list.
	WorkPath = "/v1/queue/work"
	// CodeInvalidState is the error code of an unknown ?state value.
	CodeInvalidState = "invalid_state"
	// CodeInvalidPhase is the error code of an unknown ?phase value.
	CodeInvalidPhase = "invalid_phase"
)

// Item is one entry of the work queue: a qa_work_queue row joined with its run.
// ClarificationID is set while the run waits for a clarification and ApprovalID
// while it waits for an approval, so the console can link the awaiting chip.
type Item struct {
	ID              string           `json:"id"`
	RunID           string           `json:"runId,omitempty"`
	TicketRef       string           `json:"ticketRef"`
	Pass            int              `json:"pass,omitempty"`
	Mode            string           `json:"mode,omitempty"`
	Phase           string           `json:"phase,omitempty"`
	Stage           string           `json:"stage,omitempty"`
	State           common.WorkState `json:"state"`
	Reason          string           `json:"reason,omitempty"`
	ClarificationID string           `json:"clarificationId,omitempty"`
	ApprovalID      string           `json:"approvalId,omitempty"`
	UpdatedAt       time.Time        `json:"updatedAt"`
}

// Position is the keyset of a page: the last item the previous page returned.
// Items are ordered by UpdatedAt then ID, newest first.
type Position struct {
	UpdatedAt time.Time
	ID        string
}

// Filter is what a Store lists.
type Filter struct {
	// State limits the list to one state; empty lists every state.
	State common.WorkState
	// Phase limits the list to one phase; empty lists every phase.
	Phase common.Phase
	// After continues a list after the item at this position; nil starts at the newest.
	After *Position
	// Limit is the number of items to return.
	Limit int
}

// Store reads the work queue of a project.
type Store interface {
	// List returns at most f.Limit items of the project, newest first.
	List(ctx context.Context, claims common.Claims, projectID string, f Filter) ([]Item, error)
}

// Config is what Mount needs.
type Config struct {
	// Store reads the queue. A nil Store leaves the route unmounted.
	Store Store
}

// Mount registers GET /v1/queue/work on r, which sits inside the auth group so
// the claims and the verified project are on the request context.
func Mount(r chi.Router, cfg Config) {
	if cfg.Store == nil {
		return
	}
	r.Get(WorkPath, httpx.Handle(listHandler(cfg.Store)))
}

func listHandler(store Store) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		claims, ok := auth.ClaimsFrom(r.Context())
		if !ok {
			return httpx.Unauthorized("authentication required")
		}
		projectID := auth.ProjectFrom(r.Context())
		if projectID == "" {
			return httpx.BadRequest("a project is required: use the X-Forge-Project header")
		}
		limit, cursor, err := httpx.ParsePage(r)
		if err != nil {
			return err
		}
		f, err := parseFilter(r)
		if err != nil {
			return err
		}
		f.Limit = limit + 1
		if f.After, err = decodeCursor(cursor); err != nil {
			return err
		}

		items, err := store.List(r.Context(), claims, projectID, f)
		if err != nil {
			return fmt.Errorf("queue: list work: %w", err)
		}
		next := ""
		if len(items) > limit {
			items = items[:limit]
			next = encodeCursor(Position{UpdatedAt: items[limit-1].UpdatedAt, ID: items[limit-1].ID})
		}
		return httpx.WriteJSON(w, http.StatusOK, httpx.PageResponse(items, next))
	}
}

// parseFilter validates ?state against the shared state machine and ?phase
// against the pipeline phases. An unknown value is a 422 whose message lists the
// valid ones.
func parseFilter(r *http.Request) (Filter, error) {
	var f Filter
	q := r.URL.Query()
	if raw := q.Get("state"); raw != "" {
		state, err := workq.ParseState(raw)
		if err != nil {
			return f, &httpx.Error{Status: http.StatusUnprocessableEntity, Code: CodeInvalidState, Message: err.Error()}
		}
		f.State = state
	}
	if raw := q.Get("phase"); raw != "" {
		phase := common.Phase(raw)
		if !phase.Valid() {
			return f, &httpx.Error{Status: http.StatusUnprocessableEntity, Code: CodeInvalidPhase,
				Message: "phase must be one of: " + joinValues(common.Phase("").Values())}
		}
		f.Phase = phase
	}
	return f, nil
}

func joinValues[T ~string](values []T) string {
	parts := make([]string, len(values))
	for i, v := range values {
		parts[i] = string(v)
	}
	return strings.Join(parts, ", ")
}

var errBadCursor = httpx.BadRequest("cursor is not valid")

func encodeCursor(p Position) string {
	raw := p.UpdatedAt.UTC().Format(time.RFC3339Nano) + "|" + p.ID
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

func decodeCursor(cursor string) (*Position, error) {
	if cursor == "" {
		return nil, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return nil, errBadCursor
	}
	at, id, found := strings.Cut(string(raw), "|")
	if !found || id == "" {
		return nil, errBadCursor
	}
	t, err := time.Parse(time.RFC3339Nano, at)
	if err != nil {
		return nil, errBadCursor
	}
	return &Position{UpdatedAt: t, ID: id}, nil
}
