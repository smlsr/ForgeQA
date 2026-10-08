// Package tickets holds the /v1/tickets routes of qa-api: create a local ticket
// from pasted markdown, JSON, a Jira issue or a file; list and read tickets;
// edit them from the workbench; read the gate of a ticket; and link a local
// ticket to a Jira issue.
//
// Every source goes through the one parser of pkg/lib/tickets, so the gate
// judges a Jira ticket and a pasted ticket the same way.
package tickets

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/rs/zerolog"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/tickets"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/jsonschema"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

// Paths of the routes.
const (
	CollectionPath = "/v1/tickets"
	ItemPath       = "/v1/tickets/{ref}"
	GatePath       = "/v1/tickets/{ref}/gate"
	LinkJiraPath   = "/v1/tickets/{ref}/link-jira"
)

const (
	maxBodyBytes = 2 << 20

	// CodeGateFailed is the code of a strict PUT the structural gate refused.
	CodeGateFailed = "gate_failed"
	// CodeTrackerNotConnected is the code of a link request in a project
	// without a tracker connector.
	CodeTrackerNotConnected = "tracker_not_connected"
	// CodeTrackerUnavailable is the code of a tracker call that failed.
	CodeTrackerUnavailable = "tracker_unavailable"
	// ActionLinkJira is the qa_audit action of a link.
	ActionLinkJira = "ticket.link_jira"

	// MarkerGate and MarkerSteps tag the comments write-back upserts.
	MarkerGate  = "forgeqa:gate"
	MarkerSteps = "forgeqa:steps"
)

var jiraKeyRe = regexp.MustCompile(`^[A-Z][A-Z0-9_]*-[0-9]+$`)

// Config is what Mount needs.
type Config struct {
	// Store keeps the tickets. Without one the routes are not mounted.
	Store tickets.Store
	// Claims returns the caller's claims, for the audit row.
	Claims func(ctx context.Context) (common.Claims, bool)
	// Tracker returns the tracker connector of a project, or an error wrapping
	// ports.ErrNotFound when the project has none. Nil means no project has one.
	Tracker func(ctx context.Context, projectID string) (ports.Tracker, error)
	// Auditor records the link in qa_audit. Nil records nothing.
	Auditor auth.Auditor
	// Template returns the project's parse options and gate rules (config kind
	// template). Nil means template v3 defaults.
	Template func(ctx context.Context, projectID string) (tickets.Options, tickets.GateOptions)
}

type api struct{ Config }

// Mount registers the tickets routes on r, which must sit inside the auth
// middleware group.
func Mount(r chi.Router, cfg Config) {
	if cfg.Store == nil {
		return
	}
	a := api{cfg}
	r.Post(CollectionPath, httpx.Handle(a.create))
	r.Get(CollectionPath, httpx.Handle(a.list))
	r.Get(ItemPath, httpx.Handle(a.get))
	r.Put(ItemPath, httpx.Handle(a.put))
	r.Get(GatePath, httpx.Handle(a.gate))
	r.Post(LinkJiraPath, httpx.Handle(a.linkJira))
}

func (a api) template(ctx context.Context, projectID string) (tickets.Options, tickets.GateOptions) {
	if a.Template == nil {
		return tickets.Options{}, tickets.GateOptions{}
	}
	return a.Template(ctx, projectID)
}

func projectOf(r *http.Request) (string, error) {
	id := auth.ProjectFrom(r.Context())
	if id == "" {
		return "", httpx.BadRequest("a project is required: send X-Forge-Project")
	}
	return id, nil
}

// fail maps a store, parser or tracker error to an API error.
func fail(err error) error {
	var he *httpx.Error
	switch {
	case errors.As(err, &he):
		return he
	case errors.Is(err, ports.ErrNotFound):
		return httpx.NotFound("ticket not found")
	case errors.Is(err, ports.ErrConflict):
		return httpx.Conflict(trimSentinel(err, ports.ErrConflict))
	case errors.Is(err, ports.ErrInvalid):
		return httpx.Unprocessable(trimSentinel(err, ports.ErrInvalid))
	}
	return err
}

// trimSentinel returns the message of err without the sentinel's own text.
func trimSentinel(err, sentinel error) string {
	return strings.Replace(err.Error(), sentinel.Error()+": ", "", 1)
}

