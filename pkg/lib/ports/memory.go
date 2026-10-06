package ports

import (
	"context"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Memory is the per-project MEMORY store injected into prompts within a token budget.
type Memory interface {
	// View returns the active entries of the named sections that fit in
	// budgetTokens, strongest confidence first. An empty sections list means all.
	View(ctx context.Context, projectID string, sections []common.MemorySection, budgetTokens int) ([]common.MemoryEntry, error)
	// Propose stores a new entry with status proposed; it is not injected until confirmed.
	Propose(ctx context.Context, entry common.MemoryEntry) (common.MemoryEntry, error)
	// Confirm activates a proposed entry. An unknown id returns ErrNotFound.
	Confirm(ctx context.Context, id, actor string) (common.MemoryEntry, error)
	// MarkStale removes an entry from injection and records why.
	MarkStale(ctx context.Context, id, reason string) error
	// AnswerFromClarification stores a person's answer as an active qa_answers
	// entry with confidence 1.0.
	AnswerFromClarification(ctx context.Context, projectID string, q common.ClarificationQuestion, a common.ClarificationAnswer) (common.MemoryEntry, error)
}
