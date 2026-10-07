package clarify

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/rs/zerolog"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
	qalog "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

// Deps are the collaborators of an Engine.
type Deps struct {
	// Store, Bus, Runs, Memory and Kicker are required.
	Store  Store
	Bus    bus.Publisher
	Runs   ports.Runs
	Memory ports.Memory
	Kicker RunKicker
	// Tracker receives the numbered comment. Without it nothing is written to
	// the tracker and the jira channel is not recorded.
	Tracker ports.Tracker
	// Notifier sends the Slack and Teams message. Without it no message goes out.
	Notifier ports.Notifier
	// Models embeds questions for the MEMORY lookup and guesses the assumptions
	// of assume mode. Without it questions match by their text and an
	// assumption is "unknown".
	Models ports.Models
	// Config supplies clarification.mode and clarification.ttlHours. Without it
	// the defaults (ask, 72) apply.
	Config ports.ConfigReader
}

// Options tune an Engine.
type Options struct {
	// Clock stamps expiry times; the real clock when nil.
	Clock clock.Clock
	// NewID makes clarification ids; ULIDs when nil.
	NewID func() string
	// Logger receives delivery warnings; it must redact like pkg/util/log.
	Logger *zerolog.Logger
}

// Engine is the clarification engine. All methods are safe for concurrent use;
// the engine serializes its read-modify-write cycles, and a Store shared by
// several processes must make Save atomic.
type Engine struct {
	deps   Deps
	clock  clock.Clock
	newID  func() string
	logger zerolog.Logger
	mu     sync.Mutex
}

// New builds an Engine and reports every missing required collaborator.
func New(deps Deps, opts Options) (*Engine, error) {
	var missing []string
	if deps.Store == nil {
		missing = append(missing, "Store")
	}
	if deps.Bus == nil {
		missing = append(missing, "Bus")
	}
	if deps.Runs == nil {
		missing = append(missing, "Runs")
	}
	if deps.Memory == nil {
		missing = append(missing, "Memory")
	}
	if deps.Kicker == nil {
		missing = append(missing, "Kicker")
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("%w: clarify.Deps missing %v", ports.ErrInvalid, missing)
	}
	e := &Engine{deps: deps, clock: opts.Clock, newID: opts.NewID}
	if e.clock == nil {
		e.clock = clock.Real{}
	}
	if e.newID == nil {
		e.newID = ids.New
	}
	if opts.Logger != nil {
		e.logger = *opts.Logger
	} else {
		e.logger = qalog.New("qa-worker", "clarify")
	}
	return e, nil
}

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ports.ErrInvalid, fmt.Sprintf(format, args...))
}

type settings struct {
	mode common.ClarificationMode
	ttl  time.Duration
}

func (e *Engine) settings(ctx context.Context, projectID string) (settings, error) {
	s := settings{mode: common.ClarificationModeAsk, ttl: DefaultTTLHours * time.Hour}
	if e.deps.Config == nil {
		return s, nil
	}
	cfg, _, err := e.deps.Config.Effective(ctx, projectID)
	if err != nil {
		return s, fmt.Errorf("clarify: read project config: %w", err)
	}
	if c := cfg.Clarification; c != nil {
		if c.Mode.Valid() {
			s.mode = c.Mode
		}
		if c.TTLHours > 0 {
			s.ttl = time.Duration(c.TTLHours) * time.Hour
		}
	}
	return s, nil
}

func validateAsk(run common.Run, stage common.StageID, qs []common.ClarificationQuestion) ([]common.ClarificationQuestion, error) {
	switch {
	case run.ID == "" || run.ProjectID == "":
		return nil, invalid("run needs an id and a project id")
	case stage == "":
		return nil, invalid("stage is required")
	case len(qs) == 0:
		return nil, invalid("at least one question is required")
	}
	out := slices.Clone(qs)
	seen := map[int]bool{}
	for i := range out {
		if strings.TrimSpace(out[i].Text) == "" {
			return nil, invalid("question %d has no text", i+1)
		}
		if out[i].N == 0 {
			out[i].N = i + 1
		}
		if out[i].N < 1 || seen[out[i].N] {
			return nil, invalid("question number %d is not unique and positive", out[i].N)
		}
		seen[out[i].N] = true
	}
	return out, nil
}

