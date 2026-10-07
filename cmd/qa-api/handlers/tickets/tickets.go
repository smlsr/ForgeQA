// Package tickets serves the tickets API of qa-api: one parser for every
// ticket source (pkg/lib/tickets), the workbench read and edit routes, the
// gate, and the link to a Jira issue.
//
//	POST /v1/tickets                     create a local ticket (pasted, api, file or jira input)
//	GET  /v1/tickets                     list, filtered by gateStatus and source
//	GET  /v1/tickets/{ref}               payload, raw text, gate summary, latest steps, runs
//	PUT  /v1/tickets/{ref}               edit; strict=true refuses a ticket that fails the structural gate
//	GET  /v1/tickets/{ref}/gate          latest completeness report and AC assessment
//	POST /v1/tickets/{ref}/link-jira     link to a Jira key or create the issue, optionally replay outputs
//
// Tenant and project come from the verified token and the project middleware,
// never from a body. A ticket of another project is a 404.
package tickets

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	libtickets "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/tickets"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/jsonschema"
)

// Route patterns, as registered and as listed in pkg/lib/auth/routes.go.
const (
	TicketsPath  = "/v1/tickets"
	TicketPath   = "/v1/tickets/{ref}"
	GatePath     = "/v1/tickets/{ref}/gate"
	LinkJiraPath = "/v1/tickets/{ref}/link-jira"
)

// Error codes of this API besides the httpx ones.
const (
	CodeUnparsable   = "unparsable"
	CodeInvalid      = "invalid_ticket"
	CodeGateFailed   = "gate_failed"
	CodeUnavailable  = "store_unavailable"
	CodeNoTracker    = "tracker_not_connected"
	CodeTrackerError = "tracker_error"
	CodeKeyInUse     = "key_in_use"
	CodeAlreadyLink  = "already_linked"
	CodeJiraNotFound = "jira_issue_not_found"
)

const (
	maxBodyBytes = 1 << 20
	maxRepos     = 20
)

var jiraKeyPattern = regexp.MustCompile(`^[A-Z][A-Z0-9_]+-[0-9]+$`)

// TrackerFunc returns the tracker of a project, or ports.ErrNotConnected-like
// errors (any error wrapping ports.ErrNotFound) when the project has no tracker connector.
type TrackerFunc func(ctx context.Context, claims common.Claims, projectID string) (ports.Tracker, error)

// Config is what Mount needs.
type Config struct {
	// Store persists tickets. Nil answers every route with 503 store_unavailable.
	Store Store
	// Tracker returns the project's tracker for link-jira. Nil answers link-jira with 409 tracker_not_connected.
	Tracker TrackerFunc
	// Claims returns the caller's claims from the context.
	Claims func(ctx context.Context) (common.Claims, bool)
	// Project returns the project the project middleware verified; nil means auth.ProjectFrom.
	Project func(ctx context.Context) string
	// Options holds the project's template rules and Jira custom field map.
	Options libtickets.Options
	// Now is the clock for audit payloads; nil means time.Now.
	Now func() time.Time
}

// Mount registers the tickets routes on r, which must sit inside the auth
// middleware group.
func Mount(r chi.Router, cfg Config) {
	if cfg.Project == nil {
		cfg.Project = auth.ProjectFrom
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	h := &handlers{cfg: cfg, tpl: cfg.Options.Template}
	if h.tpl.WhyMaxWords == 0 && h.tpl.MinACs == 0 {
		h.tpl = libtickets.DefaultTemplate()
	}
	r.Post(TicketsPath, h.create)
	r.Get(TicketsPath, h.list)
	r.Get(TicketPath, h.get)
	r.Put(TicketPath, h.put)
	r.Get(GatePath, h.gate)
	r.Post(LinkJiraPath, h.linkJira)
}

type handlers struct {
	cfg Config
	tpl libtickets.Template
}

func fail(w http.ResponseWriter, err *httpx.Error) {
	httpx.WriteError(w, err.Status, err.Code, err.Message)
}

func failCode(w http.ResponseWriter, status int, code, msg string) {
	httpx.WriteError(w, status, code, msg)
}

// scope returns the caller's claims and project, or writes the refusal.
func (h *handlers) scope(w http.ResponseWriter, r *http.Request) (common.Claims, string, bool) {
	if h.cfg.Store == nil {
		failCode(w, http.StatusServiceUnavailable, CodeUnavailable, "the ticket store is not configured")
		return common.Claims{}, "", false
	}
	claims, ok := h.cfg.Claims(r.Context())
	if !ok {
		fail(w, httpx.Unauthorized("authentication required"))
		return claims, "", false
	}
	project := h.cfg.Project(r.Context())
	if project == "" {
		fail(w, httpx.BadRequest("a project is required: send X-Forge-Project"))
		return claims, "", false
	}
	return claims, project, true
}

// storeError maps a Store error to a response; it reports whether it wrote one.
func storeError(w http.ResponseWriter, r *http.Request, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, ErrNotFound):
		fail(w, httpx.NotFound("ticket not found"))
	case errors.Is(err, ErrExists):
		fail(w, httpx.Conflict("a ticket with this ref already exists in the project"))
	case errors.Is(err, ErrStale):
		fail(w, httpx.Conflict("the ticket changed since you read it; reload and try again"))
	default:
		httpx.WriteErr(w, r, err)
	}
	return true
}

