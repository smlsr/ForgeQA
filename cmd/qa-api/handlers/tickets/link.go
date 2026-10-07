package tickets

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	libtickets "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/tickets"
)

// ActionLinkJira is the qa_audit action written when a ticket is linked.
const ActionLinkJira = "ticket.link_jira"

// LabelNeedsClarification is the exclusive qa:* label written back when S01 failed.
const LabelNeedsClarification = "qa:needs-clarification"

type linkRequest struct {
	JiraKey   string `json:"jiraKey"`
	Create    bool   `json:"create"`
	WriteBack bool   `json:"writeBack"`
}

// WriteBackResult says what the replay wrote.
type WriteBackResult struct {
	GateComment  bool     `json:"gateComment"`
	StepsComment bool     `json:"stepsComment"`
	LabelsAdded  []string `json:"labelsAdded"`
}

// LinkResponse is the 200 body of POST .../link-jira.
type LinkResponse struct {
	TicketView
	Linked struct {
		JiraKey   string           `json:"jiraKey"`
		Created   bool             `json:"created"`
		WriteBack *WriteBackResult `json:"writeBack"`
	} `json:"linked"`
}

func (h *handlers) linkJira(w http.ResponseWriter, r *http.Request) {
	claims, project, ok := h.scope(w, r)
	if !ok {
		return
	}
	var req linkRequest
	if err := httpx.DecodeJSON(r, &req, maxBodyBytes, httpx.Strict()); err != nil {
		fail(w, err.(*httpx.Error))
		return
	}
	if (req.JiraKey == "") == !req.Create {
		fail(w, httpx.BadRequest("send either jiraKey or create=true"))
		return
	}
	if req.JiraKey != "" && !jiraKeyPattern.MatchString(req.JiraKey) {
		fail(w, httpx.BadRequest("jiraKey is not a Jira issue key such as FQA-12"))
		return
	}
	ctx := r.Context()
	rec, err := h.cfg.Store.Get(ctx, claims, project, chi.URLParam(r, "ref"))
	if storeError(w, r, err) {
		return
	}
	replay := rec.JiraKey != "" && !req.Create && rec.JiraKey == req.JiraKey
	if rec.JiraKey != "" && !replay {
		failCode(w, http.StatusConflict, CodeAlreadyLink, "the ticket is already linked to "+rec.JiraKey)
		return
	}
	if h.cfg.Tracker == nil {
		failCode(w, http.StatusConflict, CodeNoTracker, "the project has no tracker connector")
		return
	}
	tracker, err := h.cfg.Tracker(ctx, claims, project)
	if err != nil {
		failCode(w, http.StatusConflict, CodeNoTracker, "the project has no tracker connector")
		return
	}

	key, created := rec.JiraKey, false
	if !replay {
		key, created, err = h.resolveKey(ctx, tracker, claims, project, rec, req)
		if err != nil {
			var he *httpx.Error
			if errors.As(err, &he) {
				fail(w, he)
			} else {
				failCode(w, http.StatusBadGateway, CodeTrackerError, "the tracker call failed")
			}
			return
		}
		rec.JiraKey = key
		rec.Ticket.Key = key
		rec.GateStatus = gateStatusOr(rec)
		saved, err := h.cfg.Store.Update(ctx, claims, project, rec, time.Time{})
		if storeError(w, r, err) {
			return
		}
		rec = saved
	}

	var wb *WriteBackResult
	if req.WriteBack {
		act, err := h.cfg.Store.Activity(ctx, claims, project, rec.Ref)
		if err != nil && !errors.Is(err, ErrNotFound) {
			httpx.WriteErr(w, r, err)
			return
		}
		wb, err = replayOutputs(ctx, tracker, key, rec.Ref, act)
		if err != nil {
			failCode(w, http.StatusBadGateway, CodeTrackerError, "the write-back to the tracker failed; the link is saved, retry with writeBack")
			return
		}
	}
	_ = h.cfg.Store.Audit(ctx, claims, project, ActionLinkJira, map[string]any{
		"ref": rec.Ref, "jiraKey": key, "created": created, "writeBack": req.WriteBack, "replay": replay,
	})

	resp := LinkResponse{TicketView: view(rec)}
	resp.Linked.JiraKey, resp.Linked.Created, resp.Linked.WriteBack = key, created, wb
	w.Header().Set("ETag", etag(rec.UpdatedAt))
	_ = httpx.WriteJSON(w, http.StatusOK, resp)
}

