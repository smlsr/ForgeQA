package clarify

import (
	"context"
	"fmt"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
)

const (
	assumeSystem = "You answer on behalf of an unattended QA agent that may not ask a person. " +
		"Reply with the single most likely answer in one short sentence and nothing else."
	unknownAssumption = "unknown: no best guess was available"
)

// assume records an assumption for every question and stores the request as
// assumed. The run is not parked and nothing is delivered to a person.
func (e *Engine) assume(ctx context.Context, run common.Run, stage common.StageID, qs []common.ClarificationQuestion, hits []MemoryHit) (Outcome, error) {
	rec := Record{
		ClarificationRequest: common.ClarificationRequest{
			ID: e.newID(), RunID: run.ID, Stage: stage, Questions: qs,
			Status: common.ClarificationStatusAssumed, Channels: []string{ChannelConsole},
		},
		ProjectID: run.ProjectID, TicketRef: run.TicketRef, CreatedAt: e.clock.Now().UTC(),
	}
	out := Outcome{MemoryHits: hits}
	for _, q := range qs {
		a := Assumption{N: q.N, Question: q.Text, Why: q.Why, Answer: e.guess(ctx, run, stage, q)}
		rec.Assumptions = append(rec.Assumptions, a)
		out.RiskNotes = append(out.RiskNotes, a.RiskNote())
	}
	out.Assumptions = rec.Assumptions
	if err := e.deps.Store.Save(ctx, rec); err != nil {
		return Outcome{}, fmt.Errorf("clarify: save assumptions: %w", err)
	}
	out.Request = rec.ClarificationRequest
	err := e.deps.Bus.Publish(ctx, bus.Event{Type: bus.TypeClarificationRequested, Subject: run.ID, Data: map[string]any{
		"clarificationId": rec.ID, "runId": run.ID, "projectId": run.ProjectID,
		"ticketRef": run.TicketRef, "questionCount": len(qs),
	}})
	if err != nil {
		e.failed(&out, "bus", err)
	}
	return out, nil
}

// guess asks the model for its best answer. Any failure yields the explicit
// "unknown" assumption: the RISK note still names the question.
func (e *Engine) guess(ctx context.Context, run common.Run, stage common.StageID, q common.ClarificationQuestion) string {
	if e.deps.Models == nil {
		return unknownAssumption
	}
	prompt := "Question: " + q.Text
	if q.Why != "" {
		prompt += "\nWhy it is needed: " + q.Why
	}
	resp, err := e.deps.Models.Complete(ctx, common.ModelRequest{
		Logical: AssumeModel, System: assumeSystem, MaxTokens: 120, RunID: run.ID, Stage: stage,
		Messages: []common.ModelMessage{{Role: "user", Content: prompt}},
	})
	if err != nil {
		e.logger.Warn().Err(err).Msg("clarify: best guess unavailable")
		return unknownAssumption
	}
	if t := strings.TrimSpace(resp.Text); t != "" {
		return t
	}
	return unknownAssumption
}