// Ask is the engine behind Request. It answers what MEMORY knows, then either
// opens a request and returns ErrAwaiting (mode ask) or records assumptions and
// returns nil (mode assume_and_flag). When MEMORY answers every question no row
// is created and the error is nil.
func (e *Engine) Ask(ctx context.Context, run common.Run, stage common.StageID, questions []common.ClarificationQuestion) (Outcome, error) {
	qs, err := validateAsk(run, stage, questions)
	if err != nil {
		return Outcome{}, err
	}
	set, err := e.settings(ctx, run.ProjectID)
	if err != nil {
		return Outcome{}, err
	}
	hits, rest := e.lookup(ctx, run.ProjectID, qs)
	if len(rest) == 0 {
		return Outcome{MemoryHits: hits, Request: common.ClarificationRequest{
			RunID: run.ID, Stage: stage, Questions: qs, Answers: answersOf(hits), Status: common.ClarificationStatusAnswered,
		}}, nil
	}

	e.mu.Lock()
	defer e.mu.Unlock()
	if set.mode == common.ClarificationModeAssumeAndFlag {
		return e.assume(ctx, run, stage, rest, hits)
	}
	prior, found, err := e.deps.Store.FindOpen(ctx, run.ID, stage)
	if err != nil {
		return Outcome{}, fmt.Errorf("clarify: find open request: %w", err)
	}
	if found {
		if coveredBy(prior.Questions, rest) {
			return Outcome{Request: prior.ClarificationRequest, Awaiting: true, MemoryHits: hits},
				fmt.Errorf("%w: clarification %s", ports.ErrAwaiting, prior.ID)
		}
		prior.Status = common.ClarificationStatusExpired
		if err := e.deps.Store.Save(ctx, prior); err != nil {
			return Outcome{}, fmt.Errorf("clarify: close superseded request %s: %w", prior.ID, err)
		}
	}
	return e.open(ctx, run, stage, rest, hits, set.ttl)
}

func answersOf(hits []MemoryHit) []common.ClarificationAnswer {
	var out []common.ClarificationAnswer
	for _, h := range hits {
		out = append(out, common.ClarificationAnswer{N: h.N, Text: h.Answer})
	}
	return out
}

// coveredBy reports whether every question in asked is already on the open
// request. A MEMORY hit on a retry can leave fewer questions than the stored
// request holds; the stored request is still the one a person answers.
func coveredBy(stored, asked []common.ClarificationQuestion) bool {
	for _, q := range asked {
		if !slices.ContainsFunc(stored, func(s common.ClarificationQuestion) bool { return s.Text == q.Text }) {
			return false
		}
	}
	return true
}

func (e *Engine) open(ctx context.Context, run common.Run, stage common.StageID, qs []common.ClarificationQuestion, hits []MemoryHit, ttl time.Duration) (Outcome, error) {
	now := e.clock.Now()
	exp := common.NewTimestamp(now.Add(ttl))
	rec := Record{
		ClarificationRequest: common.ClarificationRequest{
			ID: e.newID(), RunID: run.ID, Stage: stage, Questions: qs,
			Status: common.ClarificationStatusOpen, Channels: []string{ChannelConsole}, ExpiresAt: &exp,
		},
		ProjectID: run.ProjectID, TicketRef: run.TicketRef, CreatedAt: now.UTC(),
	}
	if err := e.deps.Store.Save(ctx, rec); err != nil {
		return Outcome{}, fmt.Errorf("clarify: save request: %w", err)
	}
	out := Outcome{Awaiting: true, MemoryHits: hits}
	e.deliver(ctx, &rec, &out)
	if err := e.deps.Store.Save(ctx, rec); err != nil {
		return out, fmt.Errorf("clarify: save delivery state: %w", err)
	}
	out.Request = rec.ClarificationRequest
	return out, fmt.Errorf("%w: clarification %s", ports.ErrAwaiting, rec.ID)
}