// validatePayload checks the ticket against schemas/ticket.json.
func validatePayload(t common.Ticket) error {
	b, err := json.Marshal(t)
	if err != nil {
		return httpx.Internal("ticket could not be encoded")
	}
	if err := jsonschema.Validate("ticket", b); err != nil {
		var ve *jsonschema.ValidationError
		if errors.As(err, &ve) {
			return httpx.Unprocessable("ticket does not match schemas/ticket.json: " + ve.Error())
		}
		return httpx.Internal("ticket could not be validated")
	}
	return nil
}

// summaryView is one row of a list.
type summaryView struct {
	Ref        string              `json:"ref"`
	Source     common.TicketSource `json:"source"`
	JiraKey    string              `json:"jiraKey,omitempty"`
	Summary    string              `json:"summary"`
	GateStatus string              `json:"gateStatus"`
	UpdatedAt  time.Time           `json:"updatedAt"`
}

// gateSummary is the short gate result shown with a ticket.
type gateSummary struct {
	Status  string  `json:"status"`
	Passed  bool    `json:"passed"`
	Score   float64 `json:"score"`
	Missing int     `json:"missing"`
}

type detailView struct {
	Ref        string              `json:"ref"`
	Source     common.TicketSource `json:"source"`
	JiraKey    string              `json:"jiraKey,omitempty"`
	Payload    common.Ticket       `json:"payload"`
	Raw        string              `json:"raw"`
	GateStatus string              `json:"gateStatus"`
	Gate       gateSummary         `json:"gate"`
	Steps      *tickets.StepsInfo  `json:"stepsRevision"`
	Runs       []tickets.RunInfo   `json:"runs"`
	Warnings   []tickets.Warning   `json:"warnings,omitempty"`
	UpdatedAt  time.Time           `json:"updatedAt"`
}

func (a api) gateOptions(ctx context.Context, projectID string) tickets.GateOptions {
	_, g := a.template(ctx, projectID)
	return g
}

func (a api) view(ctx context.Context, projectID string, rec tickets.Record, withLinks bool) (detailView, error) {
	report := tickets.Structural(rec.Payload, a.gateOptions(ctx, projectID))
	status := rec.GateStatus
	if status == "" {
		status = tickets.GateUnknown
	}
	v := detailView{
		Ref: rec.Ref, Source: rec.Source, JiraKey: rec.JiraKey, Payload: rec.Payload, Raw: rec.RawText,
		GateStatus: status,
		Gate:       gateSummary{Status: status, Passed: report.Passed, Score: report.Score, Missing: len(report.Missing)},
		Runs:       []tickets.RunInfo{}, UpdatedAt: rec.UpdatedAt,
	}
	if !withLinks {
		return v, nil
	}
	steps, err := a.Store.LatestSteps(ctx, projectID, rec)
	if err != nil {
		return v, err
	}
	runs, err := a.Store.Runs(ctx, projectID, rec)
	if err != nil {
		return v, err
	}
	v.Steps = steps
	if runs != nil {
		v.Runs = runs
	}
	return v, nil
}

func writeDetail(w http.ResponseWriter, status int, rec tickets.Record, v detailView) error {
	w.Header().Set("ETag", rec.ETag())
	if status == http.StatusCreated {
		w.Header().Set("Location", CollectionPath+"/"+rec.Ref)
	}
	return httpx.WriteJSON(w, status, v)
}

type createRequest struct {
	Source   string          `json:"source"`
	Markdown string          `json:"markdown"`
	JSON     json.RawMessage `json:"json"`
	File     *struct {
		Name    string `json:"name"`
		Content string `json:"content"`
	} `json:"file"`
	JiraKey string   `json:"jiraKey"`
	Repos   []string `json:"repos"`
}

var createSources = map[common.TicketSource]bool{
	common.TicketSourcePasted: true, common.TicketSourceApi: true,
	common.TicketSourceFile: true, common.TicketSourceJira: true,
}

