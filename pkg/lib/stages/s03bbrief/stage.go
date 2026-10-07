// Package s03bbrief is stage S03b: a budgeted, read-only research worker reads
// the whole repository at the run's ref and writes the CodeBrief the planner,
// the reuse engine and the console rely on. The loop and the brief types are
// in pkg/lib/brief; this package wires them to the run.
package s03bbrief

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/brief"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
	s03bprompt "bitbucket.org/ttec-digital-ip/hos-forgeqa/skills/roles/qa/s03b"
)

// BundleName is the bundle file of the brief.
const BundleName = "03b-code-brief.json"

// Skip reasons.
const (
	ReasonDisabled   = "brief_disabled"
	ReasonKickedBack = "pr_ticket_kicked_back"
)

// DefaultImage is the sandbox image of the researcher: ripgrep and the
// repository tooling, no network.
const DefaultImage = "skill-base"

const memoryTokens = 6000

// RepoRef says which repository and ref the sandbox holds.
type RepoRef struct {
	URL string
	Ref string
}

// Options wire the stage. Only Store is required.
type Options struct {
	// Store persists qa_code_briefs.
	Store brief.Store
	// Researcher decides the next step of the loop. Nil builds a
	// brief.ModelResearcher over the run's Models port and the embedded prompt.
	Researcher brief.Researcher
	// Enabled reports brief.enabled of a project. common.BriefConfig has no such
	// key yet, so the composition root supplies it. Nil means enabled.
	Enabled func(ctx context.Context, projectID string) (bool, error)
	// Repo returns the repository and ref to clone. Nil takes the ticket's
	// forgeRepo and the run's commit, else its branch.
	Repo func(ctx context.Context, rc *pipeline.RunContext) (RepoRef, error)
	// Image is the sandbox image; empty means DefaultImage.
	Image string
	// Limits overrides the project's brief.* settings; zero fields keep them.
	Limits brief.Limits
	// Clock times the loop; nil means the wall clock.
	Clock clock.Clock
}

// Output is the S03b stage document: the brief, plus the clarification the
// blocking unknowns opened.
type Output struct {
	brief.Brief
	// ClarificationID names the request opened for the blocking unknowns.
	ClarificationID string `json:"clarificationId,omitempty"`
}

// Stage is stage S03b. It implements pipeline.Stage.
type Stage struct{ opts Options }

var _ pipeline.Stage = (*Stage)(nil)

// New returns the S03b stage.
func New(opts Options) (*Stage, error) {
	if opts.Store == nil {
		return nil, errors.New("s03bbrief: a brief store is required")
	}
	return &Stage{opts: opts}, nil
}

// ID implements pipeline.Stage.
func (*Stage) ID() common.StageID { return common.StageS03b }

// Run implements pipeline.Stage. It never parks the run: the blocking unknowns
// go to the clarification port and S06 owns the wait for the answers. A run
// that retries the stage after the brief was stored reuses it instead of
// researching again.
func (s *Stage) Run(ctx context.Context, rc *pipeline.RunContext) (pipeline.StageOutput, error) {
	run := rc.Run
	if rc.Ticket == nil {
		return pipeline.StageOutput{}, fmt.Errorf("s03bbrief: run %s has no normalized ticket", run.ID)
	}
	if reason, err := s.skip(ctx, rc); err != nil {
		return pipeline.StageOutput{}, err
	} else if reason != "" {
		rc.Logger.Info().Str("reason", reason).Msg("s03b skipped")
		return pipeline.StageOutput{Status: common.StageStatusSkipped, Reason: reason}, nil
	}

	b, usage, err := s.obtain(ctx, rc)
	if err != nil {
		return pipeline.StageOutput{}, err
	}
	out := Output{Brief: b}
	if out.ClarificationID, err = s.clarify(ctx, rc, b); err != nil {
		return pipeline.StageOutput{CostUSDMicros: usage.CostUSDMicros}, err
	}
	if rc.Adapters.BundleWriter != nil {
		raw, err := json.Marshal(out)
		if err != nil {
			return pipeline.StageOutput{}, fmt.Errorf("s03bbrief: marshal brief: %w", err)
		}
		if _, err := rc.Adapters.BundleWriter.PutStage(ctx, run.ID, BundleName, raw); err != nil {
			return pipeline.StageOutput{}, fmt.Errorf("s03bbrief: write %s: %w", BundleName, err)
		}
	}
	rc.Logger.Info().Int("entry_points", len(b.EntryPoints)).Int("workflows", len(b.Workflows)).
		Int("unknowns", len(b.Unknowns)).Bool("truncated", b.Truncated).Bool("integrity_note", b.IntegrityNote != "").
		Int("tokens", b.Tokens).Int64("wall_ms", b.WallMs).Msg("s03b code brief written")
	return pipeline.StageOutput{Output: out, CostUSDMicros: usage.CostUSDMicros}, nil
}

