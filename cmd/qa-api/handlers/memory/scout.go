package memory

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/scout"
	qalog "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

const (
	maxScoutRepos   = 20
	maxScoutRepoLen = 300
	scoutProposalID = 12
)

type scoutRequest struct {
	Repos []string `json:"repos"`
	Full  bool     `json:"full"`
}

type scoutAccepted struct {
	ScoutRunID string `json:"scoutRunId"`
}

// scoutSummary is one row of the scout history.
type scoutSummary struct {
	ID            string   `json:"id"`
	Status        string   `json:"status"`
	Repos         []string `json:"repos"`
	Full          bool     `json:"full"`
	RequestedBy   string   `json:"requestedBy"`
	CreatedAt     string   `json:"createdAt"`
	ProposalCount int      `json:"proposalCount"`
}

// proposalView is one proposal of a scout report, with how it differs from
// what the project has now.
type proposalView struct {
	ID            string   `json:"id"`
	Kind          string   `json:"kind"`
	Section       string   `json:"section,omitempty"`
	Body          string   `json:"body"`
	Confidence    float64  `json:"confidence,omitempty"`
	DiffVsCurrent diffView `json:"diffVsCurrent"`
	Applied       bool     `json:"applied"`
	raw           common.ScoutProposal
}

type diffView struct {
	State   scout.DiffState `json:"state"`
	Current string          `json:"current,omitempty"`
}

type scoutDetail struct {
	ID        string          `json:"id"`
	Status    string          `json:"status"`
	CreatedAt string          `json:"createdAt"`
	Report    json.RawMessage `json:"report"`
	Proposals []proposalView  `json:"proposals"`
}

type applyRequest struct {
	ProposalIDs []string `json:"proposalIds"`
}

type applyResponse struct {
	Applied []string `json:"applied"`
	Skipped []string `json:"skipped"`
}

// proposalID names a proposal of a report: the first 12 hex characters of the
// SHA-256 of kind, section and body. The id does not change while the report
// does not, and a worker that stores the same report again keeps the ids.
func proposalID(p common.ScoutProposal) string {
	sum := sha256.Sum256([]byte(p.Kind + "\x00" + p.Section + "\x00" + p.Body))
	return hex.EncodeToString(sum[:])[:scoutProposalID]
}

// requestScout answers POST /v1/scout {repos?, full?} with 202 {scoutRunId}. It
// stores a pending run first, then publishes com.forgeqa.scout.requested for
// the worker; the report arrives later in the same run.
func (a *api) requestScout(w http.ResponseWriter, r *http.Request) error {
	c, err := a.caller(r)
	if err != nil {
		return err
	}
	if a.cfg.Bus == nil {
		return apiError(http.StatusServiceUnavailable, codeBusDown, "the bus is not configured")
	}
	var in scoutRequest
	raw, err := io.ReadAll(io.LimitReader(r.Body, maxJSONBytes+1))
	if err != nil || len(raw) > maxJSONBytes {
		return httpx.BadRequest("request body could not be read")
	}
	if strings.TrimSpace(string(raw)) != "" {
		r.Body = io.NopCloser(strings.NewReader(string(raw)))
		if err := httpx.DecodeJSON(r, &in, maxJSONBytes, httpx.Strict()); err != nil {
			return err
		}
	}
	if len(in.Repos) > maxScoutRepos {
		return httpx.Unprocessable("too many repositories")
	}
	for _, repo := range in.Repos {
		if strings.TrimSpace(repo) == "" || len(repo) > maxScoutRepoLen {
			return httpx.Unprocessable("a repository must be a non-empty name of at most 300 characters")
		}
	}

	run := ScoutRun{
		ID:          a.cfg.NewID(),
		ProjectID:   c.project,
		Status:      ScoutPending,
		Repos:       in.Repos,
		Full:        in.Full,
		RequestedBy: c.claims.Subject,
		CreatedAt:   a.cfg.Clock.Now().UTC(),
	}
	if err := a.cfg.ScoutStore.Save(r.Context(), run); err != nil {
		return err
	}
	data := map[string]any{"scoutRunId": run.ID, "projectId": c.project, "actor": c.claims.Subject}
	if len(in.Repos) > 0 {
		data["repos"] = in.Repos
	}
	if in.Full {
		data["full"] = true
	}
	if err := a.cfg.Bus.Publish(r.Context(), bus.Event{Type: bus.TypeScoutRequested, Subject: c.project, Data: data}); err != nil {
		run.Status = ScoutFailed
		if saveErr := a.cfg.ScoutStore.Save(r.Context(), run); saveErr != nil {
			l := qalog.FromCtx(r.Context())
			l.Error().Err(saveErr).Str("scout_run_id", run.ID).Msg("scout_run_failed_state_not_saved")
		}
		return apiError(http.StatusBadGateway, codeBusDown, "the scout request could not be published")
	}
	return httpx.WriteJSON(w, http.StatusAccepted, scoutAccepted{ScoutRunID: run.ID})
}

