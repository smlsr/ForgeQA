package fakes

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

type runKey struct{ project, ticket string }

type startRecord struct{ bodyHash, runID string }

// Runs keeps runs in memory. A ticket is locked while one of its runs is queued,
// running or awaiting; SetStatus ends a run and releases the lock.
type Runs struct {
	base
	runs    map[string]*common.Run
	byTix   map[runKey][]string
	started map[string]startRecord
}

var _ ports.Runs = (*Runs)(nil)

// NewRuns returns an empty run store.
func NewRuns() *Runs {
	return &Runs{runs: map[string]*common.Run{}, byTix: map[runKey][]string{}, started: map[string]startRecord{}}
}

func active(s common.RunStatus) bool {
	return s == common.RunStatusQueued || s == common.RunStatusRunning || s == common.RunStatusAwaiting
}

// SetStatus moves a run to status, for example awaiting before a Resume or
// pass to release the ticket lock.
func (f *Runs) SetStatus(id string, status common.RunStatus) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	r, ok := f.runs[id]
	if !ok {
		return fmt.Errorf("%w: run %s", ports.ErrNotFound, id)
	}
	r.Status = status
	return nil
}

// Start implements ports.Runs.
func (f *Runs) Start(_ context.Context, projectID string, req common.RunRequest) (common.Run, error) {
	unlock, err := f.begin("Start", projectID, req.TicketRef)
	if err != nil {
		return common.Run{}, err
	}
	defer unlock()
	if req.TicketRef == "" {
		return common.Run{}, fmt.Errorf("%w: ticketRef is required", ports.ErrInvalid)
	}
	idemKey, hash := "", ""
	if req.IdempotencyKey != "" {
		body, _ := json.Marshal(req)
		sum := sha256.Sum256(body)
		hash = hex.EncodeToString(sum[:])
		idemKey = projectID + "/" + req.IdempotencyKey
		if prev, ok := f.started[idemKey]; ok {
			if prev.bodyHash != hash {
				return common.Run{}, fmt.Errorf("%w: idempotency key %q was used with a different request", ports.ErrConflict, req.IdempotencyKey)
			}
			return *f.runs[prev.runID], nil
		}
	}
	k := runKey{projectID, req.TicketRef}
	for _, id := range f.byTix[k] {
		if active(f.runs[id].Status) {
			return common.Run{}, fmt.Errorf("%w: %s is held by run %s", ports.ErrLocked, req.TicketRef, id)
		}
	}
	ts := f.now()
	run := common.Run{
		ID: f.id(), ProjectID: projectID, TicketRef: req.TicketRef, Pass: len(f.byTix[k]) + 1,
		Mode: req.Mode, Status: common.RunStatusRunning, Trigger: req.Trigger, FromStage: req.FromStage,
		Ref: req.Ref, Phase: req.Phase, Caller: req.Caller, IdempotencyKey: req.IdempotencyKey, StartedAt: &ts,
	}
	if ids := f.byTix[k]; len(ids) > 0 {
		run.PreviousRunID = ids[len(ids)-1]
	}
	f.runs[run.ID] = &run
	f.byTix[k] = append(f.byTix[k], run.ID)
	if idemKey != "" {
		f.started[idemKey] = startRecord{bodyHash: hash, runID: run.ID}
	}
	return run, nil
}

// Resume implements ports.Runs.
func (f *Runs) Resume(_ context.Context, id string, fromStage common.StageID) (common.Run, error) {
	unlock, err := f.begin("Resume", id, string(fromStage))
	if err != nil {
		return common.Run{}, err
	}
	defer unlock()
	r, ok := f.runs[id]
	if !ok {
		return common.Run{}, fmt.Errorf("%w: run %s", ports.ErrNotFound, id)
	}
	if r.Status != common.RunStatusAwaiting {
		return common.Run{}, fmt.Errorf("%w: run %s is %s, not awaiting", ports.ErrConflict, id, r.Status)
	}
	r.Status = common.RunStatusRunning
	r.FromStage = fromStage
	return *r, nil
}

// History implements ports.Runs.
func (f *Runs) History(_ context.Context, projectID, ticketRef string) ([]common.Run, error) {
	unlock, err := f.begin("History", projectID, ticketRef)
	if err != nil {
		return nil, err
	}
	defer unlock()
	out := []common.Run{}
	for _, id := range f.byTix[runKey{projectID, ticketRef}] {
		out = append(out, *f.runs[id])
	}
	return out, nil
}
