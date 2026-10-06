package fakes

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Memory keeps entries in memory. A token is estimated as four bytes of body.
type Memory struct {
	base
	entries map[string]*common.MemoryEntry
	order   []string
}

var _ ports.Memory = (*Memory)(nil)

// NewMemory returns an empty store.
func NewMemory() *Memory { return &Memory{entries: map[string]*common.MemoryEntry{}} }

func tokens(s string) int { return (len(s) + 3) / 4 }

func (f *Memory) add(e common.MemoryEntry) common.MemoryEntry {
	e.ID = f.id()
	e.Version = 1
	ts := f.now()
	e.UpdatedAt = &ts
	f.entries[e.ID] = &e
	f.order = append(f.order, e.ID)
	return e
}

// View implements ports.Memory.
func (f *Memory) View(_ context.Context, projectID string, sections []common.MemorySection, budgetTokens int) ([]common.MemoryEntry, error) {
	unlock, err := f.begin("View", projectID)
	if err != nil {
		return nil, err
	}
	defer unlock()
	var picked []common.MemoryEntry
	for _, id := range f.order {
		e := f.entries[id]
		if e.ProjectID != projectID || e.Status != common.MemoryStatusActive {
			continue
		}
		if len(sections) > 0 && !hasSection(sections, e.Section) {
			continue
		}
		picked = append(picked, *e)
	}
	sort.SliceStable(picked, func(i, j int) bool { return picked[i].Confidence > picked[j].Confidence })
	var out []common.MemoryEntry
	used := 0
	for _, e := range picked {
		n := tokens(e.Body)
		if used+n > budgetTokens {
			continue
		}
		used += n
		out = append(out, e)
	}
	return out, nil
}

func hasSection(list []common.MemorySection, s common.MemorySection) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// Propose implements ports.Memory.
func (f *Memory) Propose(_ context.Context, e common.MemoryEntry) (common.MemoryEntry, error) {
	unlock, err := f.begin("Propose", e.ProjectID, string(e.Section))
	if err != nil {
		return common.MemoryEntry{}, err
	}
	defer unlock()
	if e.ProjectID == "" || strings.TrimSpace(e.Body) == "" {
		return common.MemoryEntry{}, fmt.Errorf("%w: memory entry needs projectId and body", ports.ErrInvalid)
	}
	e.Status = common.MemoryStatusProposed
	if e.Confidence == 0 {
		e.Confidence = 0.5
	}
	return f.add(e), nil
}

// Confirm implements ports.Memory.
func (f *Memory) Confirm(_ context.Context, id, actor string) (common.MemoryEntry, error) {
	unlock, err := f.begin("Confirm", id, actor)
	if err != nil {
		return common.MemoryEntry{}, err
	}
	defer unlock()
	e, ok := f.entries[id]
	if !ok {
		return common.MemoryEntry{}, fmt.Errorf("%w: memory entry %s", ports.ErrNotFound, id)
	}
	e.Status = common.MemoryStatusActive
	e.Version++
	return *e, nil
}

// MarkStale implements ports.Memory.
func (f *Memory) MarkStale(_ context.Context, id, reason string) error {
	unlock, err := f.begin("MarkStale", id)
	if err != nil {
		return err
	}
	defer unlock()
	e, ok := f.entries[id]
	if !ok {
		return fmt.Errorf("%w: memory entry %s", ports.ErrNotFound, id)
	}
	e.Status = common.MemoryStatusStale
	e.Version++
	return nil
}

// AnswerFromClarification implements ports.Memory.
func (f *Memory) AnswerFromClarification(_ context.Context, projectID string, q common.ClarificationQuestion, a common.ClarificationAnswer) (common.MemoryEntry, error) {
	unlock, err := f.begin("AnswerFromClarification", projectID)
	if err != nil {
		return common.MemoryEntry{}, err
	}
	defer unlock()
	return f.add(common.MemoryEntry{
		ProjectID:  projectID,
		Section:    common.MemorySectionQaAnswers,
		Body:       "Q: " + q.Text + "\nA: " + a.Text,
		Status:     common.MemoryStatusActive,
		Confidence: 1.0,
	}), nil
}