// skip returns why the stage has nothing to do, or "".
func (s *Stage) skip(ctx context.Context, rc *pipeline.RunContext) (string, error) {
	if s.opts.Enabled != nil {
		on, err := s.opts.Enabled(ctx, rc.Run.ProjectID)
		if err != nil {
			return "", fmt.Errorf("s03bbrief: brief.enabled: %w", err)
		}
		if !on {
			return ReasonDisabled, nil
		}
	}
	if rc.Ticket.Source == common.TicketSourcePr {
		if _, ok := rc.Output(common.StageS01); !ok {
			return ReasonKickedBack, nil
		}
	}
	return "", nil
}

// obtain returns the stored brief of the run, or researches a new one.
func (s *Stage) obtain(ctx context.Context, rc *pipeline.RunContext) (brief.Brief, brief.Usage, error) {
	run := rc.Run
	stored, err := s.opts.Store.ByRun(ctx, run.ProjectID, run.ID)
	if err != nil {
		return brief.Brief{}, brief.Usage{}, fmt.Errorf("s03bbrief: stored brief: %w", err)
	}
	if stored != nil {
		rc.Logger.Info().Msg("s03b reuses the stored brief")
		return *stored, brief.Usage{}, nil
	}
	res, err := s.research(ctx, rc)
	if err != nil {
		return brief.Brief{}, res.Usage, err
	}
	if err := s.opts.Store.Save(ctx, run.ProjectID, run.ID, res.Brief, res.Usage); err != nil {
		return brief.Brief{}, res.Usage, err
	}
	if rc.Ledger != nil {
		err := rc.Ledger.Append(ctx, common.LedgerEntry{
			ProjectID: run.ProjectID, RunID: run.ID, Kind: "tool", Stage: common.StageS03b, Model: brief.ModelLogical,
			TicketRef: run.TicketRef, TokensIn: res.Usage.TokensIn, TokensOut: res.Usage.TokensOut, WallMs: res.Wall.Milliseconds(),
		})
		if err != nil {
			return brief.Brief{}, res.Usage, fmt.Errorf("s03bbrief: ledger: %w", err)
		}
	}
	return res.Brief, res.Usage, nil
}

