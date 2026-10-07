package tickets

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Errors a Store returns.
var (
	// ErrNotFound means no ticket in this project has the ref. A ticket of
	// another project is not found either.
	ErrNotFound = errors.New("tickets: ticket not found")
	// ErrExists means the ref is already taken in this project.
	ErrExists = errors.New("tickets: ref already exists")
	// ErrStale means the ticket changed since the caller read it.
	ErrStale = errors.New("tickets: ticket changed since it was read")
)

// Gate statuses stored in qa_tickets_local.gate_status.
const (
	GatePass    = "pass"
	GateFail    = "fail"
	GateUnknown = "unknown"
)

// Record is one row of qa_tickets_local.
type Record struct {
	// Ref is the ticket's id in the project: a Jira key or LOCAL-<n>.
	Ref string
	// Source is where the ticket came from.
	Source common.TicketSource
	// JiraKey is the linked Jira issue key, or "".
	JiraKey string
	// RawText is the text the ticket was last written from.
	RawText string
	// Ticket is the normalized payload, validated against schemas/ticket.json.
	Ticket common.Ticket
	// GateStatus is pass, fail or unknown.
	GateStatus string
	// UpdatedAt is the last write; it is the ETag of the ticket.
	UpdatedAt time.Time
}

// ListFilter selects and pages tickets.
type ListFilter struct {
	// GateStatus keeps tickets with this gate status when not empty.
	GateStatus string
	// Source keeps tickets from this source when not empty.
	Source common.TicketSource
	// Limit is the page size.
	Limit int
	// Cursor is the opaque cursor a previous page returned.
	Cursor string
}

// RunSummary is one run of a ticket.
type RunSummary struct {
	ID        string     `json:"id"`
	Pass      int        `json:"pass"`
	Mode      string     `json:"mode"`
	Status    string     `json:"status"`
	StartedAt time.Time  `json:"startedAt"`
	EndedAt   *time.Time `json:"endedAt,omitempty"`
}

// StepsRevision is the latest revision of the test steps of a ticket.
type StepsRevision struct {
	ID        string          `json:"id"`
	Revision  int             `json:"revision"`
	Status    string          `json:"status"`
	Source    string          `json:"source"`
	RunID     string          `json:"runId"`
	CreatedAt time.Time       `json:"createdAt"`
	Body      json.RawMessage `json:"body,omitempty"`
}

// Activity is what the pipeline has produced for a ticket so far.
type Activity struct {
	// Runs are the runs of the ticket, newest first.
	Runs []RunSummary
	// Steps is the latest steps revision, nil before Phase B ran.
	Steps *StepsRevision
	// GateRunID is the run whose S01/S02 outputs are below.
	GateRunID string
	// Completeness is the latest S01 output, nil before S01 ran.
	Completeness *common.CompletenessReport
	// Assessment is the latest S02 output, nil before S02 ran.
	Assessment *common.AcAssessment
}

// Store is the persistence of the tickets API. Every call is scoped to the
// tenant of claims and to projectID; a ticket of another project is ErrNotFound.
type Store interface {
	// Create inserts rec. An empty rec.Ref gets the next LOCAL-<n> of the project.
	// A taken ref is ErrExists. The stored record, with Ref and UpdatedAt set, is returned.
	Create(ctx context.Context, claims common.Claims, projectID string, rec Record) (Record, error)
	// Get reads a ticket by ref or by linked Jira key.
	Get(ctx context.Context, claims common.Claims, projectID, ref string) (Record, error)
	// List returns one page ordered by creation and the cursor of the next, "" on the last.
	List(ctx context.Context, claims common.Claims, projectID string, f ListFilter) ([]Record, string, error)
	// Update replaces payload, raw text, gate status and Jira key of the ticket
	// rec.Ref. A non-zero expected that differs from the stored UpdatedAt is
	// ErrStale and nothing is written. The stored record is returned.
	Update(ctx context.Context, claims common.Claims, projectID string, rec Record, expected time.Time) (Record, error)
	// Activity reads runs, the latest steps revision and the latest S01/S02 outputs.
	Activity(ctx context.Context, claims common.Claims, projectID, ref string) (Activity, error)
	// Audit appends a qa_audit row for the caller.
	Audit(ctx context.Context, claims common.Claims, projectID, action string, payload map[string]any) error
}