// deliver writes the tracker comment, sends the notifier message and publishes
// clarification.requested. A failing channel is recorded in out and never stops
// the run from parking: the row is already stored and the console shows it.
func (e *Engine) deliver(ctx context.Context, rec *Record, out *Outcome) {
	if e.deps.Tracker != nil && rec.TicketRef != "" {
		body, err := renderComment("requested", rec.Questions, rec.ExpiresAt)
		if err == nil {
			rec.CommentID, err = e.deps.Tracker.UpsertComment(ctx, rec.TicketRef, marker(rec.ID), body)
		}
		if err != nil {
			e.failed(out, ChannelJira, err)
		} else {
			rec.Channels = append(rec.Channels, ChannelJira)
		}
	}
	if e.deps.Notifier != nil {
		err := e.deps.Notifier.Send(ctx, rec.ProjectID, EventRequested, map[string]any{
			"clarificationId": rec.ID, "runId": rec.RunID, "ticketRef": rec.TicketRef, "questionCount": len(rec.Questions),
		})
		if err != nil {
			e.failed(out, ChannelSlack, err)
		} else {
			rec.Channels = append(rec.Channels, ChannelSlack)
		}
	}
	err := e.deps.Bus.Publish(ctx, bus.Event{Type: bus.TypeClarificationRequested, Subject: rec.RunID, Data: map[string]any{
		"clarificationId": rec.ID, "runId": rec.RunID, "projectId": rec.ProjectID,
		"ticketRef": rec.TicketRef, "questionCount": len(rec.Questions),
	}})
	if err != nil {
		e.failed(out, "bus", err)
	}
}

func (e *Engine) failed(out *Outcome, channel string, err error) {
	out.DeliveryErrors = append(out.DeliveryErrors, channel)
	e.logger.Warn().Err(err).Str("channel", channel).Msg("clarify: delivery failed")
}