// TicketView is the wire form of a stored ticket.
type TicketView struct {
	Ref        string               `json:"ref"`
	Source     common.TicketSource  `json:"source"`
	JiraKey    *string              `json:"jiraKey"`
	GateStatus string               `json:"gateStatus"`
	UpdatedAt  time.Time            `json:"updatedAt"`
	Payload    common.Ticket        `json:"payload"`
	Warnings   []libtickets.Warning `json:"warnings,omitempty"`
}

// ListItem is one row of the ticket list.
type ListItem struct {
	Ref        string              `json:"ref"`
	Source     common.TicketSource `json:"source"`
	JiraKey    *string             `json:"jiraKey"`
	Summary    string              `json:"summary"`
	IssueType  common.IssueType    `json:"issueType"`
	GateStatus string              `json:"gateStatus"`
	UpdatedAt  time.Time           `json:"updatedAt"`
}

// GateSummary is the gate part of the ticket detail and of GET .../gate.
type GateSummary struct {
	// Status is the stored gate status: pass, fail or unknown.
	Status string `json:"status"`
	// Structural is the structural gate evaluated on the current payload.
	Structural common.CompletenessReport `json:"structural"`
	// RunID is the run the S01/S02 outputs below come from, "" before any run.
	RunID string `json:"runId,omitempty"`
	// Completeness is the latest S01 output, null before S01 ran.
	Completeness *common.CompletenessReport `json:"completeness"`
	// Assessment is the latest S02 output, null before S02 ran.
	Assessment *common.AcAssessment `json:"assessment"`
}

// DetailView is GET /v1/tickets/{ref}.
type DetailView struct {
	TicketView
	Raw   string         `json:"raw"`
	Gate  GateSummary    `json:"gate"`
	Steps *StepsRevision `json:"steps"`
	Runs  []RunSummary   `json:"runs"`
}

func view(rec Record) TicketView {
	v := TicketView{Ref: rec.Ref, Source: rec.Source, GateStatus: rec.GateStatus, UpdatedAt: rec.UpdatedAt, Payload: rec.Ticket}
	if rec.JiraKey != "" {
		k := rec.JiraKey
		v.JiraKey = &k
	}
	return v
}

func etag(t time.Time) string { return `"` + t.UTC().Format(time.RFC3339Nano) + `"` }

func (h *handlers) summary(rec Record, act Activity) GateSummary {
	return GateSummary{
		Status: rec.GateStatus, Structural: libtickets.Structural(rec.Ticket, h.tpl),
		RunID: act.GateRunID, Completeness: act.Completeness, Assessment: act.Assessment,
	}
}

func gateStatus(rep common.CompletenessReport) string {
	if rep.Passed {
		return GatePass
	}
	return GateFail
}

type fileInput struct {
	Name    string `json:"name"`
	Content string `json:"content"`
}

type createRequest struct {
	Source   common.TicketSource `json:"source"`
	Markdown *string             `json:"markdown"`
	JSON     json.RawMessage     `json:"json"`
	File     *fileInput          `json:"file"`
	JiraKey  string              `json:"jiraKey"`
	Repos    []string            `json:"repos"`
}

// input returns the raw ticket text the request carries; exactly one of
// markdown, json or file must be present.
func (c createRequest) input() ([]byte, *httpx.Error) {
	n := 0
	var raw []byte
	if c.Markdown != nil {
		n++
		raw = []byte(*c.Markdown)
	}
	if len(c.JSON) > 0 && string(c.JSON) != "null" {
		n++
		raw = []byte(c.JSON)
	}
	if c.File != nil {
		n++
		raw = []byte(c.File.Content)
	}
	if n != 1 {
		return nil, httpx.BadRequest("send exactly one of markdown, json or file")
	}
	return raw, nil
}

