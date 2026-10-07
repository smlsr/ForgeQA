package clarifications

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

// Errors the service returns for a refused answer or decision. A missing or
// foreign clarification is ports.ErrNotFound.
var (
	// ErrUnknownQuestion means the request has no question with that number.
	ErrUnknownQuestion = errors.New("clarifications: unknown question")
	// ErrNotOpen means the request is answered, assumed or expired.
	ErrNotOpen = errors.New("clarifications: request is not open")
	// ErrAlreadyAnswered means that question number already has an answer.
	ErrAlreadyAnswered = errors.New("clarifications: question already answered")
	// ErrEmpty means the answer text is blank.
	ErrEmpty = errors.New("clarifications: answer text is empty")
)

// DefaultAssumption is recorded for a question that has no scripted assumption.
const DefaultAssumption = "No answer to question %d; the run proceeds on the most conservative reading and the result is flagged for review."

// Service is the clarification logic the handlers and the other answer
// surfaces (the Jira comment of C-007, the CLI) share. It is the seam over
// pkg/lib/clarify (W-015): a store of requests, the MEMORY write, the run
// resume and the bus events.
type Service struct {
	// Store holds the requests.
	Store Store
	// Memory receives every answer as an active qa_answers entry.
	Memory ports.Memory
	// Runs resumes the parked run and reports its status.
	Runs ports.Runs
	// Bus carries clarification.answered and run.resumed.
	Bus bus.Publisher
	// Clock stamps answers; the wall clock when nil.
	Clock clock.Clock
	// Mode returns clarification.mode of a project; ask when nil.
	Mode func(ctx context.Context, projectID string) common.ClarificationMode
}

// Ready reports whether every collaborator is set.
func (s *Service) Ready() bool {
	return s != nil && s.Store != nil && s.Memory != nil && s.Runs != nil && s.Bus != nil
}

func (s *Service) now() common.Timestamp {
	if s.Clock == nil {
		return common.Now()
	}
	return common.NewTimestamp(s.Clock.Now())
}

func (s *Service) mode(ctx context.Context, projectID string) common.ClarificationMode {
	if s.Mode == nil {
		return common.ClarificationModeAsk
	}
	return s.Mode(ctx, projectID)
}

// Open records the questions an engine asked for run. In ask mode the request
// is open and the engine parks the run. In assume_and_flag mode it is stored as
// assumed with one assumption per question, flagged as a risk, and the run is
// left running. assumptions may script the assumption of a question by number.
func (s *Service) Open(ctx context.Context, run common.Run, stage common.StageID, questions []common.ClarificationQuestion, assumptions map[int]string) (Record, error) {
	if len(questions) == 0 {
		return Record{}, fmt.Errorf("%w: a clarification needs at least one question", ports.ErrInvalid)
	}
	rec := Record{
		ID: ids.New(), ProjectID: run.ProjectID, TicketRef: run.TicketRef, RunID: run.ID, Stage: stage,
		Questions: slices.Clone(questions), Status: common.ClarificationStatusOpen,
		Channels: []string{"console"}, CreatedAt: s.now().Time,
	}
	if s.mode(ctx, run.ProjectID) == common.ClarificationModeAssumeAndFlag {
		rec.Status, rec.Risk = common.ClarificationStatusAssumed, true
		for _, q := range questions {
			text, ok := assumptions[q.N]
			if !ok || strings.TrimSpace(text) == "" {
				text = fmt.Sprintf(DefaultAssumption, q.N)
			}
			rec.Assumptions = append(rec.Assumptions, text)
		}
	}
	if err := s.Store.Insert(ctx, rec); err != nil {
		return Record{}, err
	}
	return rec, nil
}

// Result is the outcome of an answer or an assumption.
type Result struct {
	Record Record
	// Resumed is true when this call moved the run out of awaiting.
	Resumed bool
}