// Answer stores the answer to question n of clarification id. It writes a
// qa_answers MEMORY entry of confidence 1.0, publishes clarification.answered
// and, when the last question is answered, resumes the run at the stage that
// asked, exactly once. An unknown id returns ErrNotFound, an unknown n or an
// empty text ErrInvalid, and a request that is expired or assumed
// ErrInvalidState.
func (e *Engine) Answer(ctx context.Context, id string, n int, text, actor string) (common.ClarificationRequest, error) {
	if strings.TrimSpace(text) == "" {
		return common.ClarificationRequest{}, invalid("answer %d has no text", n)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	rec, err := e.deps.Store.Get(ctx, id)
	if err != nil {
		return common.ClarificationRequest{}, err
	}
	qi := slices.IndexFunc(rec.Questions, func(q common.ClarificationQuestion) bool { return q.N == n })
	if qi < 0 {
		return common.ClarificationRequest{}, invalid("no question %d in clarification %s", n, id)
	}
	if rec.Status == common.ClarificationStatusExpired || rec.Status == common.ClarificationStatusAssumed {
		return common.ClarificationRequest{}, fmt.Errorf("%w: clarification %s is %s", ports.ErrInvalidState, id, rec.Status)
	}
	ans := common.ClarificationAnswer{N: n, Text: strings.TrimSpace(text)}
	if ai := slices.IndexFunc(rec.Answers, func(a common.ClarificationAnswer) bool { return a.N == n }); ai >= 0 {
		rec.Answers[ai] = ans
	} else {
		rec.Answers = append(rec.Answers, ans)
	}
	if len(rec.Answers) == len(rec.Questions) {
		rec.Status = common.ClarificationStatusAnswered
	}
	if err := e.deps.Store.Save(ctx, rec); err != nil {
		return common.ClarificationRequest{}, fmt.Errorf("clarify: save answer: %w", err)
	}
	if _, err := e.deps.Memory.AnswerFromClarification(ctx, rec.ProjectID, rec.Questions[qi], ans); err != nil {
		return rec.ClarificationRequest, fmt.Errorf("clarify: write MEMORY answer: %w", err)
	}
	err = e.deps.Bus.Publish(ctx, bus.Event{Type: bus.TypeClarificationAnswered, Subject: rec.RunID, Data: map[string]any{
		"clarificationId": rec.ID, "runId": rec.RunID, "n": n, "actor": actor,
	}})
	if err != nil {
		return rec.ClarificationRequest, fmt.Errorf("clarify: publish answered: %w", err)
	}
	if rec.Status == common.ClarificationStatusAnswered && !rec.Resumed {
		if err := e.resume(ctx, &rec); err != nil {
			return rec.ClarificationRequest, err
		}
	}
	return rec.ClarificationRequest, nil
}

// resume continues the run once. A run that is no longer awaiting (cancelled,
// or resumed by another path) answers ErrConflict; the request is then marked
// resumed so the call is not retried forever.
func (e *Engine) resume(ctx context.Context, rec *Record) error {
	_, err := e.deps.Runs.Resume(ctx, rec.RunID, rec.Stage)
	if err != nil && !errors.Is(err, ports.ErrConflict) {
		return fmt.Errorf("clarify: resume run %s: %w", rec.RunID, err)
	}
	rec.Resumed = true
	if err := e.deps.Store.Save(ctx, *rec); err != nil {
		return fmt.Errorf("clarify: save resumed state: %w", err)
	}
	return nil
}

// Expire sweeps the open requests whose expires_at has passed. Each becomes
// expired, the tracker gets a comment that lists the unanswered questions, and
// the run is kicked back (run.kicked_back is published for the poller and the
// notifier). It returns the expired requests. A failing request does not stop
// the sweep; the errors come back joined.
func (e *Engine) Expire(ctx context.Context) ([]common.ClarificationRequest, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	due, err := e.deps.Store.ListExpired(ctx, e.clock.Now())
	if err != nil {
		return nil, fmt.Errorf("clarify: list expired: %w", err)
	}
	var done []common.ClarificationRequest
	var errs []error
	for _, rec := range due {
		if err := e.expire(ctx, &rec); err != nil {
			errs = append(errs, err)
			continue
		}
		done = append(done, rec.ClarificationRequest)
	}
	return done, errors.Join(errs...)
}

func unanswered(rec Record) []common.ClarificationQuestion {
	var out []common.ClarificationQuestion
	for _, q := range rec.Questions {
		if !slices.ContainsFunc(rec.Answers, func(a common.ClarificationAnswer) bool { return a.N == q.N }) {
			out = append(out, q)
		}
	}
	return out
}

func (e *Engine) expire(ctx context.Context, rec *Record) error {
	open := unanswered(*rec)
	rec.Status = common.ClarificationStatusExpired
	if err := e.deps.Store.Save(ctx, *rec); err != nil {
		return fmt.Errorf("clarify: expire %s: %w", rec.ID, err)
	}
	if e.deps.Tracker != nil && rec.TicketRef != "" {
		body, err := renderComment("expired", open, nil)
		if err == nil {
			_, err = e.deps.Tracker.UpsertComment(ctx, rec.TicketRef, marker(rec.ID), body)
		}
		if err != nil {
			e.logger.Warn().Err(err).Str("clarification_id", rec.ID).Msg("clarify: expiry comment failed")
		}
	}
	if err := e.deps.Kicker.KickBack(ctx, rec.ProjectID, rec.RunID, ReasonExpired); err != nil {
		return fmt.Errorf("clarify: kick back run %s: %w", rec.RunID, err)
	}
	missing := make([]string, 0, len(open))
	for _, q := range open {
		missing = append(missing, q.Text)
	}
	err := e.deps.Bus.Publish(ctx, bus.Event{Type: bus.TypeRunKickedBack, Subject: rec.RunID, Data: map[string]any{
		"runId": rec.RunID, "projectId": rec.ProjectID, "ticketRef": rec.TicketRef, "reason": ReasonExpired, "missing": missing,
	}})
	if err != nil {
		return fmt.Errorf("clarify: publish kicked_back for %s: %w", rec.RunID, err)
	}
	return nil
}

// Assumptions returns every assumption recorded for run, in the order they were
// made. The verdict engine takes them as Input.Assumptions, which makes the
// overall result RISK.
func (e *Engine) Assumptions(ctx context.Context, runID string) ([]Assumption, error) {
	recs, err := e.deps.Store.ListByRun(ctx, runID)
	if err != nil {
		return nil, fmt.Errorf("clarify: list run %s: %w", runID, err)
	}
	var out []Assumption
	for _, r := range recs {
		if r.Status == common.ClarificationStatusAssumed {
			out = append(out, r.Assumptions...)
		}
	}
	return out, nil
}

// RiskNotes returns the RISK line of every assumption of run.
func (e *Engine) RiskNotes(ctx context.Context, runID string) ([]string, error) {
	as, err := e.Assumptions(ctx, runID)
	if err != nil {
		return nil, err
	}
	notes := make([]string, 0, len(as))
	for _, a := range as {
		notes = append(notes, a.RiskNote())
	}
	return notes, nil
}