func (h *handlers) create(w http.ResponseWriter, r *http.Request) {
	claims, project, ok := h.scope(w, r)
	if !ok {
		return
	}
	var req createRequest
	if err := httpx.DecodeJSON(r, &req, maxBodyBytes, httpx.Strict()); err != nil {
		fail(w, err.(*httpx.Error))
		return
	}
	switch req.Source {
	case common.TicketSourcePasted, common.TicketSourceApi, common.TicketSourceFile, common.TicketSourceJira:
	default:
		fail(w, httpx.BadRequest("source must be one of pasted, api, file or jira"))
		return
	}
	if req.JiraKey != "" && !jiraKeyPattern.MatchString(req.JiraKey) {
		fail(w, httpx.BadRequest("jiraKey is not a Jira issue key such as FQA-12"))
		return
	}
	if len(req.Repos) > maxRepos {
		fail(w, httpx.BadRequest("too many repos"))
		return
	}
	raw, herr := req.input()
	if herr != nil {
		fail(w, herr)
		return
	}
	ticket, warns, err := libtickets.ParseWith(h.cfg.Options, req.Source, raw)
	if err != nil {
		failCode(w, http.StatusUnprocessableEntity, CodeUnparsable, err.Error())
		return
	}
	key := req.JiraKey
	if key == "" {
		key = ticket.Key
	}
	if key != "" && !jiraKeyPattern.MatchString(key) {
		failCode(w, http.StatusUnprocessableEntity, CodeUnparsable, "the ticket key is not a Jira issue key")
		return
	}
	ticket.Key = key
	if len(req.Repos) > 0 && ticket.ForgeRepo == nil {
		repo := req.Repos[0]
		ticket.ForgeRepo = &repo
	}
	if len(req.Repos) > 1 {
		warns = append(warns, libtickets.Warning{Code: "repos_ignored", Message: "only the first repo is stored on the ticket"})
	}
	if err := validate(ticket); err != nil {
		failCode(w, http.StatusUnprocessableEntity, CodeInvalid, err.Error())
		return
	}
	rec, err := h.cfg.Store.Create(r.Context(), claims, project, Record{
		Ref: key, Source: req.Source, JiraKey: key, RawText: string(raw), Ticket: ticket,
		GateStatus: gateStatus(libtickets.Structural(ticket, h.tpl)),
	})
	if storeError(w, r, err) {
		return
	}
	v := view(rec)
	v.Warnings = warns
	w.Header().Set("Location", TicketsPath+"/"+rec.Ref)
	w.Header().Set("ETag", etag(rec.UpdatedAt))
	_ = httpx.WriteJSON(w, http.StatusCreated, v)
}

// validate checks the payload against schemas/ticket.json.
func validate(t common.Ticket) error {
	b, err := json.Marshal(t)
	if err != nil {
		return err
	}
	if err := jsonschema.Validate("ticket", b); err != nil {
		return fmt.Errorf("the ticket does not satisfy schemas/ticket.json: %w", err)
	}
	return nil
}

func (h *handlers) list(w http.ResponseWriter, r *http.Request) {
	claims, project, ok := h.scope(w, r)
	if !ok {
		return
	}
	limit, cursor, err := httpx.ParsePage(r)
	if err != nil {
		fail(w, err.(*httpx.Error))
		return
	}
	f := ListFilter{Limit: limit, Cursor: cursor, GateStatus: r.URL.Query().Get("gateStatus")}
	switch f.GateStatus {
	case "", GatePass, GateFail, GateUnknown:
	default:
		fail(w, httpx.BadRequest("gateStatus must be pass, fail or unknown"))
		return
	}
	if s := r.URL.Query().Get("source"); s != "" {
		src, perr := common.ParseTicketSource(s)
		if perr != nil {
			fail(w, httpx.BadRequest("source must be jira, pasted, api, file or pr"))
			return
		}
		f.Source = src
	}
	recs, next, err := h.cfg.Store.List(r.Context(), claims, project, f)
	if err != nil {
		httpx.WriteErr(w, r, err)
		return
	}
	items := make([]ListItem, 0, len(recs))
	for _, rec := range recs {
		it := ListItem{Ref: rec.Ref, Source: rec.Source, Summary: rec.Ticket.Summary, IssueType: rec.Ticket.IssueType, GateStatus: rec.GateStatus, UpdatedAt: rec.UpdatedAt}
		if rec.JiraKey != "" {
			k := rec.JiraKey
			it.JiraKey = &k
		}
		items = append(items, it)
	}
	_ = httpx.WriteJSON(w, http.StatusOK, httpx.PageResponse(items, next))
}

