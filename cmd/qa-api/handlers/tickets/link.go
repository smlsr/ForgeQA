package tickets

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/tickets"
)

type linkRequest struct {
	JiraKey   string `json:"jiraKey"`
	Create    bool   `json:"create"`
	WriteBack bool   `json:"writeBack"`
}

type linkResponse struct {
	Ref            string   `json:"ref"`
	JiraKey        string   `json:"jiraKey"`
	Created        bool     `json:"created"`
	Replayed       []string `json:"replayed"`
	WriteBackError string   `json:"writeBackError,omitempty"`
}

// Labels write-back sets on the issue; one replaces the other.
const (
	labelGatePass = "qa:gate-pass"
	labelGateFail = "qa:gate-fail"
)

func (a api) linkJira(w http.ResponseWriter, r *http.Request) error {
	projectID, err := projectOf(r)
	if err != nil {
		return err
	}
	var req linkRequest
	if err := httpx.DecodeJSON(r, &req, maxBodyBytes, httpx.Strict()); err != nil {
		return err
	}
	if (req.JiraKey == "") == !req.Create {
		return httpx.BadRequest("send either jiraKey or create: true")
	}
	if req.JiraKey != "" && !jiraKeyRe.MatchString(req.JiraKey) {
		return httpx.BadRequest("jiraKey must look like PROJ-123")
	}
	ctx := r.Context()
	ref := chi.URLParam(r, "ref")
	rec, err := a.Store.Get(ctx, projectID, ref)
	if err != nil {
		return fail(err)
	}
	if rec.JiraKey != "" && (req.Create || rec.JiraKey != req.JiraKey) {
		return httpx.Conflict("ticket " + rec.Ref + " is already linked to " + rec.JiraKey)
	}
	var tracker ports.Tracker
	if rec.JiraKey == "" || req.WriteBack {
		if tracker, err = a.tracker(ctx, projectID); err != nil {
			return err
		}
	}

	key, created := rec.JiraKey, false
	switch {
	case key != "":
	case req.Create:
		if key, created, err = a.createOrAdopt(ctx, tracker, rec); err != nil {
			return err
		}
	default:
		if _, err := tracker.GetIssue(ctx, req.JiraKey); err != nil {
			if errors.Is(err, ports.ErrNotFound) {
				return httpx.NotFound("Jira issue " + req.JiraKey + " not found")
			}
			return trackerError(ctx, "read the Jira issue", err)
		}
		key = req.JiraKey
	}

	if rec.JiraKey == "" {
		linked, err := a.storeLink(ctx, projectID, rec.Ref, key)
		if err != nil {
			if created {
				logger(ctx).Error().Str("ref", rec.Ref).Str("jiraKey", key).Err(err).Msg("ticket_link_orphaned_issue")
			}
			return fail(err)
		}
		rec = linked
	}
	resp := linkResponse{Ref: rec.Ref, JiraKey: key, Created: created, Replayed: []string{}}
	if req.WriteBack {
		resp.Replayed, err = a.replay(ctx, projectID, tracker, rec, key)
		if err != nil {
			resp.WriteBackError = err.Error()
			logger(ctx).Warn().Str("ref", rec.Ref).Err(err).Msg("ticket_write_back_failed")
		}
	}
	a.audit(r, projectID, rec, resp, req.WriteBack)
	logEvent(r, "ticket_linked", rec.Ref, string(rec.Source))
	return httpx.WriteJSON(w, http.StatusOK, resp)
}

// linkAttempts bounds how often the link is written after the issue exists.
const linkAttempts = 3

// refMarkerPrefix opens the line that ties a created issue to its ticket; a
// create that was not stored is found again by this line instead of repeated.
const refMarkerPrefix = "FORGE-QA ticket ref: "

func refMarker(ref string) string { return refMarkerPrefix + ref }

// createOrAdopt returns the issue to link for create:true. An issue that an
// earlier call created but could not store is adopted, so a retry never
// makes a second one.
func (a api) createOrAdopt(ctx context.Context, tr ports.Tracker, rec tickets.Record) (key string, created bool, err error) {
	marker := refMarker(rec.Ref)
	found, err := tr.Search(ctx, marker)
	if err != nil {
		return "", false, trackerError(ctx, "look for an earlier Jira issue of the ticket", err)
	}
	for _, is := range found {
		for _, line := range strings.Split(is.Description, "\n") {
			if strings.TrimSpace(line) == marker {
				return is.Key, false, nil
			}
		}
	}
	fields := map[string]any{
		"summary":     rec.Payload.Summary,
		"description": tickets.Render(rec.Payload) + "\n\n" + marker + "\n",
		"labels":      rec.Payload.Labels,
	}
	if key, err = tr.CreateIssue(ctx, fields); err != nil {
		return "", false, trackerError(ctx, "create the Jira issue", err)
	}
	return key, true, nil
}

