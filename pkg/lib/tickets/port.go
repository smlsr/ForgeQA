package tickets

import (
	"context"
	"errors"
	"fmt"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Parser is the ports.TicketParser backed by Parse and Render.
type Parser struct {
	// Options holds the project's template rules and Jira custom fields.
	Options Options
}

var _ ports.TicketParser = Parser{}

// Parse implements ports.TicketParser. Warnings are dropped; call ParseWith to
// read them. Invalid input returns an error that wraps ports.ErrInvalid.
func (p Parser) Parse(_ context.Context, source common.TicketSource, raw []byte) (common.Ticket, error) {
	t, _, err := ParseWith(p.Options, source, raw)
	if errors.Is(err, ErrInvalid) {
		return common.Ticket{}, fmt.Errorf("%w: %v", ports.ErrInvalid, err)
	}
	return t, err
}

// Render implements ports.TicketParser.
func (p Parser) Render(_ context.Context, t common.Ticket) (string, error) {
	return Render(t), nil
}
