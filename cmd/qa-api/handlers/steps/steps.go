// Package steps holds the /v1/steps routes of qa-api: the revisions of the
// English test steps of a ticket, human edits, per-step comments, an AI rework
// request, and accept and reject.
//
//	GET  /v1/steps?ticketRef=         every revision of a ticket
//	GET  /v1/steps/{id}               body, diff against the previous revision, comments
//	PUT  /v1/steps/{id}               a human edit; stores revision N+1
//	GET  /v1/steps/{id}/comments      comments of the revision
//	POST /v1/steps/{id}/comments      add a comment on a step or the whole set
//	POST /v1/steps/{id}/rework        start a steps_rework run from S06
//	POST /v1/steps/{id}/accept        approver accepts; publishes steps.accepted
//	POST /v1/steps/{id}/reject        approver rejects with a reason
//
// The handlers store and serve. Diffing and validating a set belong to the
// steps engine behind ports.Steps (pkg/lib/steps, W-014); the API only calls it.
// See docs/technical/api/test-steps-api.md.
package steps

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

// Route patterns, exactly as registered and as listed in auth.Routes.
const (
	ListPath     = "/v1/steps"
	SetPath      = "/v1/steps/{id}"
	CommentsPath = "/v1/steps/{id}/comments"
	ReworkPath   = "/v1/steps/{id}/rework"
	AcceptPath   = "/v1/steps/{id}/accept"
	RejectPath   = "/v1/steps/{id}/reject"
)

// Codes the steps routes add to the shared API error codes.
const (
	// CodeImmutable is the 409 of a change to an accepted revision.
	CodeImmutable = "immutable"
	// CodeLocked is the 409 of a rework while another run holds the ticket.
	CodeLocked = "locked"
	// CodeNotImplemented is the 501 of a route whose port is not wired.
	CodeNotImplemented = "not_implemented"
)

const (
	maxBodyBytes      = 1 << 20
	maxInstructionLen = 4000
	maxCommentLen     = 8000
	maxReasonLen      = 4000
	stepIDPrefix      = "st_"
)

// ReworkOptions is what a steps_rework run carries beyond its mode and stage.
// common.RunOptions has no field for them, so the starter that wires the run
// engine stores them with the run.
type ReworkOptions struct {
	Instruction       string      `json:"instruction"`
	Scope             ReworkScope `json:"scope"`
	PreviousStepSetID string      `json:"previousStepSetId"`
}

// ReworkScope narrows a rework to some acceptance criteria and steps.
type ReworkScope struct {
	ACIDs   []string `json:"acIds"`
	StepIDs []string `json:"stepIds"`
}

// ReworkStarter starts the run behind POST /v1/steps/{id}/rework. It returns
// ports.ErrLocked when a run holds the ticket and ports.ErrConflict when the
// idempotency key was used with another request.
type ReworkStarter interface {
	Start(ctx context.Context, projectID string, req common.RunRequest, opts ReworkOptions) (common.Run, error)
}

type runsStarter struct{ runs ports.Runs }

func (s runsStarter) Start(ctx context.Context, projectID string, req common.RunRequest, _ ReworkOptions) (common.Run, error) {
	return s.runs.Start(ctx, projectID, req)
}

// StartWithRuns adapts a ports.Runs that stores the rework options itself, or
// does not need them, to ReworkStarter.
func StartWithRuns(r ports.Runs) ReworkStarter { return runsStarter{runs: r} }

// TicketLookup says whether a ticket has no tracker issue behind it.
type TicketLookup interface {
	// Ticketless reports whether ticketRef is a pasted or file ticket, whose
	// writes are recorded as "would write" instead of sent to the tracker.
	Ticketless(ctx context.Context, projectID, ticketRef string) (bool, error)
}

// PhaseGate unlocks phase C of a ticket.
type PhaseGate interface {
	// UnlockPhaseC lets POST /v1/phases/run start phase C for the ticket. It is
	// idempotent.
	UnlockPhaseC(ctx context.Context, projectID, ticketRef string) error
}

// Config is what Mount needs. Store, Steps and Publisher are required; every
// other collaborator may be nil.
type Config struct {
	// Store persists revisions and comments.
	Store Store
	// Steps diffs and validates step sets.
	Steps ports.Steps
	// Publisher sends com.forgeqa.steps.revised and steps.accepted.
	Publisher bus.Publisher
	// Runs starts the rework run. Nil makes rework answer 501.
	Runs ReworkStarter
	// Config reads pipeline.planApproval and jira.stepsTarget. Nil means plan
	// approval is off and the default steps target.
	Config ports.ConfigReader
	// Tickets finds out whether a ticket is ticketless. Nil treats every ticket
	// as linked to the tracker.
	Tickets TicketLookup
	// Bundle receives the "would write" entry of a ticketless accept.
	Bundle ports.BundleWriter
	// Phases unlocks phase C on accept. Nil unlocks nothing.
	Phases PhaseGate
	// Now is the clock. Nil uses time.Now.
	Now func() time.Time
}

