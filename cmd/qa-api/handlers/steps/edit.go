package steps

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/jsonschema"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

type putRequest struct {
	Steps []common.Step `json:"steps"`
	Notes *string       `json:"notes"`
}

func (a *API) put(w http.ResponseWriter, r *http.Request) error {
	project, base, err := a.load(r)
	if err != nil {
		return err
	}
	author, err := actorOf(r)
	if err != nil {
		return err
	}
	if base.Set.Status != common.StepSetStatusInReview {
		return notEditable(base, "edited")
	}
	var body putRequest
	if err := httpx.DecodeJSON(r, &body, maxBodyBytes, httpx.Strict()); err != nil {
		return err
	}
	steps, err := normalize(body.Steps)
	if err != nil {
		return err
	}
	notes := base.Set.Notes
	if body.Notes != nil {
		notes = *body.Notes
	}
	now := a.cfg.Now().UTC()
	next := common.TestStepSet{
		ID: common.NewID(), RunID: base.Set.RunID, TicketRef: base.Set.TicketRef, Revision: base.Set.Revision + 1,
		Status: common.StepSetStatusInReview, Source: common.StepSourceHuman, Steps: steps, Notes: notes,
	}
	if err := validateSet(r.Context(), a.cfg, next); err != nil {
		return err
	}
	diff, err := a.cfg.Steps.Diff(r.Context(), base.Set, next)
	if err != nil {
		return err
	}
	rev := Revision{Set: next, ProjectID: project, Author: author, Diff: &diff, CreatedAt: now}
	if err := a.cfg.Store.Create(r.Context(), project, base.Set.ID, rev); err != nil {
		return storeErr(err)
	}
	a.publish(r.Context(), bus.TypeStepsRevised, map[string]any{
		"stepSetId": next.ID, "runId": next.RunID, "ticketRef": next.TicketRef, "revision": next.Revision,
		"source": string(next.Source), "projectId": project,
	})
	d, err := a.detail(r.Context(), project, rev)
	if err != nil {
		return err
	}
	return write(w, http.StatusCreated, d)
}

// normalize gives every step its stable id and its position. A step that
// arrives with an id keeps it, so comments and diffs follow the step when it
// moves; a new step gets st_<ulid>.
func normalize(in []common.Step) ([]common.Step, error) {
	if len(in) == 0 {
		return nil, httpx.Unprocessable("steps must list at least one step")
	}
	out := make([]common.Step, len(in))
	seen := map[string]bool{}
	for i, s := range in {
		s.ID = strings.TrimSpace(s.ID)
		if s.ID == "" {
			s.ID = stepIDPrefix + common.NewID()
		}
		if seen[s.ID] {
			return nil, httpx.Unprocessable("step id " + s.ID + " is used twice")
		}
		seen[s.ID] = true
		s.Order = i + 1
		out[i] = s
	}
	return out, nil
}

// validateSet checks set against schemas/test-step-set.json and then asks the
// steps engine for the problems that would stop it from being accepted.
func validateSet(ctx context.Context, cfg Config, set common.TestStepSet) error {
	raw, err := json.Marshal(set)
	if err != nil {
		return err
	}
	if err := jsonschema.Validate("test-step-set", raw); err != nil {
		var ve *jsonschema.ValidationError
		if errors.As(err, &ve) {
			return httpx.Unprocessable("steps do not match schemas/test-step-set.json: " + ve.Error())
		}
		return err
	}
	problems, err := cfg.Steps.Validate(ctx, set)
	if err != nil {
		return err
	}
	if len(problems) > 0 {
		return httpx.Unprocessable("steps are not valid: " + strings.Join(problems, "; "))
	}
	return nil
}