// listScouts answers GET /v1/scout: the project's scout runs, newest first.
func (a *api) listScouts(w http.ResponseWriter, r *http.Request) error {
	c, err := a.caller(r)
	if err != nil {
		return err
	}
	limit, cursor, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	runs, err := a.cfg.ScoutStore.List(r.Context(), c.project)
	if err != nil {
		return mapErr(err)
	}
	var items []scoutSummary
	next := ""
	for _, run := range runs {
		if cursor != "" && run.ID >= cursor {
			continue
		}
		if len(items) == limit {
			next = items[len(items)-1].ID
			break
		}
		items = append(items, summarize(run))
	}
	return httpx.WriteJSON(w, http.StatusOK, httpx.PageResponse(items, next))
}

func summarize(run ScoutRun) scoutSummary {
	s := scoutSummary{
		ID: run.ID, Status: run.Status, Repos: run.Repos, Full: run.Full, RequestedBy: run.RequestedBy,
		CreatedAt: run.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"),
	}
	if s.Repos == nil {
		s.Repos = []string{}
	}
	if rep, err := decodeReport(run); err == nil {
		s.ProposalCount = len(rep.Proposals)
	}
	return s
}

// getScout answers GET /v1/scout/{id}: the stored report and its proposals,
// each with an id and the difference from what the project has now.
func (a *api) getScout(w http.ResponseWriter, r *http.Request) error {
	c, err := a.caller(r)
	if err != nil {
		return err
	}
	run, err := a.cfg.ScoutStore.Get(r.Context(), c.project, pathID(r))
	if err != nil {
		return mapErr(err)
	}
	out := scoutDetail{
		ID: run.ID, Status: run.Status, Proposals: []proposalView{},
		CreatedAt: run.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"),
		Report:    json.RawMessage("null"),
	}
	if len(run.Report) > 0 {
		rep, err := decodeReport(run)
		if err != nil {
			return err
		}
		out.Report = run.Report
		out.Proposals = proposalViews(rep, run.Applied)
	}
	return httpx.WriteJSON(w, http.StatusOK, out)
}

func decodeReport(run ScoutRun) (scout.Report, error) {
	var rep scout.Report
	if len(run.Report) == 0 {
		return rep, nil
	}
	if err := json.Unmarshal(run.Report, &rep); err != nil {
		return rep, errors.New("stored scout report is not valid JSON")
	}
	return rep, nil
}

