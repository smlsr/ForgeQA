// Package queue serves the agent work queue of screen 02: GET /v1/queue/work.
//
// The list is a read-only join of qa_work_queue and qa_runs. The handler never
// moves an item between states; pkg/lib/workqueue owns the state machine and
// the worker is its only writer. The human manual inbox (qa_manual_queue) is a
// different queue and is not served here.
package queue

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
)

const (
	// WorkPath is the route of the work queue list.
	WorkPath = "/v1/queue/work"

	// CodeInvalidState is the error code of a ?state outside common.WorkState.
	CodeInvalidState = "invalid_state"
	// CodeInvalidPhase is the error code of a ?phase outside common.Phase.
	CodeInvalidPhase = "invalid_phase"
)

// Item is one work queue entry with the facts of its run.
type Item struct {
	// ID is the qa_work_queue row id.
	ID string `json:"id"`
	// RunID is the run the item belongs to; empty for an item without a run.
	RunID     string `json:"runId,omitempty"`
	TicketRef string `json:"ticketRef"`
	// Pass and Mode come from the run and are null for an item without one.
	Pass  *int    `json:"pass"`
	Mode  *string `json:"mode"`
	Phase string  `json:"phase,omitempty"`
	Stage string  `json:"stage,omitempty"`
	// State is a common.WorkState value.
	State  common.WorkState `json:"state"`
	Reason string           `json:"reason,omitempty"`
	// AwaitingReason is why a parked item waits; set only for awaiting_* states.
	AwaitingReason string `json:"awaitingReason,omitempty"`
	// ClarificationID is the open clarification of an awaiting_clarification item.
	ClarificationID string `json:"clarificationId,omitempty"`
	// ApprovalID is the pending approval of an awaiting_plan_approval or
	// awaiting_steps_accept item.
	ApprovalID string    `json:"approvalId,omitempty"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

// Query is one list request after validation.
type Query struct {
	ProjectID string
	// State filters on one work state; empty means every state.
	State common.WorkState
	// Phase filters on one phase; empty means every phase.
	Phase common.Phase
	// Limit is the page size. A Store returns at most Limit+1 items so the
	// handler can tell whether another page exists.
	Limit int
	// After is the keyset position of the previous page, if any.
	After *Position
}

// Position is where a page ended: items sort by UpdatedAt then ID, newest first.
type Position struct {
	UpdatedAt time.Time
	ID        string
}

// Store reads the work queue of one project.
type Store interface {
	List(ctx context.Context, claims common.Claims, q Query) ([]Item, error)
}

// Config is what Mount needs.
type Config struct {
	Store Store
	// Claims returns the caller's claims put on the context by the Bearer middleware.
	Claims func(ctx context.Context) (common.Claims, bool)
	// Project returns the project id the Project middleware verified.
	Project func(ctx context.Context) string
}

// Mount registers GET /v1/queue/work on r.
func Mount(r chi.Router, cfg Config) {
	r.Get(WorkPath, httpx.Handle(listHandler(cfg)))
}

type invalidValue struct {
	Code    string   `json:"code"`
	Message string   `json:"message"`
	Valid   []string `json:"valid"`
}

func writeInvalid(w http.ResponseWriter, code, field string, valid []string) {
	_ = httpx.WriteJSON(w, http.StatusUnprocessableEntity, invalidValue{
		Code:    code,
		Message: fmt.Sprintf("%s must be one of: %s", field, strings.Join(valid, ", ")),
		Valid:   valid,
	})
}

func listHandler(cfg Config) httpx.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		claims, ok := cfg.Claims(r.Context())
		if !ok {
			return httpx.Unauthorized("authentication required")
		}
		projectID := cfg.Project(r.Context())
		if projectID == "" {
			return httpx.BadRequest("a project is required: use the X-Forge-Project header")
		}
		limit, cursor, err := httpx.ParsePage(r)
		if err != nil {
			return err
		}

		q := Query{ProjectID: projectID, Limit: limit}
		if raw := r.URL.Query().Get("state"); raw != "" {
			state := common.WorkState(raw)
			if !state.Valid() {
				writeInvalid(w, CodeInvalidState, "state", workStates())
				return nil
			}
			q.State = state
		}
		if raw := r.URL.Query().Get("phase"); raw != "" {
			phase := common.Phase(raw)
			if !phase.Valid() {
				writeInvalid(w, CodeInvalidPhase, "phase", phases())
				return nil
			}
			q.Phase = phase
		}
		if cursor != "" {
			pos, err := decodeCursor(cursor)
			if err != nil {
				return httpx.BadRequest("cursor is not valid")
			}
			q.After = &pos
		}

		items, err := cfg.Store.List(r.Context(), claims, q)
		if err != nil {
			return fmt.Errorf("list work queue: %w", err)
		}
		next := ""
		if len(items) > limit {
			items = items[:limit]
			next = encodeCursor(Position{UpdatedAt: items[limit-1].UpdatedAt, ID: items[limit-1].ID})
		}
		return httpx.WriteJSON(w, http.StatusOK, httpx.PageResponse(items, next))
	}
}

func workStates() []string {
	var out []string
	for _, s := range common.WorkState("").Values() {
		out = append(out, string(s))
	}
	return out
}

func phases() []string {
	var out []string
	for _, p := range common.Phase("").Values() {
		out = append(out, string(p))
	}
	return out
}

var errCursor = errors.New("queue: malformed cursor")

func encodeCursor(p Position) string {
	raw := p.UpdatedAt.UTC().Format(time.RFC3339Nano) + "|" + p.ID
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

func decodeCursor(s string) (Position, error) {
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return Position{}, errCursor
	}
	at, id, found := strings.Cut(string(raw), "|")
	if !found || id == "" {
		return Position{}, errCursor
	}
	t, err := time.Parse(time.RFC3339Nano, at)
	if err != nil {
		return Position{}, errCursor
	}
	return Position{UpdatedAt: t, ID: id}, nil
}
