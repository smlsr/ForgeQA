package memory

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

// Run states of a scout run, derived from the report document.
const (
	StatusPending = "pending"
	StatusDone    = "done"
	StatusFailed  = "failed"
)

const (
	maxScoutRepos = 50
	maxRepoName   = 512
)

type scoutRequest struct {
	Repos []string `json:"repos"`
	Full  bool     `json:"full"`
}

// decodeOptional reads a JSON body that may be absent.
func decodeOptional(r *http.Request, v any, maxBytes int64) error {
	if r.Body == nil || r.Body == http.NoBody {
		return nil
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, maxBytes+1))
	if err != nil {
		return httpx.BadRequest("request body could not be read")
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}
	r.Body = io.NopCloser(bytes.NewReader(raw))
	return httpx.DecodeJSON(r, v, maxBytes, httpx.Strict())
}

// startScout answers POST /v1/scout {repos[]?, full?}. It stores a pending
// qa_scout_runs row and asks the worker, over the bus, to fill it; the answer
// is 202 {scoutRunId}. The worker stores its report under the same id.
func (h *handler) startScout(w http.ResponseWriter, r *http.Request) error {
	claims, project, err := h.caller(r)
	if err != nil {
		return err
	}
	var in scoutRequest
	if err := decodeOptional(r, &in, 16<<10); err != nil {
		return err
	}
	if len(in.Repos) > maxScoutRepos {
		return httpx.Unprocessable(fmt.Sprintf("at most %d repositories per scout run", maxScoutRepos))
	}
	for _, repo := range in.Repos {
		if strings.TrimSpace(repo) == "" || len(repo) > maxRepoName {
			return httpx.Unprocessable("repos must be non-empty repository names")
		}
	}
	ctx := r.Context()
	scm := common.ScmLocalFs
	if h.SCM != nil {
		if k := h.SCM(ctx, project); k != "" {
			scm = k
		}
	}
	now := h.Clock.Now().UTC()
	pending := map[string]any{
		"scm":         scm,
		"status":      StatusPending,
		"requestedBy": claims.Subject,
		"full":        in.Full,
		"createdAt":   common.NewTimestamp(now),
	}
	if len(in.Repos) > 0 {
		pending["repos"] = in.Repos
	}
	raw, err := json.Marshal(pending)
	if err != nil {
		return err
	}
	run := ScoutRun{ID: h.NewID(), ProjectID: project, SCM: scm, Report: raw, CreatedAt: now}
	if err := h.Scout.Create(ctx, run); err != nil {
		return err
	}
	data := map[string]any{"scoutRunId": run.ID, "projectId": project, "actor": claims.Subject, "full": in.Full}
	if len(in.Repos) > 0 {
		data["repos"] = in.Repos
	}
	if err := h.Bus.Publish(ctx, bus.Event{Type: bus.TypeScoutRequested, Subject: project, Data: data}); err != nil {
		l := log.FromCtx(ctx)
		l.Error().Err(err).Str("module", "scout").Str("scout_run_id", run.ID).Msg("scout_publish_failed")
		h.markFailed(ctx, run, "the worker could not be asked to scan")
		return &httpx.Error{Status: http.StatusBadGateway, Code: "bus_unavailable", Message: "the scan could not be queued"}
	}
	return httpx.WriteJSON(w, http.StatusAccepted, map[string]string{"scoutRunId": run.ID})
}

// markFailed records that a pending run will never get a report.
func (h *handler) markFailed(ctx context.Context, run ScoutRun, reason string) {
	doc, err := withFields(run.Report, map[string]any{"status": StatusFailed, "error": reason})
	if err == nil {
		err = h.Scout.Update(ctx, run.ProjectID, run.ID, doc)
	}
	if err != nil {
		l := log.FromCtx(ctx)
		l.Error().Err(err).Str("module", "scout").Str("scout_run_id", run.ID).Msg("scout_mark_failed_failed")
	}
}

type scoutSummary struct {
	ID            string         `json:"id"`
	Status        string         `json:"status"`
	SCM           common.ScmKind `json:"scm"`
	CreatedAt     time.Time      `json:"createdAt"`
	ProposalCount int            `json:"proposalCount"`
}

// listScout answers GET /v1/scout: the project's scout history, newest first.
// The cursor is the id of the last run of the previous page.
func (h *handler) listScout(w http.ResponseWriter, r *http.Request) error {
	_, project, err := h.caller(r)
	if err != nil {
		return err
	}
	limit, cursor, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	runs, err := h.Scout.List(r.Context(), project)
	if err != nil {
		return err
	}
	if cursor != "" {
		at := -1
		for i, run := range runs {
			if run.ID == cursor {
				at = i
				break
			}
		}
		if at < 0 {
			return httpx.BadRequest("cursor does not match a scout run")
		}
		runs = runs[at+1:]
	}
	next := ""
	if len(runs) > limit {
		runs, next = runs[:limit], runs[limit-1].ID
	}
	items := make([]scoutSummary, 0, len(runs))
	for _, run := range runs {
		doc, err := parseReport(run.Report)
		if err != nil {
			return fmt.Errorf("scout run %s: %w", run.ID, err)
		}
		items = append(items, scoutSummary{ID: run.ID, Status: doc.status(), SCM: run.SCM, CreatedAt: run.CreatedAt, ProposalCount: len(doc.Proposals)})
	}
	return httpx.WriteJSON(w, http.StatusOK, httpx.PageResponse(items, next))
}

type scoutDetail struct {
	ID        string          `json:"id"`
	Status    string          `json:"status"`
	SCM       common.ScmKind  `json:"scm"`
	CreatedAt time.Time       `json:"createdAt"`
	Report    json.RawMessage `json:"report"`
	Proposals []Proposal      `json:"proposals"`
}

func (h *handler) runOf(r *http.Request, project string) (ScoutRun, error) {
	run, err := h.Scout.Get(r.Context(), project, chi.URLParam(r, "id"))
	if err != nil {
		if errors.Is(err, ports.ErrNotFound) {
			return run, httpx.NotFound("scout run not found")
		}
		return run, err
	}
	if run.ProjectID != project {
		return run, httpx.NotFound("scout run not found")
	}
	return run, nil
}

// getScout answers GET /v1/scout/{id}: the report as stored and its proposals,
// each with an id, what it would change and how it differs from what the
// project has now. A pending run has an empty proposal list.
func (h *handler) getScout(w http.ResponseWriter, r *http.Request) error {
	_, project, err := h.caller(r)
	if err != nil {
		return err
	}
	run, err := h.runOf(r, project)
	if err != nil {
		return err
	}
	doc, err := parseReport(run.Report)
	if err != nil {
		return fmt.Errorf("scout run %s: %w", run.ID, err)
	}
	return httpx.WriteJSON(w, http.StatusOK, scoutDetail{
		ID: run.ID, Status: doc.status(), SCM: run.SCM, CreatedAt: run.CreatedAt,
		Report: run.Report, Proposals: doc.proposals(),
	})
}