func (a api) create(w http.ResponseWriter, r *http.Request) error {
	projectID, err := projectOf(r)
	if err != nil {
		return err
	}
	var req createRequest
	if err := httpx.DecodeJSON(r, &req, maxBodyBytes, httpx.Strict()); err != nil {
		return err
	}
	source := common.TicketSource(req.Source)
	if !createSources[source] {
		return httpx.BadRequest("source must be one of pasted, api, file, jira")
	}
	var raw []byte
	given := 0
	if req.Markdown != "" {
		raw, given = []byte(req.Markdown), given+1
	}
	if len(req.JSON) > 0 && string(req.JSON) != "null" {
		raw, given = req.JSON, given+1
	}
	if req.File != nil {
		raw, given = []byte(req.File.Content), given+1
	}
	if given != 1 {
		return httpx.BadRequest("send exactly one of markdown, json or file")
	}
	if req.JiraKey != "" && !jiraKeyRe.MatchString(req.JiraKey) {
		return httpx.BadRequest("jiraKey must look like PROJ-123")
	}

	opts, gate := a.template(r.Context(), projectID)
	t, warnings, err := tickets.ParseWith(opts, source, raw)
	if err != nil {
		return fail(err)
	}
	if req.JiraKey != "" {
		t.Key = req.JiraKey
	}
	if len(req.Repos) > 0 {
		if t.ForgeRepo == nil {
			t.ForgeRepo = &req.Repos[0]
		}
		if len(req.Repos) > 1 {
			warnings = append(warnings, tickets.Warning{Code: "repos_ignored", Field: "repos", Message: "a ticket holds one forgeRepo; only the first repo was used"})
		}
	}
	t = tickets.Normalize(t)
	if err := validatePayload(t); err != nil {
		return err
	}
	report := tickets.Structural(t, gate)
	rec, err := a.Store.Create(r.Context(), projectID, tickets.Record{
		Source: source, JiraKey: req.JiraKey, RawText: string(raw), Payload: t, GateStatus: tickets.StatusOf(report),
	})
	if err != nil {
		return fail(err)
	}
	logEvent(r, "ticket_created", rec.Ref, string(source))
	v, err := a.view(r.Context(), projectID, rec, false)
	if err != nil {
		return err
	}
	v.Warnings = warnings
	return writeDetail(w, http.StatusCreated, rec, v)
}

func (a api) list(w http.ResponseWriter, r *http.Request) error {
	projectID, err := projectOf(r)
	if err != nil {
		return err
	}
	limit, cursor, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	f := tickets.ListFilter{Limit: limit, Cursor: cursor}
	if v := r.URL.Query().Get("gateStatus"); v != "" {
		if v != tickets.GatePass && v != tickets.GateFail && v != tickets.GateUnknown {
			return httpx.BadRequest("gateStatus must be pass, fail or unknown")
		}
		f.GateStatus = v
	}
	if v := r.URL.Query().Get("source"); v != "" {
		s, perr := common.ParseTicketSource(v)
		if perr != nil {
			return httpx.BadRequest("source must be one of jira, pasted, api, file, pr")
		}
		f.Source = s
	}
	recs, next, err := a.Store.List(r.Context(), projectID, f)
	if err != nil {
		return fail(err)
	}
	items := make([]summaryView, 0, len(recs))
	for _, rec := range recs {
		items = append(items, summaryView{
			Ref: rec.Ref, Source: rec.Source, JiraKey: rec.JiraKey, Summary: rec.Payload.Summary,
			GateStatus: statusOrUnknown(rec.GateStatus), UpdatedAt: rec.UpdatedAt,
		})
	}
	return httpx.WriteJSON(w, http.StatusOK, httpx.PageResponse(items, next))
}

func statusOrUnknown(s string) string {
	if s == "" {
		return tickets.GateUnknown
	}
	return s
}

func (a api) get(w http.ResponseWriter, r *http.Request) error {
	projectID, err := projectOf(r)
	if err != nil {
		return err
	}
	rec, err := a.Store.Get(r.Context(), projectID, chi.URLParam(r, "ref"))
	if err != nil {
		return fail(err)
	}
	v, err := a.view(r.Context(), projectID, rec, true)
	if err != nil {
		return fail(err)
	}
	return writeDetail(w, http.StatusOK, rec, v)
}

// gateFailed is returned by the PUT mutation when strict mode refuses the edit.
type gateFailed struct{ report common.CompletenessReport }

func (g gateFailed) Error() string { return "the ticket does not pass the structural gate" }

type gateFailedBody struct {
	Code    string                     `json:"code"`
	Message string                     `json:"message"`
	Missing []common.MissingField      `json:"missing"`
	Report  *common.CompletenessReport `json:"report,omitempty"`
}

