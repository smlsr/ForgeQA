// Package runs holds the HTTP handlers of the runs API:
//
//	POST /v1/runs                  start a run (202)
//	POST /v1/phases/run            start phase A, B or C of a ticket (202)
//	GET  /v1/runs                  list, filter, paginate
//	GET  /v1/runs/{id}             one run with cases, stages and verdict summary
//	GET  /v1/runs/{id}/stages      stage results with redacted outputs
//	GET  /v1/runs/{id}/events      Server-Sent Events: stage results, then live
//	POST /v1/runs/{id}/cancel      cancel an active run
//	POST /v1/runs/{id}/resume      continue an awaiting run
//
// The handlers are a thin layer over pkg/lib/runs. They never read a project or
// tenant from a body, and a run the caller may not see is the same 404 "run not
// found" whether it exists in another project or not at all.
package runs

import (
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	lib "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/runs"
)

// Route patterns, exactly as registered and as listed in auth.Routes.
const (
	StartPath  = "/v1/runs"
	PhasePath  = "/v1/phases/run"
	ListPath   = "/v1/runs"
	RunPath    = "/v1/runs/{id}"
	StagesPath = "/v1/runs/{id}/stages"
	EventsPath = "/v1/runs/{id}/events"
	CancelPath = "/v1/runs/{id}/cancel"
	ResumePath = "/v1/runs/{id}/resume"

	maxBodyBytes     = 64 << 10
	defaultHeartbeat = 15 * time.Second
)

// Error codes of the runs API beyond those of httpx.
const (
	CodeLocked              = "locked"
	CodeProjectRequired     = "project_required"
	CodeTicketNotFound      = "ticket_not_found"
	CodeProjectArchived     = "project_archived"
	CodeStepsNotAccepted    = "steps_not_accepted"
	CodeNotAwaiting         = "not_awaiting"
	CodeNotCancellable      = "not_cancellable"
	CodeIdempotencyConflict = httpx.CodeIdempotencyConflict
)

// Config is what Mount needs.
type Config struct {
	// Service starts, reads, cancels and resumes runs.
	Service *lib.Service
	// Hub feeds the event streams with live bus events.
	Hub *lib.Hub
	// Heartbeat is the interval of the SSE keep-alive comment; zero is 15 s.
	Heartbeat time.Duration
}

// Ready reports whether the routes can be mounted.
func (c Config) Ready() bool { return c.Service != nil && c.Hub != nil }

// Mount registers the runs routes on r, which must sit inside the auth
// middleware group. A Config without a Service and a Hub mounts nothing.
func Mount(r chi.Router, cfg Config) {
	if !cfg.Ready() {
		return
	}
	if cfg.Heartbeat <= 0 {
		cfg.Heartbeat = defaultHeartbeat
	}
	h := handlers{cfg}
	r.Post(StartPath, httpx.Handle(h.start))
	r.Post(PhasePath, httpx.Handle(h.phase))
	r.Get(ListPath, httpx.Handle(h.list))
	r.Get(RunPath, httpx.Handle(h.get))
	r.Get(StagesPath, httpx.Handle(h.stages))
	r.Get(EventsPath, httpx.Handle(h.events))
	r.Post(CancelPath, httpx.Handle(h.cancel))
	r.Post(ResumePath, httpx.Handle(h.resume))
}

type handlers struct{ cfg Config }

type optionsBody struct {
	DryRun          bool     `json:"dryRun"`
	Stages          []string `json:"stages"`
	PlanApproval    bool     `json:"planApproval"`
	BudgetUsdMicros int64    `json:"budgetUsdMicros"`
}

type startBody struct {
	TicketRef string         `json:"ticketRef"`
	Trigger   string         `json:"trigger"`
	Mode      string         `json:"mode"`
	FromStage string         `json:"fromStage"`
	Ref       *common.RunRef `json:"ref"`
	Options   *optionsBody   `json:"options"`
}

type phaseBody struct {
	TicketRef string         `json:"ticketRef"`
	Phase     string         `json:"phase"`
	Ref       *common.RunRef `json:"ref"`
	Options   *optionsBody   `json:"options"`
}

type resumeBody struct {
	FromStage string `json:"fromStage"`
}