func (h *handlers) get(w http.ResponseWriter, r *http.Request) {
	claims, project, ok := h.scope(w, r)
	if !ok {
		return
	}
	rec, err := h.cfg.Store.Get(r.Context(), claims, project, chi.URLParam(r, "ref"))
	if storeError(w, r, err) {
		return
	}
	act, err := h.cfg.Store.Activity(r.Context(), claims, project, rec.Ref)
	if err != nil && !errors.Is(err, ErrNotFound) {
		httpx.WriteErr(w, r, err)
		return
	}
	runs := act.Runs
	if runs == nil {
		runs = []RunSummary{}
	}
	w.Header().Set("ETag", etag(rec.UpdatedAt))
	_ = httpx.WriteJSON(w, http.StatusOK, DetailView{
		TicketView: view(rec), Raw: rec.RawText, Gate: h.summary(rec, act), Steps: act.Steps, Runs: runs,
	})
}

func (h *handlers) gate(w http.ResponseWriter, r *http.Request) {
	claims, project, ok := h.scope(w, r)
	if !ok {
		return
	}
	rec, err := h.cfg.Store.Get(r.Context(), claims, project, chi.URLParam(r, "ref"))
	if storeError(w, r, err) {
		return
	}
	act, err := h.cfg.Store.Activity(r.Context(), claims, project, rec.Ref)
	if err != nil && !errors.Is(err, ErrNotFound) {
		httpx.WriteErr(w, r, err)
		return
	}
	_ = httpx.WriteJSON(w, http.StatusOK, struct {
		TicketRef string `json:"ticketRef"`
		GateSummary
	}{TicketRef: rec.Ref, GateSummary: h.summary(rec, act)})
}

// gateFailedBody is the 422 body of a strict PUT that fails the structural gate.
type gateFailedBody struct {
	Code    string                `json:"code"`
	Message string                `json:"message"`
	Missing []common.MissingField `json:"missing"`
}

// PutResponse is the 200 body of PUT /v1/tickets/{ref}.
type PutResponse struct {
	TicketView
	Gate common.CompletenessReport `json:"gate"`
}

func (h *handlers) put(w http.ResponseWriter, r *http.Request) {
	claims, project, ok := h.scope(w, r)
	if !ok {
		return
	}
	var expected time.Time
	if m := r.Header.Get("If-Match"); m != "" {
		t, err := time.Parse(time.RFC3339Nano, strings.Trim(strings.TrimPrefix(strings.TrimSpace(m), "W/"), `"`))
		if err != nil {
			fail(w, httpx.BadRequest("If-Match must be the ETag of a previous response"))
			return
		}
		expected = t
	}
	var body map[string]json.RawMessage
	if err := httpx.DecodeJSON(r, &body, maxBodyBytes); err != nil {
		fail(w, err.(*httpx.Error))
		return
	}
	strict := false
	if raw, has := body["strict"]; has {
		if err := json.Unmarshal(raw, &strict); err != nil {
			fail(w, httpx.BadRequest("strict must be true or false"))
			return
		}
		delete(body, "strict")
	}
	patch, _ := json.Marshal(body)

	rec, err := h.cfg.Store.Get(r.Context(), claims, project, chi.URLParam(r, "ref"))
	if storeError(w, r, err) {
		return
	}
	next, err := libtickets.Apply(rec.Ticket, patch)
	if err != nil {
		failCode(w, http.StatusUnprocessableEntity, CodeInvalid, err.Error())
		return
	}
	report := libtickets.Structural(next, h.tpl)
	if strict && !report.Passed {
		_ = httpx.WriteJSON(w, http.StatusUnprocessableEntity, gateFailedBody{
			Code: CodeGateFailed, Message: "the ticket does not pass the structural gate; nothing was saved", Missing: report.Missing,
		})
		return
	}
	if err := validate(next); err != nil {
		failCode(w, http.StatusUnprocessableEntity, CodeInvalid, err.Error())
		return
	}
	rec.Ticket, rec.RawText, rec.GateStatus = next, libtickets.Render(next), gateStatus(report)
	saved, err := h.cfg.Store.Update(r.Context(), claims, project, rec, expected)
	if storeError(w, r, err) {
		return
	}
	w.Header().Set("ETag", etag(saved.UpdatedAt))
	_ = httpx.WriteJSON(w, http.StatusOK, PutResponse{TicketView: view(saved), Gate: report})
}