// storeLink writes the key on the ticket, retrying a failed write a few times.
// A conflict or a missing ticket is final and not retried.
func (a api) storeLink(ctx context.Context, projectID, ref, key string) (rec tickets.Record, err error) {
	for i := 0; i < linkAttempts; i++ {
		rec, err = a.Store.Update(ctx, projectID, ref, nil, func(x *tickets.Record) error {
			x.JiraKey = key
			x.Payload.Key = key
			return nil
		})
		if err == nil || errors.Is(err, ports.ErrConflict) || errors.Is(err, ports.ErrNotFound) || ctx.Err() != nil {
			break
		}
	}
	return rec, err
}

func (a api) tracker(ctx context.Context, projectID string) (ports.Tracker, error) {
	if a.Tracker == nil {
		return nil, notConnected()
	}
	t, err := a.Tracker(ctx, projectID)
	if err != nil || t == nil {
		return nil, notConnected()
	}
	return t, nil
}

func notConnected() *httpx.Error {
	return &httpx.Error{Status: http.StatusConflict, Code: CodeTrackerNotConnected, Message: "the project has no tracker connector; connect Jira first"}
}

func trackerError(ctx context.Context, what string, err error) *httpx.Error {
	logger(ctx).Warn().Err(err).Msg("ticket_tracker_failed")
	return &httpx.Error{Status: http.StatusBadGateway, Code: CodeTrackerUnavailable, Message: "could not " + what}
}

// replay writes what the pipeline already produced for the ticket to the
// issue: the gate comment and label from the latest S01 (and S02) output and
// the latest test steps. It writes nothing for a stage that has no output.
func (a api) replay(ctx context.Context, projectID string, tr ports.Tracker, rec tickets.Record, key string) ([]string, error) {
	done := []string{}
	view, err := a.stageReport(ctx, projectID, rec)
	if err != nil {
		return done, err
	}
	if view.CompletenessSource == "stage" {
		if _, err := tr.UpsertComment(ctx, key, MarkerGate, gateComment(view)); err != nil {
			return done, fmt.Errorf("gate comment: %w", err)
		}
		done = append(done, "gate")
		add, remove := labelGateFail, labelGatePass
		if view.Completeness.Passed {
			add, remove = labelGatePass, labelGateFail
		}
		if err := tr.SetLabels(ctx, key, []string{add}, []string{remove}); err != nil {
			return done, fmt.Errorf("labels: %w", err)
		}
		done = append(done, "labels")
	}
	steps, err := a.Store.LatestSteps(ctx, projectID, rec)
	if err != nil {
		return done, err
	}
	if steps != nil {
		if _, err := tr.UpsertComment(ctx, key, MarkerSteps, stepsComment(steps)); err != nil {
			return done, fmt.Errorf("steps comment: %w", err)
		}
		done = append(done, "steps")
	}
	return done, nil
}

func gateComment(v gateView) string {
	var b strings.Builder
	if v.Completeness.Passed {
		b.WriteString("FORGE-QA completeness gate: pass\n")
	} else {
		b.WriteString("FORGE-QA completeness gate: fail\n")
	}
	for _, m := range v.Completeness.Missing {
		fmt.Fprintf(&b, "- %s (%s): expected %s, found %s\n", m.Field, m.Kind, m.Expected, m.Found)
	}
	if as := v.AcAssessment; as != nil {
		verdict := "fail"
		if as.Passed {
			verdict = "pass"
		}
		fmt.Fprintf(&b, "\nAcceptance criteria assessment: %s (mean %.1f)\n", verdict, as.Mean)
		for _, it := range as.PerAC {
			fmt.Fprintf(&b, "- %s: %s\n", it.ACID, it.Verdict)
		}
	}
	return b.String()
}

func stepsComment(s *tickets.StepsInfo) string {
	var set struct {
		Steps []struct {
			Action   string `json:"action"`
			Expected string `json:"expected"`
		} `json:"steps"`
	}
	var b strings.Builder
	fmt.Fprintf(&b, "FORGE-QA test steps, revision %d (%s)\n", s.Revision, s.Status)
	if err := json.Unmarshal(s.Body, &set); err == nil {
		for i, st := range set.Steps {
			fmt.Fprintf(&b, "%d. %s -> %s\n", i+1, st.Action, st.Expected)
		}
	}
	return b.String()
}

func (a api) audit(r *http.Request, projectID string, rec tickets.Record, resp linkResponse, writeBack bool) {
	if a.Auditor == nil {
		return
	}
	ev := auth.AuditEvent{
		ProjectID: projectID, Action: ActionLinkJira,
		Payload: map[string]any{"ref": rec.Ref, "jiraKey": resp.JiraKey, "created": resp.Created, "writeBack": writeBack, "replayed": resp.Replayed},
	}
	if a.Claims != nil {
		if c, ok := a.Claims(r.Context()); ok {
			ev.TenantID, ev.SubTenantID, ev.Actor = c.TenantID, c.SubTenantID, c.Subject
		}
	}
	if err := a.Auditor.Record(r.Context(), ev); err != nil {
		logger(r.Context()).Error().Str("ref", rec.Ref).Err(err).Msg("ticket_audit_failed")
	}
}