func (o *optionsBody) toOptions() common.RunOptions {
	if o == nil {
		return common.RunOptions{}
	}
	stages := make([]common.StageID, 0, len(o.Stages))
	for _, s := range o.Stages {
		stages = append(stages, common.StageID(s))
	}
	if len(stages) == 0 {
		stages = nil
	}
	return common.RunOptions{DryRun: o.DryRun, Stages: stages, PlanApproval: o.PlanApproval, BudgetUsdMicros: o.BudgetUsdMicros}
}

func (h handlers) start(w http.ResponseWriter, r *http.Request) error {
	claims, project, err := caller(r)
	if err != nil {
		return err
	}
	var body startBody
	if err := httpx.DecodeJSON(r, &body, maxBodyBytes, httpx.Strict()); err != nil {
		return err
	}
	run, err := h.cfg.Service.Start(r.Context(), claims, project, common.RunRequest{
		TicketRef: body.TicketRef, Trigger: common.Trigger(body.Trigger), Mode: common.RunMode(body.Mode),
		FromStage: common.StageID(body.FromStage), Ref: body.Ref, Options: body.Options.toOptions(),
		IdempotencyKey: r.Header.Get(auth.HeaderIdempotencyKey),
	})
	return h.reply(w, http.StatusAccepted, run, err)
}

func (h handlers) phase(w http.ResponseWriter, r *http.Request) error {
	claims, project, err := caller(r)
	if err != nil {
		return err
	}
	var body phaseBody
	if err := httpx.DecodeJSON(r, &body, maxBodyBytes, httpx.Strict()); err != nil {
		return err
	}
	run, err := h.cfg.Service.StartPhase(r.Context(), claims, project, lib.PhaseRequest{
		TicketRef: body.TicketRef, Phase: common.Phase(body.Phase), Ref: body.Ref, Options: body.Options.toOptions(),
		IdempotencyKey: r.Header.Get(auth.HeaderIdempotencyKey),
	})
	return h.reply(w, http.StatusAccepted, run, err)
}

func (h handlers) list(w http.ResponseWriter, r *http.Request) error {
	sc, err := scope(r)
	if err != nil {
		return err
	}
	limit, cursor, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	q := r.URL.Query()
	f := lib.ListFilter{TicketRef: q.Get("ticketRef"), Limit: limit, Cursor: cursor}
	if v := q.Get("status"); v != "" {
		if f.Status, err = common.ParseRunStatus(v); err != nil {
			return httpx.BadRequest("status is not a run status")
		}
	}
	if v := q.Get("mode"); v != "" {
		if f.Mode, err = common.ParseRunMode(v); err != nil {
			return httpx.BadRequest("mode is not a run mode")
		}
	}
	if f.From, err = parseTime(q.Get("from"), "from"); err != nil {
		return err
	}
	if f.To, err = parseTime(q.Get("to"), "to"); err != nil {
		return err
	}
	runs, next, err := h.cfg.Service.List(r.Context(), sc, f)
	if err != nil {
		return mapErr(err)
	}
	return httpx.WriteJSON(w, http.StatusOK, httpx.PageResponse(runs, next))
}

func (h handlers) get(w http.ResponseWriter, r *http.Request) error {
	sc, err := scope(r)
	if err != nil {
		return err
	}
	d, err := h.cfg.Service.Get(r.Context(), sc, chi.URLParam(r, "id"))
	if err != nil {
		return mapErr(err)
	}
	return httpx.WriteJSON(w, http.StatusOK, d)
}

func (h handlers) stages(w http.ResponseWriter, r *http.Request) error {
	sc, err := scope(r)
	if err != nil {
		return err
	}
	items, err := h.cfg.Service.Stages(r.Context(), sc, chi.URLParam(r, "id"))
	if err != nil {
		return mapErr(err)
	}
	return httpx.WriteJSON(w, http.StatusOK, httpx.PageResponse(items, ""))
}

func (h handlers) cancel(w http.ResponseWriter, r *http.Request) error {
	sc, err := scope(r)
	if err != nil {
		return err
	}
	run, err := h.cfg.Service.Cancel(r.Context(), sc, chi.URLParam(r, "id"))
	return h.reply(w, http.StatusOK, run, err)
}

