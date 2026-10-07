// Package clarifications holds the HTTP handlers of the clarification loop:
//
//	GET  /v1/clarifications               list, filter by status and ticketRef, paginate
//	GET  /v1/clarifications/{id}          one request with its questions and answers
//	POST /v1/clarifications/{id}/answers  answer one question; MEMORY gets it; the run resumes
//	POST /v1/clarifications/{id}/assume   close an open request as assumed, flagged as a risk
//
// The handlers are a thin layer over Service, which stands in for
// pkg/lib/clarify (W-015) and is the single place an answer is applied, so the
// Jira comment surface (C-007) and the CLI reach the same behaviour. The project
// always comes from X-Forge-Project, which the Project middleware verified; a
// clarification of another project is a 404, so an id never confirms that a
// request exists elsewhere.
package clarifications

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Route patterns, exactly as registered and as listed in auth.Routes.
const (
	ListPath   = "/v1/clarifications"
	DetailPath = "/v1/clarifications/{id}"
	AnswerPath = "/v1/clarifications/{id}/answers"
	AssumePath = "/v1/clarifications/{id}/assume"

	maxBodyBytes = 16 << 10
	maxAnswerLen = 8000
)

// Mount registers the clarification routes on r, which must sit inside the auth
// middleware group. A nil or incomplete Service mounts nothing.
func Mount(r chi.Router, svc *Service) {
	if !svc.Ready() {
		return
	}
	h := handlers{svc}
	r.Get(ListPath, httpx.Handle(h.list))
	r.Get(DetailPath, httpx.Handle(h.get))
	r.Post(AnswerPath, httpx.Handle(h.answer))
	r.Post(AssumePath, httpx.Handle(h.assume))
}

type handlers struct{ svc *Service }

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
	q := r.URL.Query()
	var status common.ClarificationStatus
	if raw := q.Get("status"); raw != "" {
		if status, err = common.ParseClarificationStatus(raw); err != nil {
			return httpx.BadRequest("status must be open, answered, assumed or expired")
		}
	}
	ticketRef := strings.TrimSpace(q.Get("ticketRef"))

	all, err := h.svc.Store.List(r.Context(), project)
	if err != nil {
		return err
	}
	matched := all[:0:0]
	for _, rec := range all {
		if (status == "" || rec.Status == status) && (ticketRef == "" || rec.TicketRef == ticketRef) {
			matched = append(matched, rec)
		}
	}
	page, next := window(matched, offset, limit)
	runs := runStatuses{svc: h.svc, seen: map[string]map[string]common.RunStatus{}}
	items := make([]Item, 0, len(page))
	for _, rec := range page {
		items = append(items, itemOf(rec, runs.of(r.Context(), rec)))
	}
	return write(w, http.StatusOK, httpx.PageResponse(items, next))
}

func (h handlers) get(w http.ResponseWriter, r *http.Request) error {
	rec, err := h.load(r)
	if err != nil {
		return err
	}
	status, _ := h.svc.runStatus(r.Context(), rec)
	return write(w, http.StatusOK, itemOf(rec, status))
}

// answerRequest is the body of POST /v1/clarifications/{id}/answers.
type answerRequest struct {
	N    int    `json:"n"`
	Text string `json:"text"`
}

// AnswerResponse is the clarification after an answer or an assumption.
type AnswerResponse struct {
	Item
	// Resumed is true when this call moved the parked run on.
	Resumed bool `json:"resumed"`
}

func (h handlers) answer(w http.ResponseWriter, r *http.Request) error {
	project, err := projectOf(r)
	if err != nil {
		return err
	}
	actor, err := actorOf(r)
	if err != nil {
		return err
	}
	var body answerRequest
	if err := httpx.DecodeJSON(r, &body, maxBodyBytes, httpx.Strict()); err != nil {
		return err
	}
	if body.N < 1 {
		return httpx.Unprocessable("n must be a question number of 1 or more")
	}
	if len(body.Text) > maxAnswerLen {
		return httpx.Unprocessable("text is too long")
	}
	res, err := h.svc.Answer(r.Context(), project, chi.URLParam(r, "id"), body.N, body.Text, actor)
	if err != nil {
		return decisionError(err)
	}
	return h.respond(w, r, res)
}

// assumeRequest is the body of POST /v1/clarifications/{id}/assume.
type assumeRequest struct {
	Assumptions []string `json:"assumptions"`
}

func (h handlers) assume(w http.ResponseWriter, r *http.Request) error {
	project, err := projectOf(r)
	if err != nil {
		return err
	}
	actor, err := actorOf(r)
	if err != nil {
		return err
	}
	var body assumeRequest
	if r.ContentLength != 0 {
		if err := httpx.DecodeJSON(r, &body, maxBodyBytes, httpx.Strict()); err != nil {
			return err
		}
	}
	res, err := h.svc.Assume(r.Context(), project, chi.URLParam(r, "id"), actor, body.Assumptions)
	if err != nil {
		return decisionError(err)
	}
	return h.respond(w, r, res)
}

func (h handlers) respond(w http.ResponseWriter, r *http.Request, res Result) error {
	status, _ := h.svc.runStatus(r.Context(), res.Record)
	return write(w, http.StatusOK, AnswerResponse{Item: itemOf(res.Record, status), Resumed: res.Resumed})
}

// load reads the clarification named by the path and answers 404 when it does
// not exist or belongs to another project.
func (h handlers) load(r *http.Request) (Record, error) {
	project, err := projectOf(r)
	if err != nil {
		return Record{}, err
	}
	rec, err := h.svc.Store.Get(r.Context(), chi.URLParam(r, "id"))
	switch {
	case errors.Is(err, ports.ErrNotFound):
		return Record{}, errNotFound()
	case err != nil:
		return Record{}, err
	case rec.ProjectID != project:
		return Record{}, errNotFound()
	}
	return rec, nil
}

// runStatuses looks up run statuses once per ticket for a page of results.
type runStatuses struct {
	svc  *Service
	seen map[string]map[string]common.RunStatus
}

func (rs runStatuses) of(ctx context.Context, rec Record) common.RunStatus {
	key := rec.ProjectID + "/" + rec.TicketRef
	byRun, ok := rs.seen[key]
	if !ok {
		byRun = map[string]common.RunStatus{}
		if runs, err := rs.svc.Runs.History(ctx, rec.ProjectID, rec.TicketRef); err == nil {
			for _, run := range runs {
				byRun[run.ID] = run.Status
			}
		}
		rs.seen[key] = byRun
	}
	return byRun[rec.RunID]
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

func errNotFound() error { return httpx.NotFound("clarification not found") }

// decisionError maps what the service returns for a refused answer.
func decisionError(err error) error {
	switch {
	case errors.Is(err, ports.ErrNotFound):
		return errNotFound()
	case errors.Is(err, ErrUnknownQuestion):
		return unknownQuestion("the clarification has no such question")
	case errors.Is(err, ErrNotOpen):
		return httpx.Conflict("the clarification is not open")
	case errors.Is(err, ErrAlreadyAnswered):
		return httpx.Conflict("that question is already answered")
	case errors.Is(err, ErrEmpty):
		return httpx.Unprocessable("text is required")
	default:
		return err
	}
}

func write(w http.ResponseWriter, status int, v any) error {
	_ = httpx.WriteJSON(w, status, v)
	return nil
}