// Answer stores the answer to question n of clarification id for projectID. It
// writes the answer to MEMORY, publishes clarification.answered and, when the
// questions that block steps are now all answered, resumes the run at the stage
// that asked. A bus or resume failure after the answer is stored is logged and
// does not undo the answer.
func (s *Service) Answer(ctx context.Context, projectID, id string, n int, text, actor string) (Result, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return Result{}, ErrEmpty
	}
	var before Record
	rec, err := s.Store.Update(ctx, id, func(r *Record) error {
		if r.ProjectID != projectID {
			return fmt.Errorf("%w: clarification %s", ports.ErrNotFound, id)
		}
		if r.Status != common.ClarificationStatusOpen {
			return fmt.Errorf("%w: status is %s", ErrNotOpen, r.Status)
		}
		q, ok := r.question(n)
		if !ok {
			return fmt.Errorf("%w: no question %d", ErrUnknownQuestion, n)
		}
		if r.answered(n) {
			return fmt.Errorf("%w: question %d", ErrAlreadyAnswered, n)
		}
		if _, err := s.Memory.AnswerFromClarification(ctx, r.ProjectID, q, common.ClarificationAnswer{N: n, Text: text}); err != nil {
			return fmt.Errorf("write answer to memory: %w", err)
		}
		before = r.clone()
		r.Answers = append(r.Answers, Answer{N: n, Text: text, Actor: actor, At: s.now().Time})
		if len(r.Answers) == len(r.Questions) {
			r.Status = common.ClarificationStatusAnswered
		}
		return nil
	})
	if err != nil {
		return Result{}, err
	}

	l := log.FromCtx(ctx)
	if perr := s.Bus.Publish(ctx, bus.Event{Type: bus.TypeClarificationAnswered, Data: map[string]any{
		"clarificationId": rec.ID, "runId": rec.RunID, "projectId": rec.ProjectID, "ticketRef": rec.TicketRef, "n": n, "actor": actor,
	}}); perr != nil {
		l.Error().Err(perr).Str("clarification_id", rec.ID).Msg("clarification_answered_publish_failed")
	}
	res := Result{Record: rec}
	if ready(rec) && !ready(before) {
		res.Resumed = s.resume(ctx, rec, actor)
	}
	return res, nil
}

// Assume closes an open clarification as assumed: the run goes on with the
// recorded assumptions and the request carries the risk flag. assumptions may
// be empty, in which case each question gets the default assumption.
func (s *Service) Assume(ctx context.Context, projectID, id, actor string, assumptions []string) (Result, error) {
	rec, err := s.Store.Update(ctx, id, func(r *Record) error {
		if r.ProjectID != projectID {
			return fmt.Errorf("%w: clarification %s", ports.ErrNotFound, id)
		}
		if r.Status != common.ClarificationStatusOpen {
			return fmt.Errorf("%w: status is %s", ErrNotOpen, r.Status)
		}
		list := cleanLines(assumptions)
		if len(list) == 0 {
			for _, q := range r.Questions {
				if !r.answered(q.N) {
					list = append(list, fmt.Sprintf(DefaultAssumption, q.N))
				}
			}
		}
		r.Status, r.Risk, r.Assumptions = common.ClarificationStatusAssumed, true, list
		return nil
	})
	if err != nil {
		return Result{}, err
	}
	return Result{Record: rec, Resumed: s.resume(ctx, rec, actor)}, nil
}

// ready reports whether the run can continue: every question that blocks steps
// has an answer, or, when no question names a step, any question has one.
func ready(r Record) bool {
	blocking := false
	for _, q := range r.Questions {
		if len(q.Blocks) == 0 {
			continue
		}
		blocking = true
		if !r.answered(q.N) {
			return false
		}
	}
	return blocking || len(r.Answers) > 0
}

// resume moves the run out of awaiting and publishes run.resumed. A run that is
// not awaiting (already resumed, finished, never parked) is left alone.
func (s *Service) resume(ctx context.Context, rec Record, actor string) bool {
	l := log.FromCtx(ctx)
	status, ok := s.runStatus(ctx, rec)
	if !ok || status != common.RunStatusAwaiting {
		return false
	}
	if _, err := s.Runs.Resume(ctx, rec.RunID, rec.Stage); err != nil {
		if !errors.Is(err, ports.ErrConflict) {
			l.Error().Err(err).Str("clarification_id", rec.ID).Str("run_id", rec.RunID).Msg("clarification_resume_failed")
		}
		return false
	}
	if err := s.Bus.Publish(ctx, bus.Event{Type: bus.TypeRunResumed, Data: map[string]any{
		"runId": rec.RunID, "fromStage": string(rec.Stage), "actor": actor, "projectId": rec.ProjectID,
	}}); err != nil {
		l.Error().Err(err).Str("run_id", rec.RunID).Msg("run_resumed_publish_failed")
	}
	return true
}

// runStatus finds the status of the run a clarification belongs to.
func (s *Service) runStatus(ctx context.Context, rec Record) (common.RunStatus, bool) {
	runs, err := s.Runs.History(ctx, rec.ProjectID, rec.TicketRef)
	if err != nil {
		l := log.FromCtx(ctx)
		l.Error().Err(err).Str("run_id", rec.RunID).Msg("clarification_run_lookup_failed")
		return "", false
	}
	for _, run := range runs {
		if run.ID == rec.RunID {
			return run.Status, true
		}
	}
	return "", false
}

func cleanLines(in []string) []string {
	var out []string
	for _, s := range in {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}