func (a *API) accept(w http.ResponseWriter, r *http.Request) error {
	project, rev, err := a.load(r)
	if err != nil {
		return err
	}
	actor, err := actorOf(r)
	if err != nil {
		return err
	}
	if rev.Set.Status != common.StepSetStatusInReview && rev.Set.Status != common.StepSetStatusAccepted {
		return notEditable(rev, "accepted")
	}
	if rev.Set.Status == common.StepSetStatusInReview {
		if err := validateSet(r.Context(), a.cfg, rev.Set); err != nil {
			return err
		}
	}
	done, changed, err := a.cfg.Store.Accept(r.Context(), project, rev.Set.ID, actor, a.cfg.Now())
	if err != nil {
		return storeErr(err)
	}
	ticketless, err := a.ticketless(r.Context(), project, done.Set.TicketRef)
	if err != nil {
		return err
	}
	if err := a.unlockPhaseC(r.Context(), project, done.Set.TicketRef); err != nil {
		return err
	}
	if changed && ticketless {
		a.recordWouldWrite(r.Context(), project, done)
	}
	// An accepted revision whose Jira write has not happened is announced again,
	// so an accept whose first publish failed can be repeated; consumers dedupe.
	if changed || (!ticketless && done.JiraWrittenAt == nil) {
		a.publish(r.Context(), bus.TypeStepsAccepted, map[string]any{
			"stepSetId": done.Set.ID, "runId": done.Set.RunID, "ticketRef": done.Set.TicketRef, "revision": done.Set.Revision,
			"actor": done.Set.AcceptedBy, "projectId": project, "ticketless": ticketless,
		})
	}
	d, err := a.detail(r.Context(), project, done)
	if err != nil {
		return err
	}
	return write(w, http.StatusOK, d)
}

func (a *API) ticketless(ctx context.Context, project, ticketRef string) (bool, error) {
	if a.cfg.Tickets == nil {
		return false, nil
	}
	return a.cfg.Tickets.Ticketless(ctx, project, ticketRef)
}

// unlockPhaseC opens phase C when the project does not gate it behind plan
// approval; with pipeline.planApproval on, accepting the plan unlocks it.
func (a *API) unlockPhaseC(ctx context.Context, project, ticketRef string) error {
	if a.cfg.Phases == nil {
		return nil
	}
	if a.cfg.Config != nil {
		cfg, _, err := a.cfg.Config.Effective(ctx, project)
		switch {
		case errors.Is(err, ports.ErrNotFound):
		case err != nil:
			return err
		case cfg.Pipeline != nil && cfg.Pipeline.PlanApproval:
			return nil
		}
	}
	return a.cfg.Phases.UnlockPhaseC(ctx, project, ticketRef)
}

// recordWouldWrite puts the Jira write of a ticketless accept in the run's
// bundle as a would-write entry. It never fails the accept: the accepted state
// is stored already and a bundle that cannot be written is logged.
func (a *API) recordWouldWrite(ctx context.Context, project string, rev Revision) {
	if a.cfg.Bundle == nil {
		return
	}
	target := string(common.StepsTargetDescriptionSection)
	if a.cfg.Config != nil {
		if cfg, _, err := a.cfg.Config.Effective(ctx, project); err == nil && cfg.Jira != nil && cfg.Jira.StepsTarget != "" {
			target = string(cfg.Jira.StepsTarget)
		}
	}
	at := common.NewTimestamp(a.cfg.Now())
	err := a.cfg.Bundle.AppendEvent(ctx, rev.Set.RunID, common.BundleEvent{
		Type: "would_write",
		Data: map[string]any{
			"what": "steps", "target": target, "stepSetId": rev.Set.ID, "ticketRef": rev.Set.TicketRef,
			"revision": rev.Set.Revision, "stepCount": len(rev.Set.Steps),
		},
		At: &at,
	})
	if err != nil {
		l := log.FromCtx(ctx)
		l.Error().Err(err).Str("module", "steps").Str("step_set_id", rev.Set.ID).Msg("steps_would_write_failed")
	}
}

type rejectRequest struct {
	Reason string `json:"reason"`
}

func (a *API) reject(w http.ResponseWriter, r *http.Request) error {
	project, rev, err := a.load(r)
	if err != nil {
		return err
	}
	actor, err := actorOf(r)
	if err != nil {
		return err
	}
	var body rejectRequest
	if err := httpx.DecodeJSON(r, &body, maxBodyBytes, httpx.Strict()); err != nil {
		return err
	}
	reason := strings.TrimSpace(body.Reason)
	switch {
	case reason == "":
		return httpx.Unprocessable("reason is required")
	case utf8.RuneCountInString(reason) > maxReasonLen:
		return httpx.Unprocessable(fmt.Sprintf("reason must be at most %d characters", maxReasonLen))
	}
	if rev.Set.Status != common.StepSetStatusInReview {
		return notEditable(rev, "rejected")
	}
	now := a.cfg.Now().UTC()
	c := Comment{ID: common.NewID(), Author: actor, Body: rejectedPrefix + reason, CreatedAt: now}
	done, err := a.cfg.Store.Reject(r.Context(), project, rev.Set.ID, c, now)
	if err != nil {
		return storeErr(err)
	}
	d, err := a.detail(r.Context(), project, done)
	if err != nil {
		return err
	}
	return write(w, http.StatusOK, d)
}