func (a api) put(w http.ResponseWriter, r *http.Request) error {
	projectID, err := projectOf(r)
	if err != nil {
		return err
	}
	var patch map[string]json.RawMessage
	if err := httpx.DecodeJSON(r, &patch, maxBodyBytes); err != nil {
		return err
	}
	strict := false
	if raw, ok := patch["strict"]; ok {
		if err := json.Unmarshal(raw, &strict); err != nil {
			return httpx.BadRequest("strict must be true or false")
		}
		delete(patch, "strict")
	}
	var ifMatch *time.Time
	if h := r.Header.Get("If-Match"); h != "" && h != "*" {
		ts, ok := tickets.ParseETag(h)
		if !ok {
			return httpx.BadRequest("If-Match must be the ETag of a GET")
		}
		ifMatch = &ts
	}

	_, gate := a.template(r.Context(), projectID)
	ref := chi.URLParam(r, "ref")
	rec, err := a.Store.Update(r.Context(), projectID, ref, ifMatch, func(rec *tickets.Record) error {
		next, err := tickets.Apply(rec.Payload, patch)
		if err != nil {
			return err
		}
		if err := validatePayload(next); err != nil {
			return err
		}
		report := tickets.Structural(next, gate)
		if strict && !report.Passed {
			return gateFailed{report: report}
		}
		rec.Payload = next
		rec.GateStatus = tickets.StatusOf(report)
		rec.RawText = tickets.Render(next)
		return nil
	})
	var gf gateFailed
	if errors.As(err, &gf) {
		return httpx.WriteJSON(w, http.StatusUnprocessableEntity, gateFailedBody{
			Code: CodeGateFailed, Message: gf.Error(), Missing: gf.report.Missing,
		})
	}
	if err != nil {
		return fail(err)
	}
	logEvent(r, "ticket_updated", rec.Ref, string(rec.Source))
	v, err := a.view(r.Context(), projectID, rec, true)
	if err != nil {
		return fail(err)
	}
	return writeDetail(w, http.StatusOK, rec, v)
}

type gateView struct {
	Ref                string                    `json:"ref"`
	GateStatus         string                    `json:"gateStatus"`
	Completeness       common.CompletenessReport `json:"completeness"`
	CompletenessSource string                    `json:"completenessSource"`
	RunID              string                    `json:"runId,omitempty"`
	AcAssessment       *common.AcAssessment      `json:"acAssessment"`
}

// stageReport reads the S01 and S02 outputs of the latest run; a missing or
// unreadable S01 output falls back to the structural gate of the live payload.
func (a api) stageReport(ctx context.Context, projectID string, rec tickets.Record) (gateView, error) {
	v := gateView{Ref: rec.Ref, GateStatus: statusOrUnknown(rec.GateStatus), CompletenessSource: "structural"}
	v.Completeness = tickets.Structural(rec.Payload, a.gateOptions(ctx, projectID))
	s1, err := a.Store.LatestStage(ctx, projectID, rec, common.StageS01)
	if err != nil {
		return v, err
	}
	if s1 != nil {
		var rep common.CompletenessReport
		if json.Unmarshal(s1.Output, &rep) == nil {
			v.Completeness, v.CompletenessSource, v.RunID = rep, "stage", s1.RunID
		}
	}
	s2, err := a.Store.LatestStage(ctx, projectID, rec, common.StageS02)
	if err != nil {
		return v, err
	}
	if s2 != nil {
		var as common.AcAssessment
		if json.Unmarshal(s2.Output, &as) == nil {
			v.AcAssessment = &as
			if v.RunID == "" {
				v.RunID = s2.RunID
			}
		}
	}
	return v, nil
}

func (a api) gate(w http.ResponseWriter, r *http.Request) error {
	projectID, err := projectOf(r)
	if err != nil {
		return err
	}
	rec, err := a.Store.Get(r.Context(), projectID, chi.URLParam(r, "ref"))
	if err != nil {
		return fail(err)
	}
	v, err := a.stageReport(r.Context(), projectID, rec)
	if err != nil {
		return fail(err)
	}
	return httpx.WriteJSON(w, http.StatusOK, v)
}

func logger(ctx context.Context) *zerolog.Logger {
	l := log.FromCtx(ctx)
	return &l
}

func logEvent(r *http.Request, event, ref, source string) {
	logger(r.Context()).Info().Str("ref", ref).Str("source", source).Msg(event)
}