func proposalViews(rep scout.Report, applied []string) []proposalView {
	out := make([]proposalView, 0, len(rep.Proposals))
	seen := map[string]bool{}
	for _, p := range rep.Proposals {
		id := proposalID(p)
		if seen[id] {
			continue
		}
		seen[id] = true
		view := proposalView{ID: id, Kind: p.Kind, Section: p.Section, Body: p.Body, Confidence: p.Confidence,
			DiffVsCurrent: diffView{State: scout.DiffNew}, Applied: slices.Contains(applied, id), raw: p}
		for _, d := range rep.Diff {
			if d.Kind == p.Kind && d.Section == p.Section && d.Proposed == p.Body {
				view.DiffVsCurrent = diffView{State: d.State, Current: d.Current}
				break
			}
		}
		out = append(out, view)
	}
	return out
}

// applyScout answers POST /v1/scout/{id}/apply {proposalIds}. A memory proposal
// becomes a proposed memory entry; any other kind goes to the Applier. A
// proposal that was applied before is skipped, so repeating the call is a 200
// with applied: [].
func (a *api) applyScout(w http.ResponseWriter, r *http.Request) error {
	c, err := a.caller(r)
	if err != nil {
		return err
	}
	if !c.decider() {
		return httpx.Forbidden("your role may not apply scout proposals")
	}
	var in applyRequest
	if err := httpx.DecodeJSON(r, &in, maxJSONBytes, httpx.Strict()); err != nil {
		return err
	}
	if len(in.ProposalIDs) == 0 {
		return httpx.Unprocessable("proposalIds is required")
	}
	run, err := a.cfg.ScoutStore.Get(r.Context(), c.project, pathID(r))
	if err != nil {
		return mapErr(err)
	}
	if run.Status != ScoutFinished || len(run.Report) == 0 {
		return apiError(http.StatusConflict, codeScoutBusy, "the scout run has no report yet")
	}
	rep, err := decodeReport(run)
	if err != nil {
		return err
	}
	byID := map[string]proposalView{}
	for _, v := range proposalViews(rep, nil) {
		byID[v.ID] = v
	}
	for _, id := range in.ProposalIDs {
		v, ok := byID[id]
		if !ok {
			return apiError(http.StatusUnprocessableEntity, codeUnknownProp, "proposal "+id+" is not in this scout report")
		}
		if v.raw.Kind != "memory" && a.cfg.Applier == nil {
			return apiError(http.StatusUnprocessableEntity, codeUnknownProp, "proposals of kind "+v.raw.Kind+" cannot be applied here")
		}
		if v.raw.Kind == "memory" && (a.cfg.Entries == nil || !validSection(common.MemorySection(v.raw.Section))) {
			return apiError(http.StatusUnprocessableEntity, codeBadSection, "memory proposal "+id+" has no valid section")
		}
	}

	out := applyResponse{Applied: []string{}, Skipped: []string{}}
	done := slices.Clone(run.Applied)
	for _, id := range dedupe(in.ProposalIDs) {
		if slices.Contains(done, id) {
			out.Skipped = append(out.Skipped, id)
			continue
		}
		p := byID[id].raw
		if p.Kind == "memory" {
			_, err = a.cfg.Entries.ProposeFromScout(r.Context(), c.project, run.ID, common.MemorySection(p.Section), p.Body)
		} else {
			_, err = a.cfg.Applier.Apply(r.Context(), c.project, p)
		}
		if err != nil {
			if saveErr := a.saveApplied(r, run, done); saveErr != nil {
				l := qalog.FromCtx(r.Context())
				l.Error().Err(saveErr).Str("scout_run_id", run.ID).Msg("scout_applied_state_not_saved")
			}
			return mapErr(err)
		}
		done = append(done, id)
		out.Applied = append(out.Applied, id)
	}
	if len(out.Applied) > 0 {
		if err := a.saveApplied(r, run, done); err != nil {
			return err
		}
	}
	return httpx.WriteJSON(w, http.StatusOK, out)
}

// saveApplied records which proposals of the run were applied so far.
func (a *api) saveApplied(r *http.Request, run ScoutRun, applied []string) error {
	run.Applied = applied
	return a.cfg.ScoutStore.Save(r.Context(), run)
}

func dedupe(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}
