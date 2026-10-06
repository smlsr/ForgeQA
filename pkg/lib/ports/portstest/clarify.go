package portstest

import (
	"errors"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// ClarifySuite runs the Clarify conformance cases.
func ClarifySuite(t T, newClarify func() ports.Clarify) {
	t.Helper()
	qs := []common.ClarificationQuestion{{N: 1, Text: "How do I start the service locally?"}}
	request := func(t T, c ports.Clarify) common.ClarificationRequest {
		t.Helper()
		req, err := c.Request(ctx(), sampleRun(), common.StageS06, qs)
		if err != nil && !errors.Is(err, ports.ErrAwaiting) {
			t.Fatalf("Request: unexpected error: %v", err)
		}
		if req.ID == "" {
			t.Fatalf("Request returned no id")
		}
		if err == nil && req.Status != common.ClarificationStatusAnswered {
			t.Fatalf("Request returned nil error with status %q, want answered (a MEMORY hit)", req.Status)
		}
		if err != nil && req.Status != common.ClarificationStatusOpen {
			t.Fatalf("Request returned ErrAwaiting with status %q, want open", req.Status)
		}
		return req
	}
	run(t, "request_is_open_with_awaiting_or_answered_from_memory", func(t T) {
		req := request(t, newClarify())
		if len(req.Questions) != 1 || req.Stage != common.StageS06 {
			t.Errorf("request = %+v", req)
		}
	})
	run(t, "the_last_answer_closes_the_request", func(t T) {
		c := newClarify()
		req := request(t, c)
		if req.Status == common.ClarificationStatusAnswered {
			return
		}
		got, err := c.Answer(ctx(), req.ID, 1, "make run", "alice")
		fatalIf(t, err, "Answer")
		if got.Status != common.ClarificationStatusAnswered || len(got.Answers) != 1 || got.Answers[0].Text != "make run" {
			t.Errorf("after the answer: %+v", got)
		}
	})
	run(t, "answering_an_unknown_question_number_is_invalid", func(t T) {
		c := newClarify()
		req := request(t, c)
		if req.Status == common.ClarificationStatusAnswered {
			return
		}
		_, err := c.Answer(ctx(), req.ID, 9, "x", "alice")
		wantErr(t, err, ports.ErrInvalid, "Answer(n=9)")
	})
	run(t, "answering_an_unknown_request_is_not_found", func(t T) {
		_, err := newClarify().Answer(ctx(), "01NONE", 1, "x", "alice")
		wantErr(t, err, ports.ErrNotFound, "Answer(unknown)")
	})
}
