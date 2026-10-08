package steps

import (
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// setItem is one revision as the list shows it.
type setItem struct {
	ID            string               `json:"id"`
	TicketRef     string               `json:"ticketRef"`
	RunID         string               `json:"runId"`
	Revision      int                  `json:"revision"`
	Status        common.StepSetStatus `json:"status"`
	Source        common.StepSource    `json:"source"`
	Author        string               `json:"author"`
	Instruction   string               `json:"instruction,omitempty"`
	StepCount     int                  `json:"stepCount"`
	CreatedAt     time.Time            `json:"createdAt"`
	AcceptedBy    string               `json:"acceptedBy,omitempty"`
	AcceptedAt    *common.Timestamp    `json:"acceptedAt,omitempty"`
	JiraWrittenAt *time.Time           `json:"jiraWrittenAt,omitempty"`
}

func itemOf(rev Revision) setItem {
	author := rev.Author
	if author == "" {
		author = string(rev.Set.Source)
	}
	return setItem{
		ID: rev.Set.ID, TicketRef: rev.Set.TicketRef, RunID: rev.Set.RunID, Revision: rev.Set.Revision, Status: rev.Set.Status,
		Source: rev.Set.Source, Author: author, Instruction: rev.Set.Instruction, StepCount: len(rev.Set.Steps),
		CreatedAt: rev.CreatedAt.UTC(), AcceptedBy: rev.Set.AcceptedBy, AcceptedAt: rev.Set.AcceptedAt, JiraWrittenAt: rev.JiraWrittenAt,
	}
}

// diffBody is the change list against the previous revision. Revision 1 has no
// previous revision and an empty list.
type diffBody struct {
	PreviousRevision *int                `json:"previousRevision"`
	PreviousID       *string             `json:"previousId"`
	Changes          []common.StepChange `json:"changes"`
}

// detail is GET /v1/steps/{id}.
type detail struct {
	setItem
	Steps           []common.Step `json:"steps"`
	Notes           string        `json:"notes,omitempty"`
	Diff            diffBody      `json:"diff"`
	Comments        []commentBody `json:"comments"`
	RejectionReason string        `json:"rejectionReason,omitempty"`
}

// commentBody is one comment. StepID is null for a comment on the whole set and
// ResolvedByRevision is null until an AI revision answers it.
type commentBody struct {
	ID                 string    `json:"id"`
	StepSetID          string    `json:"stepSetId"`
	StepID             *string   `json:"stepId"`
	Author             string    `json:"author"`
	Body               string    `json:"body"`
	ResolvedByRevision *int      `json:"resolvedByRevision"`
	CreatedAt          time.Time `json:"createdAt"`
}

func commentOf(c Comment) commentBody {
	out := commentBody{
		ID: c.ID, StepSetID: c.StepSetID, Author: c.Author, Body: c.Body,
		ResolvedByRevision: c.ResolvedByRevision, CreatedAt: c.CreatedAt.UTC(),
	}
	if c.StepID != "" {
		id := c.StepID
		out.StepID = &id
	}
	return out
}
