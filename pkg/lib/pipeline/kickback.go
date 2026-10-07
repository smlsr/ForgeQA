package pipeline

import (
	"context"
	"fmt"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/workqueue"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/otel"
)

const (
	// LabelNeedsClarification is the exclusive tracker label of a kicked-back ticket.
	LabelNeedsClarification = "qa:needs-clarification"
	// TransitionNeedsClarification is the logical name of the kick-back transition.
	TransitionNeedsClarification = "needsClarification"
	// FieldQAStatus is the logical name of the QA Status field.
	FieldQAStatus = "qaStatus"
	// QAStatusNeedsClarification is the QA Status value of a kicked-back ticket.
	QAStatusNeedsClarification = "Needs Clarification"
)

// exclusiveLabels are the qa:* labels of which a ticket carries one.
var exclusiveLabels = []string{"qa:pass", "qa:fail", "qa:risk", "qa:queued-manual", LabelNeedsClarification}

// KickBack sends the ticket back to its author and ends the run. S01, S02 and
// any stage that must stop for the author return its result:
//
//	return pipeline.KickBack(ctx, rc, "completeness", body, "why", "acceptanceCriteria")
//
// It writes commentBody (already rendered by the caller) to the tracker as the
// kick-back comment, sets the exclusive label qa:needs-clarification (removing
// the other exclusive qa:* labels), runs the needsClarification transition and
// sets QA Status, moves the work-queue item to waiting-author, and publishes
// run.kicked_back with the names in missing. A transition or field the tracker
// does not know is logged and skipped; a failed comment or label write is
// returned. Tracker writes are idempotent, so a retried stage adds nothing twice.
// The returned output has status kicked_back, which makes the runner stop.
func KickBack(ctx context.Context, rc *RunContext, reason, commentBody string, missing ...string) (StageOutput, error) {
	run := rc.Run
	if tr := rc.Adapters.Tracker; tr != nil {
		marker := "forge:qa:" + run.TicketRef + ":kickback"
		if _, err := tr.UpsertComment(ctx, run.TicketRef, marker, commentBody); err != nil {
			return StageOutput{}, fmt.Errorf("pipeline: kick-back comment: %w", err)
		}
		if err := tr.SetLabels(ctx, run.TicketRef, []string{LabelNeedsClarification}, without(exclusiveLabels, LabelNeedsClarification)); err != nil {
			return StageOutput{}, fmt.Errorf("pipeline: kick-back label: %w", err)
		}
		transition, field := TransitionNeedsClarification, FieldQAStatus
		if rc.Project != nil && rc.Project.Jira != nil {
			j := rc.Project.Jira
			if t := j.Transitions[TransitionNeedsClarification]; t != "" {
				transition = t
			}
			if f := j.Fields[FieldQAStatus]; f != "" {
				field = f
			}
		}
		if err := tr.Transition(ctx, run.TicketRef, transition); err != nil {
			rc.Logger.Warn().Err(err).Str("transition", transition).Msg("kick-back transition skipped")
		}
		if err := tr.SetFields(ctx, run.TicketRef, map[string]any{field: QAStatusNeedsClarification}); err != nil {
			rc.Logger.Warn().Err(err).Str("field", field).Msg("kick-back QA Status skipped")
		}
	}
	if rc.Queue != nil {
		if _, err := rc.Queue.Transition(ctx, run.ProjectID, run.ID, common.WorkStateWaitingAuthor, workqueue.WithReason(reason)); err != nil {
			return StageOutput{}, err
		}
	}
	if missing == nil {
		missing = []string{}
	}
	if rc.Events != nil {
		err := rc.Events.Publish(ctx, bus.Event{Type: bus.TypeRunKickedBack, Data: map[string]any{
			"runId": run.ID, "projectId": run.ProjectID, "ticketRef": run.TicketRef, "reason": reason, "missing": missing,
		}})
		if err != nil {
			rc.Logger.Error().Err(err).Msg("run.kicked_back not published")
		}
	}
	otel.Counter("forgeqa_kicked_back_total").Add(ctx, 1, otel.Labels{"project_id": run.ProjectID, "reason": reason})
	return StageOutput{
		Status: common.StageStatusKickedBack, Reason: reason,
		Output: map[string]any{"reason": reason, "missing": missing},
	}, nil
}

func without(list []string, drop string) []string {
	var out []string
	for _, s := range list {
		if s != drop {
			out = append(out, s)
		}
	}
	return out
}
