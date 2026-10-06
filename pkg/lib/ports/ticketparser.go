package ports

import (
	"context"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// TicketParser is the one parser that turns Jira, pasted, JSON and file input
// into a normalized ticket, and renders a ticket back to markdown.
type TicketParser interface {
	// Parse normalizes raw, which came from source. Empty or unparseable input
	// returns ErrInvalid.
	Parse(ctx context.Context, source common.TicketSource, raw []byte) (common.Ticket, error)
	// Render writes the ticket as markdown that Parse reads back to the same ticket.
	Render(ctx context.Context, ticket common.Ticket) (string, error)
}
