package fakes

import (
	"context"
	"fmt"
	"slices"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Clarify keeps requests in memory. A question whose text was scripted with
// Known counts as answered from MEMORY.
type Clarify struct {
	base
	known    map[string]string
	requests map[string]*common.ClarificationRequest
}

var _ ports.Clarify = (*Clarify)(nil)

// NewClarify returns a Clarify that knows no answers.
func NewClarify() *Clarify {
	return &Clarify{known: map[string]string{}, requests: map[string]*common.ClarificationRequest{}}
}

// Known scripts the MEMORY answer for a question text.
func (f *Clarify) Known(question, answer string) *Clarify {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.known[question] = answer
	return f
}

func cloneRequest(r common.ClarificationRequest) common.ClarificationRequest {
	r.Questions = slices.Clone(r.Questions)
	r.Answers = slices.Clone(r.Answers)
	return r
}

// Request implements ports.Clarify.
func (f *Clarify) Request(_ context.Context, run common.Run, stage common.StageID, questions []common.ClarificationQuestion) (common.ClarificationRequest, error) {
	unlock, err := f.begin("Request", run.ID, string(stage))
	if err != nil {
		return common.ClarificationRequest{}, err
	}
	defer unlock()
	req := common.ClarificationRequest{
		ID: f.id(), RunID: run.ID, Stage: stage, Questions: slices.Clone(questions),
		Status: common.ClarificationStatusOpen,
	}
	for _, q := range questions {
		if a, ok := f.known[q.Text]; ok {
			req.Answers = append(req.Answers, common.ClarificationAnswer{N: q.N, Text: a})
		}
	}
	f.requests[req.ID] = &req
	if len(questions) > 0 && len(req.Answers) == len(questions) {
		req.Status = common.ClarificationStatusAnswered
		return cloneRequest(req), nil
	}
	return cloneRequest(req), ports.ErrAwaiting
}

// Answer implements ports.Clarify.
func (f *Clarify) Answer(_ context.Context, id string, n int, text, actor string) (common.ClarificationRequest, error) {
	unlock, err := f.begin("Answer", id, fmt.Sprint(n), actor)
	if err != nil {
		return common.ClarificationRequest{}, err
	}
	defer unlock()
	req, ok := f.requests[id]
	if !ok {
		return common.ClarificationRequest{}, fmt.Errorf("%w: clarification %s", ports.ErrNotFound, id)
	}
	if !slices.ContainsFunc(req.Questions, func(q common.ClarificationQuestion) bool { return q.N == n }) {
		return common.ClarificationRequest{}, fmt.Errorf("%w: no question %d in %s", ports.ErrInvalid, n, id)
	}
	replaced := false
	for i := range req.Answers {
		if req.Answers[i].N == n {
			req.Answers[i].Text = text
			replaced = true
		}
	}
	if !replaced {
		req.Answers = append(req.Answers, common.ClarificationAnswer{N: n, Text: text})
	}
	if len(req.Answers) == len(req.Questions) {
		req.Status = common.ClarificationStatusAnswered
	}
	return cloneRequest(*req), nil
}