func gateStatusOr(rec Record) string {
	if rec.GateStatus == "" {
		return GateUnknown
	}
	return rec.GateStatus
}

// resolveKey reads the Jira issue to link, or creates one from the rendered ticket.
func (h *handlers) resolveKey(ctx context.Context, tracker ports.Tracker, claims common.Claims, project string, rec Record, req linkRequest) (string, bool, error) {
	if req.Create {
		fields := map[string]any{
			"summary":     rec.Ticket.Summary,
			"description": libtickets.Render(rec.Ticket),
		}
		if len(rec.Ticket.Labels) > 0 {
			fields["labels"] = rec.Ticket.Labels
		}
		key, err := tracker.CreateIssue(ctx, fields)
		if err != nil {
			return "", false, err
		}
		return key, true, nil
	}
	if _, err := h.cfg.Store.Get(ctx, claims, project, req.JiraKey); err == nil {
		e := httpx.Conflict("another ticket of the project already uses " + req.JiraKey)
		e.Code = CodeKeyInUse
		return "", false, e
	} else if !errors.Is(err, ErrNotFound) {
		return "", false, err
	}
	if _, err := tracker.GetIssue(ctx, req.JiraKey); err != nil {
		if errors.Is(err, ports.ErrNotFound) {
			return "", false, notFoundJira(req.JiraKey)
		}
		return "", false, err
	}
	return req.JiraKey, false, nil
}

func notFoundJira(key string) error {
	e := httpx.NotFound("Jira issue " + key + " does not exist")
	e.Code = CodeJiraNotFound
	return e
}

// replayOutputs writes what the pipeline already produced for the ticket to the
// issue: the gate comment (S01 and S02), the label when S01 failed, and the
// latest steps revision. Every write is idempotent by marker, so a retry never
// adds a second comment.
func replayOutputs(ctx context.Context, tracker ports.Tracker, key, ref string, act Activity) (*WriteBackResult, error) {
	res := &WriteBackResult{LabelsAdded: []string{}}
	if act.Completeness != nil {
		if _, err := tracker.UpsertComment(ctx, key, "forge:qa:gate:"+ref, gateComment(act)); err != nil {
			return res, err
		}
		res.GateComment = true
		if !act.Completeness.Passed {
			if err := tracker.SetLabels(ctx, key, []string{LabelNeedsClarification}, nil); err != nil {
				return res, err
			}
			res.LabelsAdded = append(res.LabelsAdded, LabelNeedsClarification)
		}
	}
	if act.Steps != nil {
		if _, err := tracker.UpsertComment(ctx, key, "forge:qa:steps:"+ref, stepsComment(*act.Steps)); err != nil {
			return res, err
		}
		res.StepsComment = true
	}
	return res, nil
}

func verdictWord(passed bool) string {
	if passed {
		return "PASS"
	}
	return "FAIL"
}

func gateComment(act Activity) string {
	var b strings.Builder
	b.WriteString("FORGE-QA gate\n\n")
	if c := act.Completeness; c != nil {
		fmt.Fprintf(&b, "S01 completeness: %s (score %.2f)\n", verdictWord(c.Passed), c.Score)
		for _, m := range c.Missing {
			fmt.Fprintf(&b, "- %s (%s): expected %s, found %s\n", m.Field, m.Kind, orDash(m.Expected), orDash(m.Found))
		}
	}
	if a := act.Assessment; a != nil {
		fmt.Fprintf(&b, "\nS02 acceptance criteria: %s (mean %.1f)\n", verdictWord(a.Passed), a.Mean)
		for _, p := range a.PerAC {
			fmt.Fprintf(&b, "- %s: %s\n", p.ACID, p.Verdict)
		}
		for _, s := range a.SetIssues {
			fmt.Fprintf(&b, "- set: %s\n", s)
		}
	}
	return strings.TrimSpace(b.String())
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func stepsComment(s StepsRevision) string {
	var b strings.Builder
	fmt.Fprintf(&b, "QA Test Steps (rev %d, %s)\n", s.Revision, s.Status)
	var body struct {
		Steps []common.Step `json:"steps"`
	}
	if json.Unmarshal(s.Body, &body) == nil {
		for _, st := range body.Steps {
			fmt.Fprintf(&b, "\n%d. [%s] %s -> %s", st.Order, st.ACID, st.Action, st.Expected)
		}
	}
	return strings.TrimSpace(b.String())
}