func (h handlers) resume(w http.ResponseWriter, r *http.Request) error {
	sc, err := scope(r)
	if err != nil {
		return err
	}
	var body resumeBody
	if r.ContentLength != 0 {
		if err := httpx.DecodeJSON(r, &body, maxBodyBytes, httpx.Strict()); err != nil {
			return err
		}
	}
	run, err := h.cfg.Service.Resume(r.Context(), sc, chi.URLParam(r, "id"), common.StageID(body.FromStage))
	return h.reply(w, http.StatusAccepted, run, err)
}

func (h handlers) reply(w http.ResponseWriter, status int, run common.Run, err error) error {
	if err != nil {
		return writeFailure(w, err)
	}
	if status == http.StatusAccepted || status == http.StatusOK {
		w.Header().Set("Location", "/v1/runs/"+run.ID)
	}
	return httpx.WriteJSON(w, status, run)
}

func caller(r *http.Request) (common.Claims, string, error) {
	claims, ok := auth.ClaimsFrom(r.Context())
	if !ok {
		return common.Claims{}, "", httpx.Unauthorized("authentication required")
	}
	project := auth.ProjectFrom(r.Context())
	if project == "" {
		return common.Claims{}, "", &httpx.Error{Status: http.StatusUnprocessableEntity, Code: CodeProjectRequired, Message: "a project is required: send the X-Forge-Project header"}
	}
	return claims, project, nil
}

func scope(r *http.Request) (lib.Scope, error) {
	claims, ok := auth.ClaimsFrom(r.Context())
	if !ok {
		return lib.Scope{}, httpx.Unauthorized("authentication required")
	}
	return lib.Scope{Claims: claims, ProjectID: auth.ProjectFrom(r.Context())}, nil
}

func parseTime(raw, name string) (*time.Time, error) {
	if raw == "" {
		return nil, nil
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return nil, httpx.BadRequest(name + " must be an RFC 3339 time")
	}
	return &t, nil
}

// lockedBody is the 409 body of a held lock.
type lockedBody struct {
	Code      string    `json:"code"`
	Message   string    `json:"message"`
	Holder    string    `json:"holder"`
	ExpiresAt time.Time `json:"expiresAt"`
}

// writeFailure writes the answer for a service error. A held lock carries the
// holder and expiry, which httpx.Error cannot; everything else is an *httpx.Error.
func writeFailure(w http.ResponseWriter, err error) error {
	var locked *lib.LockedError
	if errors.As(err, &locked) {
		return httpx.WriteJSON(w, http.StatusConflict, lockedBody{
			Code: CodeLocked, Message: "the ticket is locked by another run", Holder: locked.Holder, ExpiresAt: locked.ExpiresAt,
		})
	}
	return mapErr(err)
}

func mapErr(err error) error {
	var invalid *lib.InvalidError
	switch {
	case errors.As(err, &invalid):
		return httpx.Unprocessable(invalid.Message)
	case errors.Is(err, lib.ErrNotFound):
		return httpx.NotFound("run not found")
	case errors.Is(err, lib.ErrProjectRequired):
		return &httpx.Error{Status: http.StatusUnprocessableEntity, Code: CodeProjectRequired, Message: "a project is required: send the X-Forge-Project header"}
	case errors.Is(err, lib.ErrTicketNotFound):
		return &httpx.Error{Status: http.StatusUnprocessableEntity, Code: CodeTicketNotFound, Message: "the ticket does not exist in this project"}
	case errors.Is(err, lib.ErrProjectArchived):
		return &httpx.Error{Status: http.StatusUnprocessableEntity, Code: CodeProjectArchived, Message: "the project is archived and takes no new runs"}
	case errors.Is(err, lib.ErrStepsNotAccepted):
		return &httpx.Error{Status: http.StatusConflict, Code: CodeStepsNotAccepted, Message: "phase C needs accepted test steps and the latest step set is not accepted"}
	case errors.Is(err, lib.ErrNotAwaiting):
		return &httpx.Error{Status: http.StatusConflict, Code: CodeNotAwaiting, Message: "the run is not awaiting"}
	case errors.Is(err, lib.ErrNotCancellable):
		return &httpx.Error{Status: http.StatusConflict, Code: CodeNotCancellable, Message: "the run has already finished"}
	case errors.Is(err, lib.ErrIdempotencyConflict):
		return &httpx.Error{Status: http.StatusConflict, Code: CodeIdempotencyConflict, Message: "this Idempotency-Key was used with a different request"}
	case errors.Is(err, lib.ErrBadCursor):
		return httpx.BadRequest("cursor is not valid")
	}
	return err
}