// Ready reports whether the required collaborators are set.
func (c Config) Ready() bool { return c.Store != nil && c.Steps != nil && c.Publisher != nil }

// API is the mounted steps API.
type API struct{ cfg Config }

// Mount registers the /v1/steps routes on r, which must sit inside the auth
// middleware group, and returns the API so the process can subscribe
// HandleStepsRevised to com.forgeqa.steps.revised. A Config that is not Ready
// mounts nothing and returns nil. A route and its role line in
// pkg/lib/auth/routes.go go together.
func Mount(r chi.Router, cfg Config) *API {
	if !cfg.Ready() {
		return nil
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	a := &API{cfg: cfg}
	r.Get(ListPath, httpx.Handle(a.list))
	r.Get(SetPath, httpx.Handle(a.get))
	r.Put(SetPath, httpx.Handle(a.put))
	r.Get(CommentsPath, httpx.Handle(a.listComments))
	r.Post(CommentsPath, httpx.Handle(a.addComment))
	r.Post(ReworkPath, httpx.Handle(a.rework))
	r.Post(AcceptPath, httpx.Handle(a.accept))
	r.Post(RejectPath, httpx.Handle(a.reject))
	return a
}

// HandleStepsRevised is the bus.Handler for com.forgeqa.steps.revised: when the
// AI wrote the revision, the comments on the ticket's older revisions are
// marked resolved by it. A human revision resolves nothing, and an event
// without projectId is skipped because the store acts inside one project.
func (a *API) HandleStepsRevised(ctx context.Context, evt bus.CloudEvent) error {
	var data struct {
		ProjectID string `json:"projectId"`
		TicketRef string `json:"ticketRef"`
		Revision  int    `json:"revision"`
		Source    string `json:"source"`
	}
	if err := evt.DecodeData(&data); err != nil {
		return err
	}
	if data.Source == string(common.StepSourceHuman) || data.ProjectID == "" || data.TicketRef == "" || data.Revision < 2 {
		return nil
	}
	_, err := a.cfg.Store.ResolveComments(ctx, data.ProjectID, data.TicketRef, data.Revision)
	return err
}

func projectOf(r *http.Request) (string, error) {
	project := auth.ProjectFrom(r.Context())
	if project == "" {
		return "", httpx.BadRequest("a project is required: use the X-Forge-Project header")
	}
	return project, nil
}

func actorOf(r *http.Request) (string, error) {
	claims, ok := auth.ClaimsFrom(r.Context())
	if !ok || claims.Subject == "" {
		return "", httpx.Unauthorized("authentication required")
	}
	return claims.Subject, nil
}

func (a *API) load(r *http.Request) (project string, rev Revision, err error) {
	project, err = projectOf(r)
	if err != nil {
		return "", Revision{}, err
	}
	rev, err = a.cfg.Store.Get(r.Context(), project, chi.URLParam(r, "id"))
	if err != nil {
		return "", Revision{}, storeErr(err)
	}
	return project, rev, nil
}

func errNotFound() error { return httpx.NotFound("step set not found") }

func storeErr(err error) error {
	switch {
	case errors.Is(err, ports.ErrNotFound):
		return errNotFound()
	case errors.Is(err, ports.ErrInvalidState):
		return httpx.Conflict(trimSentinel(err, ports.ErrInvalidState))
	case errors.Is(err, ports.ErrConflict):
		return httpx.Conflict(trimSentinel(err, ports.ErrConflict))
	default:
		return err
	}
}

func trimSentinel(err, sentinel error) string {
	return strings.TrimPrefix(err.Error(), sentinel.Error()+": ")
}

func immutable(msg string) error {
	return &httpx.Error{Status: http.StatusConflict, Code: CodeImmutable, Message: msg}
}

// notEditable is the 409 of a change to a revision that is not in review.
func notEditable(rev Revision, what string) error {
	switch rev.Set.Status {
	case common.StepSetStatusAccepted:
		return immutable(fmt.Sprintf("revision %d is accepted and cannot be %s; accepted steps are immutable, start a replan to write new ones", rev.Set.Revision, what))
	case common.StepSetStatusSuperseded:
		return httpx.Conflict(fmt.Sprintf("revision %d is superseded and cannot be %s; use the latest revision of %s", rev.Set.Revision, what, rev.Set.TicketRef))
	default:
		return httpx.Conflict(fmt.Sprintf("revision %d is %s and cannot be %s", rev.Set.Revision, rev.Set.Status, what))
	}
}

func (a *API) publish(ctx context.Context, typ string, data map[string]any) {
	if err := a.cfg.Publisher.Publish(ctx, bus.Event{Type: typ, Data: data}); err != nil {
		l := log.FromCtx(ctx)
		l.Error().Err(err).Str("module", "steps").Str("event_type", typ).Msg("steps_event_publish_failed")
	}
}

func write(w http.ResponseWriter, status int, v any) error {
	_ = httpx.WriteJSON(w, status, v)
	return nil
}

func (a *API) list(w http.ResponseWriter, r *http.Request) error {
	project, err := projectOf(r)
	if err != nil {
		return err
	}
	ticketRef := strings.TrimSpace(r.URL.Query().Get("ticketRef"))
	if ticketRef == "" {
		return httpx.BadRequest("ticketRef is required")
	}
	revs, err := a.cfg.Store.List(r.Context(), project, ticketRef)
	if err != nil {
		return err
	}
	items := make([]setItem, 0, len(revs))
	for _, rev := range revs {
		items = append(items, itemOf(rev))
	}
	return write(w, http.StatusOK, httpx.PageResponse(items, ""))
}

func (a *API) get(w http.ResponseWriter, r *http.Request) error {
	project, rev, err := a.load(r)
	if err != nil {
		return err
	}
	d, err := a.detail(r.Context(), project, rev)
	if err != nil {
		return err
	}
	return write(w, http.StatusOK, d)
}

// detail builds the body of one revision: the set, its diff against the
// previous revision and its comments.
func (a *API) detail(ctx context.Context, project string, rev Revision) (detail, error) {
	revs, err := a.cfg.Store.List(ctx, project, rev.Set.TicketRef)
	if err != nil {
		return detail{}, err
	}
	d := detail{setItem: itemOf(rev), Steps: rev.Set.Steps, Notes: rev.Set.Notes, Diff: diffBody{Changes: []common.StepChange{}}}
	if d.Steps == nil {
		d.Steps = []common.Step{}
	}
	var prev *Revision
	byID := map[string]Revision{}
	for i := range revs {
		byID[revs[i].Set.ID] = revs[i]
		if revs[i].Set.Revision == rev.Set.Revision-1 {
			prev = &revs[i]
		}
	}
	if prev != nil {
		diff, err := a.cfg.Steps.Diff(ctx, prev.Set, rev.Set)
		if err != nil {
			return detail{}, err
		}
		n, id := prev.Set.Revision, prev.Set.ID
		d.Diff = diffBody{PreviousRevision: &n, PreviousID: &id, Changes: diff.Changes}
		if d.Diff.Changes == nil {
			d.Diff.Changes = []common.StepChange{}
		}
	}
	all, err := a.cfg.Store.Comments(ctx, project, rev.Set.TicketRef)
	if err != nil {
		return detail{}, err
	}
	d.Comments = []commentBody{}
	for _, c := range all {
		owner, known := byID[c.StepSetID]
		carried := known && owner.Set.Revision < rev.Set.Revision && c.ResolvedByRevision == nil
		if c.StepSetID == rev.Set.ID || carried {
			d.Comments = append(d.Comments, commentOf(c))
		}
	}
	if rev.Set.Status == common.StepSetStatusRejected {
		d.RejectionReason = rejectionReason(all, rev.Set.ID)
	}
	return d, nil
}

func (a *API) listComments(w http.ResponseWriter, r *http.Request) error {
	project, rev, err := a.load(r)
	if err != nil {
		return err
	}
	d, err := a.detail(r.Context(), project, rev)
	if err != nil {
		return err
	}
	return write(w, http.StatusOK, httpx.PageResponse(d.Comments, ""))
}

type commentRequest struct {
	StepID *string `json:"stepId"`
	Body   string  `json:"body"`
}

func (a *API) addComment(w http.ResponseWriter, r *http.Request) error {
	project, rev, err := a.load(r)
	if err != nil {
		return err
	}
	author, err := actorOf(r)
	if err != nil {
		return err
	}
	var body commentRequest
	if err := httpx.DecodeJSON(r, &body, maxBodyBytes, httpx.Strict()); err != nil {
		return err
	}
	text := strings.TrimSpace(body.Body)
	switch {
	case text == "":
		return httpx.Unprocessable("body is required")
	case utf8.RuneCountInString(text) > maxCommentLen:
		return httpx.Unprocessable(fmt.Sprintf("body must be at most %d characters", maxCommentLen))
	}
	stepID := ""
	if body.StepID != nil {
		stepID = strings.TrimSpace(*body.StepID)
		if stepID != "" && !hasStep(rev.Set, stepID) {
			return httpx.Unprocessable("stepId " + stepID + " is not a step of this revision")
		}
	}
	c := Comment{ID: common.NewID(), StepSetID: rev.Set.ID, StepID: stepID, Author: author, Body: text, CreatedAt: a.cfg.Now().UTC()}
	if err := a.cfg.Store.AddComment(r.Context(), project, c); err != nil {
		return storeErr(err)
	}
	return write(w, http.StatusCreated, commentOf(c))
}

func hasStep(set common.TestStepSet, id string) bool {
	for _, s := range set.Steps {
		if s.ID == id {
			return true
		}
	}
	return false
}

type reworkRequest struct {
	Instruction string      `json:"instruction"`
	Scope       ReworkScope `json:"scope"`
}

type reworkResponse struct {
	RunID     string           `json:"runId"`
	Mode      common.RunMode   `json:"mode"`
	FromStage common.StageID   `json:"fromStage"`
	Status    common.RunStatus `json:"status"`
	Options   ReworkOptions    `json:"options"`
}

func (a *API) rework(w http.ResponseWriter, r *http.Request) error {
	project, rev, err := a.load(r)
	if err != nil {
		return err
	}
	if rev.Set.Status != common.StepSetStatusInReview {
		return notEditable(rev, "reworked")
	}
	if a.cfg.Runs == nil {
		return &httpx.Error{Status: http.StatusNotImplemented, Code: CodeNotImplemented, Message: "no run engine is wired to rework steps"}
	}
	var body reworkRequest
	if err := httpx.DecodeJSON(r, &body, maxBodyBytes, httpx.Strict()); err != nil {
		return err
	}
	instruction := strings.TrimSpace(body.Instruction)
	switch {
	case instruction == "":
		return httpx.Unprocessable("instruction is required")
	case utf8.RuneCountInString(instruction) > maxInstructionLen:
		return httpx.Unprocessable(fmt.Sprintf("instruction must be at most %d characters", maxInstructionLen))
	}
	scope := ReworkScope{ACIDs: nonNil(body.Scope.ACIDs), StepIDs: nonNil(body.Scope.StepIDs)}
	if err := checkScope(rev.Set, scope); err != nil {
		return err
	}
	opts := ReworkOptions{Instruction: instruction, Scope: scope, PreviousStepSetID: rev.Set.ID}
	run, err := a.cfg.Runs.Start(r.Context(), project, common.RunRequest{
		TicketRef: rev.Set.TicketRef, Trigger: common.TriggerManual, Mode: common.RunModeStepsRework, FromStage: common.StageS06,
		Caller: common.CallerServer, IdempotencyKey: strings.TrimSpace(r.Header.Get(auth.HeaderIdempotencyKey)),
	}, opts)
	switch {
	case errors.Is(err, ports.ErrLocked):
		return &httpx.Error{Status: http.StatusConflict, Code: CodeLocked, Message: "another run holds " + rev.Set.TicketRef + "; rework it when that run ends"}
	case errors.Is(err, ports.ErrConflict):
		return &httpx.Error{Status: http.StatusConflict, Code: httpx.CodeIdempotencyConflict, Message: "this Idempotency-Key was used with a different request"}
	case err != nil:
		return err
	}
	return write(w, http.StatusAccepted, reworkResponse{RunID: run.ID, Mode: common.RunModeStepsRework, FromStage: common.StageS06, Status: run.Status, Options: opts})
}

func nonNil(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

// checkScope refuses a scope that names a criterion or step the revision does
// not have, so a typo does not start a run that reworks nothing.
func checkScope(set common.TestStepSet, scope ReworkScope) error {
	acs := map[string]bool{}
	for _, s := range set.Steps {
		acs[s.ACID] = true
	}
	for _, id := range scope.ACIDs {
		if !acs[id] {
			return httpx.Unprocessable("scope.acIds names " + id + ", which no step of this revision proves")
		}
	}
	for _, id := range scope.StepIDs {
		if !hasStep(set, id) {
			return httpx.Unprocessable("scope.stepIds names " + id + ", which is not a step of this revision")
		}
	}
	return nil
}
