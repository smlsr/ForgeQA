// Package approvals holds the HTTP handlers of the plan review and the
// approvals inbox:
//
//	GET  /v1/runs/{id}/plan   the plan of a run: cases, RTM, selections, approval
//	POST /v1/runs/{id}/plan   approve it, or send it back for rework with a reason
//	GET  /v1/approvals        the inbox, filtered by kind and state, paginated
//	GET  /v1/approvals/{id}   one approval
//	POST /v1/approvals/{id}   approve or reject it; the kind handler applies the effect
//
// The handlers are a thin layer over pkg/lib/approvals (A-011). A project comes
// from the token and the X-Forge-Project header, never from a body, and a run
// or approval of another project is a 404, so an id never confirms that
// something exists elsewhere.
package approvals

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	lib "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/approvals"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

// Route patterns, exactly as registered and as listed in auth.Routes.
const (
	PlanPath      = "/v1/runs/{id}/plan"
	ListPath      = "/v1/approvals"
	ApprovalPath  = "/v1/approvals/{id}"
	maxBodyBytes  = 16 << 10
	maxReasonRune = 2000
)

// Codes of the API error body that this package adds to the shared ones.
const (
	CodeReasonRequired = "reason_required"
	CodeAlreadyDecided = "already_decided"
)

// Inbox is the part of *approvals.Service the handlers use.
type Inbox interface {
	Get(ctx context.Context, id string) (lib.Record, error)
	List(ctx context.Context, projectID string, f lib.Filter) ([]lib.Record, error)
	Decide(ctx context.Context, id string, d common.ApprovalDecision) (common.Approval, error)
}

// Plans is the part of *approvals.Plans the handlers use.
type Plans interface {
	View(ctx context.Context, projectID, runID string) (lib.PlanView, error)
	Decide(ctx context.Context, projectID, runID string, d lib.PlanDecision) (lib.PlanApproval, error)
}

var (
	_ Inbox = (*lib.Service)(nil)
	_ Plans = (*lib.Plans)(nil)
)

// Config is what Mount needs. A nil collaborator leaves its routes unmounted.
type Config struct {
	// Inbox serves /v1/approvals.
	Inbox Inbox
	// Plans serves /v1/runs/{id}/plan.
	Plans Plans
}

// Mount registers the routes on r, which must sit inside the auth middleware
// group.
func Mount(r chi.Router, cfg Config) {
	h := handlers{cfg}
	if cfg.Plans != nil {
		r.Get(PlanPath, httpx.Handle(h.plan))
		r.Post(PlanPath, httpx.Handle(h.decidePlan))
	}
	if cfg.Inbox != nil {
		r.Get(ListPath, httpx.Handle(h.list))
		r.Get(ApprovalPath, httpx.Handle(h.get))
		r.Post(ApprovalPath, httpx.Handle(h.decide))
	}
}

type handlers struct{ cfg Config }

func (h handlers) plan(w http.ResponseWriter, r *http.Request) error {
	project, err := projectOf(r)
	if err != nil {
		return err
	}
	view, err := h.cfg.Plans.View(r.Context(), project, chi.URLParam(r, "id"))
	if err != nil {
		return mapError(err, "run")
	}
	return write(w, http.StatusOK, view)
}

// decisionRequest is the body of both decision routes.
type decisionRequest struct {
	Decision string `json:"decision"`
	Reason   string `json:"reason"`
}

func (b *decisionRequest) clean() { b.Reason = strings.TrimSpace(b.Reason) }

func (b decisionRequest) reasonTooLong() bool { return len([]rune(b.Reason)) > maxReasonRune }

func (h handlers) decidePlan(w http.ResponseWriter, r *http.Request) error {
	project, err := projectOf(r)
	if err != nil {
		return err
	}
	claims, ok := auth.ClaimsFrom(r.Context())
	if !ok || claims.Subject == "" {
		return httpx.Unauthorized("authentication required")
	}
	var body decisionRequest
	if err := httpx.DecodeJSON(r, &body, maxBodyBytes, httpx.Strict()); err != nil {
		return err
	}
	body.clean()
	var approve bool
	switch body.Decision {
	case "approve":
		approve = true
	case "rework":
	default:
		return httpx.Unprocessable("decision must be approve or rework")
	}
	if body.reasonTooLong() {
		return httpx.Unprocessable("reason is too long")
	}
	runID := chi.URLParam(r, "id")
	pa, err := h.cfg.Plans.Decide(r.Context(), project, runID, lib.PlanDecision{Approve: approve, Actor: claims.Subject, Reason: body.Reason})
	if err != nil {
		if !errors.Is(err, lib.ErrPublish) {
			return mapError(err, "run")
		}
		logPublish(r.Context(), "plan_event_publish_failed", "run_id", runID, err)
	}
	return write(w, http.StatusOK, PlanDecision{RunID: runID, State: pa.State, Actor: pa.Actor, DecidedAt: common.NewTimestamp(pa.DecidedAt)})
}

