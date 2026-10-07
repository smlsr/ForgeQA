package memory

import (
	"context"
	"fmt"
	"math"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

func round2(f float64) float64 { return math.Round(f*100) / 100 }

func validate(entry common.MemoryEntry) error {
	switch {
	case entry.ProjectID == "":
		return fmt.Errorf("%w: memory entry needs a project id", ports.ErrInvalid)
	case strings.TrimSpace(entry.Body) == "":
		return fmt.Errorf("%w: memory entry needs a body", ports.ErrInvalid)
	case !entry.Section.Valid():
		return fmt.Errorf("%w: unknown memory section %q", ports.ErrInvalid, entry.Section)
	case entry.Source != nil && !entry.Source.Kind.Valid():
		return fmt.Errorf("%w: unknown memory source kind %q", ports.ErrInvalid, entry.Source.Kind)
	}
	return nil
}

// sameObservation reports whether two sources describe one sighting of a fact:
// the same run, or the same file read again. Seeing it twice is not new evidence.
func sameObservation(a, b *common.MemorySource) bool {
	if a == nil || b == nil {
		return false
	}
	return a.Kind == b.Kind && a.RunID == b.RunID && a.File == b.File && a.Actor == b.Actor
}

// findDuplicateLocked returns the live entry (active or proposed) of the same
// section whose body is at least DuplicateThreshold similar to body.
func findDuplicateLocked(entries []common.MemoryEntry, section common.MemorySection, body string) (common.MemoryEntry, bool) {
	var best common.MemoryEntry
	bestSim, found := 0.0, false
	for _, en := range entries {
		if en.Section != section || (en.Status != common.MemoryStatusActive && en.Status != common.MemoryStatusProposed) {
			continue
		}
		if sim := Similarity(en.Body, body); sim >= DuplicateThreshold && (!found || sim > bestSim) {
			best, bestSim, found = en, sim, true
		}
	}
	return best, found
}

// Propose implements ports.Memory. The entry is stored as proposed and is not
// injected until a person confirms it.
//
// A body at least 0.9 similar (after Normalize) to a live entry of the same
// section is not stored twice. When that entry is still proposed and the new
// sighting comes from a different run or file, its confidence rises by 0.2, to
// at most 0.9; an active entry is returned unchanged.
func (e *Engine) Propose(ctx context.Context, entry common.MemoryEntry) (common.MemoryEntry, error) {
	en, _, err := e.propose(ctx, entry)
	return en, err
}

type outcome int

const (
	outcomeCreated outcome = iota
	outcomeRaised
	outcomeUnchanged
)

func (e *Engine) propose(ctx context.Context, entry common.MemoryEntry) (common.MemoryEntry, outcome, error) {
	if err := validate(entry); err != nil {
		return common.MemoryEntry{}, 0, err
	}
	entry.Body = strings.TrimSpace(entry.Body)
	if entry.Confidence <= 0 {
		entry.Confidence = DefaultConfidence
	}
	entry.Confidence = math.Min(entry.Confidence, MaxLearnedConfidence)

	e.mu.Lock()
	entries, err := e.freshLocked(ctx, entry.ProjectID)
	if err != nil {
		e.mu.Unlock()
		return common.MemoryEntry{}, 0, err
	}
	if dup, ok := findDuplicateLocked(entries, entry.Section, entry.Body); ok {
		defer e.mu.Unlock()
		if dup.Status != common.MemoryStatusProposed || sameObservation(dup.Source, entry.Source) {
			return dup, outcomeUnchanged, nil
		}
		dup.Confidence = round2(math.Min(MaxLearnedConfidence, dup.Confidence+ConfidenceStep))
		if entry.Source != nil {
			src := *entry.Source
			dup.Source = &src
		}
		dup.Version++
		dup.UpdatedAt = e.stamp()
		if err := e.saveLocked(ctx, dup); err != nil {
			return common.MemoryEntry{}, 0, err
		}
		return dup, outcomeRaised, nil
	}
	entry.ID = e.cfg.NewID()
	entry.Status = common.MemoryStatusProposed
	entry.UseCount = 0
	entry.Version = 1
	entry.UpdatedAt = e.stamp()
	if entry.Source != nil {
		src := *entry.Source
		entry.Source = &src
	}
	err = e.saveLocked(ctx, entry)
	e.mu.Unlock()
	if err != nil {
		return common.MemoryEntry{}, 0, err
	}
	e.publish(ctx, bus.TypeMemoryProposed, map[string]any{
		"projectId":  entry.ProjectID,
		"entryId":    entry.ID,
		"section":    string(entry.Section),
		"sourceKind": sourceKind(entry.Source),
	})
	return entry, outcomeCreated, nil
}

// ProposeFact proposes body for section with the given origin.
func (e *Engine) ProposeFact(ctx context.Context, projectID string, section common.MemorySection, body string, src common.MemorySource) (common.MemoryEntry, error) {
	return e.Propose(ctx, common.MemoryEntry{ProjectID: projectID, Section: section, Body: body, Source: &src})
}

// Add stores a fact a person typed in as an active entry with confidence 1. A
// live entry with the same fact is reused: an active one is returned as it is,
// a proposed one is confirmed.
func (e *Engine) Add(ctx context.Context, projectID string, section common.MemorySection, body, actor string) (common.MemoryEntry, error) {
	entry := common.MemoryEntry{ProjectID: projectID, Section: section, Body: body, Source: &common.MemorySource{Kind: common.MemorySourceKindHuman, Actor: actor}}
	if err := validate(entry); err != nil {
		return common.MemoryEntry{}, err
	}
	if strings.TrimSpace(actor) == "" {
		return common.MemoryEntry{}, fmt.Errorf("%w: adding an entry needs an actor", ports.ErrInvalid)
	}
	body = strings.TrimSpace(body)
	e.mu.Lock()
	entries, err := e.freshLocked(ctx, projectID)
	if err != nil {
		e.mu.Unlock()
		return common.MemoryEntry{}, err
	}
	if dup, ok := findDuplicateLocked(entries, section, body); ok {
		e.mu.Unlock()
		if dup.Status == common.MemoryStatusActive {
			return dup, nil
		}
		return e.Confirm(ctx, dup.ID, actor)
	}
	entry.Body = body
	entry.ID = e.cfg.NewID()
	entry.Status = common.MemoryStatusActive
	entry.Confidence = 1
	entry.Version = 1
	entry.UpdatedAt = e.stamp()
	err = e.saveLocked(ctx, entry)
	e.mu.Unlock()
	if err != nil {
		return common.MemoryEntry{}, err
	}
	e.afterChange(ctx, entry, actor)
	return entry, nil
}

// transition loads an entry, lets mutate change it and saves it with a new version.
func (e *Engine) transition(ctx context.Context, id string, mutate func(*common.MemoryEntry) (changed bool, err error)) (common.MemoryEntry, bool, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	cur, err := e.cfg.Store.Get(ctx, id)
	if err != nil {
		return common.MemoryEntry{}, false, err
	}
	changed, err := mutate(&cur)
	if err != nil || !changed {
		return cur, false, err
	}
	cur.Version++
	cur.UpdatedAt = e.stamp()
	if err := e.saveLocked(ctx, cur); err != nil {
		return common.MemoryEntry{}, false, err
	}
	return cur, true, nil
}

func requireActor(actor string) error {
	if strings.TrimSpace(actor) == "" {
		return fmt.Errorf("%w: actor is required", ports.ErrInvalid)
	}
	return nil
}

// Confirm implements ports.Memory. A person confirms a proposed entry, or
// restores a stale one: it becomes active with confidence 1.0. A retired entry
// cannot be confirmed; add the fact again.
func (e *Engine) Confirm(ctx context.Context, id, actor string) (common.MemoryEntry, error) {
	if err := requireActor(actor); err != nil {
		return common.MemoryEntry{}, err
	}
	cur, changed, err := e.transition(ctx, id, func(en *common.MemoryEntry) (bool, error) {
		if en.Status == common.MemoryStatusRetired {
			return false, fmt.Errorf("%w: memory entry %s is retired", ports.ErrInvalid, id)
		}
		if en.Status == common.MemoryStatusActive && en.Confidence >= 1 {
			return false, nil
		}
		en.Status, en.Confidence = common.MemoryStatusActive, 1
		return true, nil
	})
	if err != nil {
		return common.MemoryEntry{}, err
	}
	e.mu.Lock()
	delete(e.strikes, id)
	e.mu.Unlock()
	if changed {
		e.afterChange(ctx, cur, actor)
	}
	return cur, nil
}

// Reject retires a proposed entry a person does not want. Any other status is
// an error: use Retire for an entry that was accepted once.
func (e *Engine) Reject(ctx context.Context, id, actor string) (common.MemoryEntry, error) {
	if err := requireActor(actor); err != nil {
		return common.MemoryEntry{}, err
	}
	cur, _, err := e.transition(ctx, id, func(en *common.MemoryEntry) (bool, error) {
		if en.Status != common.MemoryStatusProposed {
			return false, fmt.Errorf("%w: memory entry %s is %s, only a proposed entry can be rejected", ports.ErrInvalid, id, en.Status)
		}
		en.Status = common.MemoryStatusRetired
		return true, nil
	})
	if err != nil {
		return common.MemoryEntry{}, err
	}
	e.publishDecision(ctx, cur, actor)
	return cur, nil
}

// Retire takes an entry out of use for good. It is idempotent.
func (e *Engine) Retire(ctx context.Context, id, actor string) (common.MemoryEntry, error) {
	if err := requireActor(actor); err != nil {
		return common.MemoryEntry{}, err
	}
	cur, changed, err := e.transition(ctx, id, func(en *common.MemoryEntry) (bool, error) {
		if en.Status == common.MemoryStatusRetired {
			return false, nil
		}
		en.Status = common.MemoryStatusRetired
		return true, nil
	})
	if err != nil {
		return common.MemoryEntry{}, err
	}
	if changed {
		e.afterChange(ctx, cur, actor)
	}
	return cur, nil
}

// MarkStale implements ports.Memory. A stale entry is not injected until a
// person confirms it again or retires it. The reason goes to the log; it is
// not stored with the entry. Marking a stale or retired entry is a no-op.
//
// A caller that wants "stale after two consecutive failing runs" uses
// FactFailed, which counts runs and calls MarkStale at the second.
func (e *Engine) MarkStale(ctx context.Context, id, reason string) error {
	cur, changed, err := e.transition(ctx, id, func(en *common.MemoryEntry) (bool, error) {
		if en.Status != common.MemoryStatusActive && en.Status != common.MemoryStatusProposed {
			return false, nil
		}
		en.Status = common.MemoryStatusStale
		return true, nil
	})
	if err != nil {
		return err
	}
	if changed {
		e.log.Info().Str("project_id", cur.ProjectID).Str("entry_id", id).Str("section", string(cur.Section)).Str("reason", reason).Msg("memory entry marked stale")
		e.afterChange(ctx, cur, "")
	}
	return nil
}

// AnswerFromClarification implements ports.Memory.
func (e *Engine) AnswerFromClarification(ctx context.Context, projectID string, q common.ClarificationQuestion, a common.ClarificationAnswer) (common.MemoryEntry, error) {
	body := "Q: " + strings.TrimSpace(q.Text) + " A: " + strings.TrimSpace(a.Text)
	entry := common.MemoryEntry{ProjectID: projectID, Section: common.MemorySectionQaAnswers, Body: body,
		Source: &common.MemorySource{Kind: common.MemorySourceKindClarification}}
	if err := validate(entry); err != nil {
		return common.MemoryEntry{}, err
	}
	if strings.TrimSpace(q.Text) == "" || strings.TrimSpace(a.Text) == "" {
		return common.MemoryEntry{}, fmt.Errorf("%w: a clarification answer needs the question and the answer", ports.ErrInvalid)
	}
	e.mu.Lock()
	entries, err := e.freshLocked(ctx, projectID)
	if err != nil {
		e.mu.Unlock()
		return common.MemoryEntry{}, err
	}
	for _, en := range entries {
		if en.Section == entry.Section && en.Status == common.MemoryStatusActive && Normalize(en.Body) == Normalize(body) {
			e.mu.Unlock()
			return en, nil
		}
	}
	entry.ID = e.cfg.NewID()
	entry.Status, entry.Confidence, entry.Version = common.MemoryStatusActive, 1, 1
	entry.UpdatedAt = e.stamp()
	err = e.saveLocked(ctx, entry)
	e.mu.Unlock()
	if err != nil {
		return common.MemoryEntry{}, err
	}
	e.afterChange(ctx, entry, "clarification")
	return entry, nil
}

// publishDecision tells the bus that a person decided on an entry.
func (e *Engine) publishDecision(ctx context.Context, en common.MemoryEntry, actor string) {
	e.publish(ctx, bus.TypeMemoryConfirmed, map[string]any{
		"projectId": en.ProjectID,
		"entryId":   en.ID,
		"status":    string(en.Status),
		"actor":     actor,
	})
}

// afterChange runs once an entry became or stopped being part of the confirmed
// set: it tells the bus (human decisions only) and, when memory.sync is both,
// opens or updates the MEMORY.md pull request.
func (e *Engine) afterChange(ctx context.Context, en common.MemoryEntry, actor string) {
	if actor != "" {
		e.publishDecision(ctx, en, actor)
	}
	e.syncAfterChange(ctx, en.ProjectID)
}
