package clarify

import (
	"context"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

const (
	// DefaultTTLHours is clarification.ttlHours when the project sets none.
	DefaultTTLHours = 72
	// SimilarityThreshold is the least embedding similarity at which an
	// existing MEMORY entry answers a new question.
	SimilarityThreshold = 0.85
	// EmbedModel is the logical model that embeds questions and MEMORY entries.
	EmbedModel = "qa-embed"
	// AssumeModel is the logical model that guesses an answer in assume mode.
	AssumeModel = "qa-plan"
	// ReasonExpired is the reason of the run.kicked_back event Expire publishes.
	ReasonExpired = "clarification_expired"
	// ChannelConsole, ChannelJira and ChannelSlack name the delivery channels
	// stored in qa_clarifications.channel.
	ChannelConsole = "console"
	ChannelJira    = "jira"
	ChannelSlack   = "slack"
	// EventRequested is the notifier event of a new request; it equals
	// notify.EventClarificationRequested.
	EventRequested = "clarification.requested"
	// MarkerPrefix starts the tracker comment marker; the clarification id follows.
	MarkerPrefix = "forge-qa:clarification:"
)

// Assumption is what the engine recorded instead of an answer in mode
// assume_and_flag.
type Assumption struct {
	N        int    `json:"n"`
	Question string `json:"question"`
	Answer   string `json:"answer"`
	Why      string `json:"why,omitempty"`
}

// RiskNote is the line the verdict shows for an assumption.
func (a Assumption) RiskNote() string {
	return "RISK: assumed \"" + a.Answer + "\" for \"" + a.Question + "\""
}

// MemoryHit is a question answered from MEMORY instead of being asked.
type MemoryHit struct {
	N          int     `json:"n"`
	Question   string  `json:"question"`
	Answer     string  `json:"answer"`
	EntryID    string  `json:"entryId,omitempty"`
	Section    string  `json:"section,omitempty"`
	Similarity float64 `json:"similarity"`
}

// Record is a stored clarification: the qa_clarifications row plus what the
// engine needs to deliver, resume and expire it.
//
// Assumptions are stored in the answers column with actor "assumed"; ticket
// reference, resume state and the tracker comment are engine state kept
// beside the row.
type Record struct {
	common.ClarificationRequest
	ProjectID   string       `json:"projectId"`
	TicketRef   string       `json:"ticketRef,omitempty"`
	Assumptions []Assumption `json:"assumptions,omitempty"`
	CommentID   string       `json:"commentId,omitempty"`
	Resumed     bool         `json:"resumed,omitempty"`
	CreatedAt   time.Time    `json:"createdAt"`
}

// Outcome is the full result of Ask. Request is the stored row (no ID when
// MEMORY answered every question and no row was created).
type Outcome struct {
	Request common.ClarificationRequest
	// Awaiting is true when the run must park; Ask also returns ErrAwaiting.
	Awaiting bool
	// MemoryHits are the questions MEMORY answered; the stage records them as
	// memoryHit in its output.
	MemoryHits []MemoryHit
	// Assumptions are the recorded assumptions of mode assume_and_flag.
	Assumptions []Assumption
	// RiskNotes are the RISK lines for the verdict, one per assumption.
	RiskNotes []string
	// DeliveryErrors name the channels that failed; the request is stored and
	// the run still parks.
	DeliveryErrors []string
}

// Store persists clarification records. A store shared by several processes
// must make Save atomic per id.
type Store interface {
	// Get returns the record. An unknown id returns ports.ErrNotFound.
	Get(ctx context.Context, id string) (Record, error)
	// Save inserts or replaces the record with rec.ID.
	Save(ctx context.Context, rec Record) error
	// FindOpen returns the open record of (run, stage), if there is one.
	FindOpen(ctx context.Context, runID string, stage common.StageID) (Record, bool, error)
	// ListExpired returns the open records whose expiry is at or before now.
	ListExpired(ctx context.Context, now time.Time) ([]Record, error)
	// ListByRun returns every record of a run, oldest first.
	ListByRun(ctx context.Context, runID string) ([]Record, error)
}

// RunKicker sends a run back to its author. The runner side implements it;
// Expire calls it for every request that timed out.
type RunKicker interface {
	// KickBack ends the run with status kicked_back for reason.
	KickBack(ctx context.Context, projectID, runID, reason string) error
}