func (h handlers) list(w http.ResponseWriter, r *http.Request) error {
	project, err := projectOf(r)
	if err != nil {
		return err
	}
	limit, cursor, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	offset, err := decodeCursor(cursor)
	if err != nil {
		return err
	}
	var f lib.Filter
	q := r.URL.Query()
	if kind := q.Get("kind"); kind != "" {
		k, perr := common.ParseApprovalKind(kind)
		if perr != nil {
			return httpx.BadRequest("kind is not a declared approval kind")
		}
		f.Kind = k
	}
	if state := q.Get("state"); state != "" {
		s, perr := common.ParseApprovalState(state)
		if perr != nil {
			return httpx.BadRequest("state must be pending, approved, rejected or expired")
		}
		f.State = s
	}
	recs, err := h.cfg.Inbox.List(r.Context(), project, f)
	if err != nil {
		return err
	}
	page, next := window(recs, offset, limit)
	items := make([]Item, 0, len(page))
	for _, rec := range page {
		items = append(items, itemOf(rec))
	}
	return write(w, http.StatusOK, httpx.PageResponse(items, next))
}

func (h handlers) get(w http.ResponseWriter, r *http.Request) error {
	rec, err := h.record(r)
	if err != nil {
		return err
	}
	return write(w, http.StatusOK, itemOf(rec))
}

func (h handlers) decide(w http.ResponseWriter, r *http.Request) error {
	rec, err := h.record(r)
	if err != nil {
		return err
	}
	claims, ok := auth.ClaimsFrom(r.Context())
	if !ok || claims.Subject == "" {
		return httpx.Unauthorized("authentication required")
	}
	if !lib.MayDecide(rec.Kind, claims.Roles) {
		return httpx.Forbidden("your role may not decide an approval of kind " + string(rec.Kind))
	}
	var body decisionRequest
	if err := httpx.DecodeJSON(r, &body, maxBodyBytes, httpx.Strict()); err != nil {
		return err
	}
	body.clean()
	var approve bool
	switch body.Decision {
	case "approve":
		approve = true
	case "reject":
	default:
		return httpx.Unprocessable("decision must be approve or reject")
	}
	if body.reasonTooLong() {
		return httpx.Unprocessable("reason is too long")
	}
	_, err = h.cfg.Inbox.Decide(r.Context(), rec.ID, common.ApprovalDecision{Approve: approve, Actor: claims.Subject, Reason: body.Reason})
	if err != nil {
		if !errors.Is(err, lib.ErrPublish) {
			return mapError(err, "approval")
		}
		logPublish(r.Context(), "approval_event_publish_failed", "approval_id", rec.ID, err)
	}
	decided, err := h.cfg.Inbox.Get(r.Context(), rec.ID)
	if err != nil {
		return mapError(err, "approval")
	}
	return write(w, http.StatusOK, itemOf(decided))
}

// record loads the approval named by the path and answers 404 when it does not
// exist or belongs to another project.
func (h handlers) record(r *http.Request) (lib.Record, error) {
	project, err := projectOf(r)
	if err != nil {
		return lib.Record{}, err
	}
	rec, err := h.cfg.Inbox.Get(r.Context(), chi.URLParam(r, "id"))
	switch {
	case errors.Is(err, ports.ErrNotFound):
		return lib.Record{}, httpx.NotFound("approval not found")
	case err != nil:
		return lib.Record{}, err
	case rec.ProjectID != project:
		return lib.Record{}, httpx.NotFound("approval not found")
	}
	return rec, nil
}

func projectOf(r *http.Request) (string, error) {
	project := auth.ProjectFrom(r.Context())
	if project == "" {
		return "", httpx.BadRequest("a project is required: use the X-Forge-Project header")
	}
	return project, nil
}

func logPublish(ctx context.Context, msg, key, id string, err error) {
	l := log.FromCtx(ctx)
	l.Error().Err(err).Str(key, id).Msg(msg)
}

// mapError turns what the engine returns for a refused request into the API
// error. what names the thing an unknown id would have been.
func mapError(err error, what string) error {
	switch {
	case errors.Is(err, ports.ErrNotFound):
		return httpx.NotFound(what + " not found")
	case errors.Is(err, lib.ErrReasonRequired):
		return &httpx.Error{Status: http.StatusUnprocessableEntity, Code: CodeReasonRequired, Message: "a reason is required"}
	case errors.Is(err, ports.ErrAlreadyDecided):
		return &httpx.Error{Status: http.StatusConflict, Code: CodeAlreadyDecided, Message: trimSentinel(err, ports.ErrAlreadyDecided)}
	case errors.Is(err, ports.ErrInvalidState):
		return httpx.Conflict(trimSentinel(err, ports.ErrInvalidState))
	case errors.Is(err, ports.ErrInvalid):
		return httpx.Unprocessable(trimSentinel(err, ports.ErrInvalid))
	default:
		return err
	}
}

// trimSentinel returns the message of err from the sentinel on, without the
// wrapping a handler of a kind put in front of it.
func trimSentinel(err, sentinel error) string {
	msg := err.Error()
	if i := strings.Index(msg, sentinel.Error()+": "); i >= 0 {
		return msg[i+len(sentinel.Error())+2:]
	}
	return msg
}

func write(w http.ResponseWriter, status int, v any) error {
	_ = httpx.WriteJSON(w, status, v)
	return nil
}
