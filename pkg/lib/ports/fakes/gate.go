package fakes

import (
	"context"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// gateSections is how many sections the fake's golden rules check.
const gateSections = 3

// Gate applies one golden rule set whatever the template name: a ticket needs a
// why, a what and at least one acceptance criterion.
type Gate struct{ base }

var _ ports.Gate = (*Gate)(nil)

// NewGate returns the gate.
func NewGate() *Gate { return &Gate{} }

// Structural implements ports.Gate.
func (f *Gate) Structural(_ context.Context, t common.Ticket, template string) (common.CompletenessReport, error) {
	unlock, err := f.begin("Structural", t.Key, template)
	if err != nil {
		return common.CompletenessReport{}, err
	}
	defer unlock()
	var missing []common.MissingField
	if strings.TrimSpace(t.Why) == "" {
		missing = append(missing, common.MissingField{Field: "why", Kind: "empty", Expected: "why the change is needed", Fix: "Add a Why section."})
	}
	if strings.TrimSpace(t.What) == "" {
		missing = append(missing, common.MissingField{Field: "what", Kind: "empty", Expected: "what to build", Fix: "Add a What section."})
	}
	if len(t.AcceptanceCriteria) == 0 {
		missing = append(missing, common.MissingField{Field: "acceptanceCriteria", Kind: "absent", Expected: "at least one Given/When/Then criterion", Fix: "Add AC-1 in Given/When/Then form."})
	}
	return common.CompletenessReport{
		Passed:  len(missing) == 0,
		Missing: missing,
		Score:   float64(gateSections-len(missing)) / gateSections,
	}, nil
}
