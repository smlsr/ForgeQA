package scout

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
)

// Run is one persisted scout run, a row of qa_scout_runs.
type Run struct {
	ID        string
	ProjectID string
	SCM       common.ScmKind
	// Report is the JSON of the Report; it validates against schemas/scout-report.json.
	Report    json.RawMessage
	CreatedAt time.Time
}

// Store persists scout runs. DBStore writes qa_scout_runs.
type Store interface {
	SaveRun(ctx context.Context, run Run) error
}

// Proposer is the only write the nightly scout has on MEMORY: it adds entries with
// status proposed. ports.Memory satisfies it, and the narrow interface keeps the
// engine unable to confirm, retire or edit anything.
type Proposer interface {
	Propose(ctx context.Context, entry common.MemoryEntry) (common.MemoryEntry, error)
}

// Engine runs a scan for a project and records the outcome: it saves the run,
// proposes memory entries in nightly mode and announces scout.finished. It never
// applies a proposal; people apply them per line in the console.
type Engine struct {
	Store    Store
	Bus      bus.Publisher
	Proposer Proposer
	Clock    clock.Clock
	NewID    func() string
	Tables   *Tables
}

// Request asks for one scout run.
type Request struct {
	ProjectID  string
	Mode       Mode
	Repos      []Repo
	Full       bool
	TimeBudget time.Duration
	Existing   Existing
	// Config is the project's scout setting; a nightly run needs Config.Nightly.
	Config *common.ScoutConfig
}

// Result is what a run produced.
type Result struct {
	RunID  string
	Report Report
	// Proposed are the memory entries a nightly run stored with status proposed.
	Proposed []common.MemoryEntry
}

// Run scans, saves the run, and in nightly mode stores the memory proposals as
// proposed entries. It publishes scout.finished last, so a subscriber that sees
// the event can read the saved run. A nightly request for a project with
// scout.nightly off returns ErrNightlyDisabled before any scan.
func (e *Engine) Run(ctx context.Context, req Request) (Result, error) {
	if req.ProjectID == "" {
		return Result{}, fmt.Errorf("scout: project id is required")
	}
	mode := req.Mode
	if mode == "" {
		mode = ModeOnDemand
	}
	if mode == ModeNightly && (req.Config == nil || !req.Config.Nightly) {
		return Result{}, ErrNightlyDisabled
	}
	rep, err := Scan(ctx, req.ProjectID, req.Repos, Options{Mode: mode, Full: req.Full, TimeBudget: req.TimeBudget, Existing: req.Existing, Clock: e.Clock, Tables: e.Tables})
	if err != nil {
		return Result{}, err
	}
	res := Result{RunID: e.newID(), Report: rep}
	if e.Store != nil {
		raw, err := json.Marshal(rep)
		if err != nil {
			return res, fmt.Errorf("scout: encode report: %w", err)
		}
		run := Run{ID: res.RunID, ProjectID: req.ProjectID, SCM: rep.SCM, Report: raw}
		if rep.CreatedAt != nil {
			run.CreatedAt = rep.CreatedAt.Time
		}
		if err := e.Store.SaveRun(ctx, run); err != nil {
			return res, fmt.Errorf("scout: save run: %w", err)
		}
	}
	if mode == ModeNightly && e.Proposer != nil {
		for _, p := range rep.Proposals {
			if p.Kind != kindMemory {
				continue
			}
			entry, err := e.Proposer.Propose(ctx, common.MemoryEntry{
				ProjectID:  req.ProjectID,
				Section:    common.MemorySection(p.Section),
				Body:       p.Body,
				Status:     common.MemoryStatusProposed,
				Confidence: p.Confidence,
				Source:     &common.MemorySource{Kind: common.MemorySourceKindScout},
			})
			if err != nil {
				return res, fmt.Errorf("scout: propose memory: %w", err)
			}
			res.Proposed = append(res.Proposed, entry)
		}
	}
	if e.Bus != nil {
		err := e.Bus.Publish(ctx, bus.Event{Type: bus.TypeScoutFinished, Subject: req.ProjectID, Data: map[string]any{
			"scoutRunId":    res.RunID,
			"projectId":     req.ProjectID,
			"proposalCount": len(rep.Proposals),
		}})
		if err != nil {
			return res, fmt.Errorf("scout: publish scout.finished: %w", err)
		}
	}
	return res, nil
}

func (e *Engine) newID() string {
	if e.NewID != nil {
		return e.NewID()
	}
	return ids.New()
}