func (s *Stage) research(ctx context.Context, rc *pipeline.RunContext) (brief.Result, error) {
	run, ad := rc.Run, rc.Adapters
	if ad.Sandbox == nil {
		return brief.Result{}, errors.New("s03bbrief: no sandbox port")
	}
	researcher := s.opts.Researcher
	if researcher == nil {
		if ad.Models == nil {
			return brief.Result{}, errors.New("s03bbrief: no model router")
		}
		researcher = brief.ModelResearcher{Models: ad.Models, Prompt: s03bprompt.Prompt}
	}
	repo, err := s.repo(ctx, rc)
	if err != nil {
		return brief.Result{}, fmt.Errorf("s03bbrief: repository: %w", err)
	}
	limits := s.limits(rc)
	image := s.opts.Image
	if image == "" {
		image = DefaultImage
	}
	sess, err := ad.Sandbox.Start(ctx, common.SandboxSpec{
		Image: image, RepoURL: repo.URL, Ref: repo.Ref, ReadOnly: true, TimeoutMin: limits.MaxMinutes + 2,
	})
	if err != nil {
		return brief.Result{}, fmt.Errorf("s03bbrief: start sandbox: %w", err)
	}
	defer func() {
		if cerr := sess.Close(context.WithoutCancel(ctx)); cerr != nil {
			rc.Logger.Warn().Err(cerr).Msg("s03b sandbox close failed")
		}
	}()

	tools := &brief.Toolbox{Session: sess, Index: ad.CodeIndex, Memory: ad.Memory, ProjectID: run.ProjectID}
	if rc.Project != nil {
		tools.OpenAPI = rc.Project.OpenAPI
	}
	w := &brief.Worker{
		Researcher: researcher, Tools: tools, Limits: limits, Clock: s.opts.Clock,
		Logger: rc.Logger.With().Str("module", "brief").Logger(),
	}
	memory, err := s.memory(ctx, rc)
	if err != nil {
		return brief.Result{}, err
	}
	res, err := w.Run(ctx, brief.Task{RunID: run.ID, ProjectID: run.ProjectID, Ticket: *rc.Ticket, Memory: memory})
	if err != nil {
		return res, fmt.Errorf("s03bbrief: %w", err)
	}
	return res, nil
}

func (s *Stage) repo(ctx context.Context, rc *pipeline.RunContext) (RepoRef, error) {
	if s.opts.Repo != nil {
		return s.opts.Repo(ctx, rc)
	}
	var r RepoRef
	if rc.Ticket.ForgeRepo != nil {
		r.URL = *rc.Ticket.ForgeRepo
	}
	if ref := rc.Run.Ref; ref != nil {
		if r.Ref = ref.Commit; r.Ref == "" {
			r.Ref = ref.Branch
		}
	}
	return r, nil
}

func (s *Stage) limits(rc *pipeline.RunContext) brief.Limits {
	var cfg *common.BriefConfig
	if rc.Project != nil {
		cfg = rc.Project.Brief
	}
	l := brief.LimitsFrom(cfg)
	o := s.opts.Limits
	if o.MaxTokens > 0 {
		l.MaxTokens = o.MaxTokens
	}
	if o.MaxMinutes > 0 {
		l.MaxMinutes = o.MaxMinutes
	}
	if o.MaxToolCalls > 0 {
		l.MaxToolCalls = o.MaxToolCalls
	}
	return l
}

func (s *Stage) memory(ctx context.Context, rc *pipeline.RunContext) ([]common.MemoryEntry, error) {
	if len(rc.Memory) > 0 || rc.Adapters.Memory == nil {
		return rc.Memory, nil
	}
	m, err := rc.Adapters.Memory.View(ctx, rc.Run.ProjectID, nil, memoryTokens)
	if err != nil {
		return nil, fmt.Errorf("s03bbrief: memory: %w", err)
	}
	return m, nil
}

// clarify opens a clarification request for the unknowns that block a step and
// returns its id. The port answers ErrAwaiting for an open request; the stage
// carries on, S06 waits.
func (s *Stage) clarify(ctx context.Context, rc *pipeline.RunContext, b brief.Brief) (string, error) {
	blocking := b.BlockingQuestions()
	if len(blocking) == 0 {
		return "", nil
	}
	if rc.Adapters.Clarify == nil {
		rc.Logger.Warn().Int("questions", len(blocking)).Msg("s03b has blocking unknowns and no clarification port")
		return "", nil
	}
	qs := make([]common.ClarificationQuestion, len(blocking))
	for i, q := range blocking {
		qs[i] = common.ClarificationQuestion{N: i + 1, Text: q.Text, Why: q.Why, Blocks: q.Blocks}
	}
	req, err := rc.Adapters.Clarify.Request(ctx, *rc.Run, common.StageS03b, qs)
	if err != nil && !errors.Is(err, ports.ErrAwaiting) {
		return "", fmt.Errorf("s03bbrief: clarification: %w", err)
	}
	return req.ID, nil
}
