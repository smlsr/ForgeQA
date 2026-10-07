package tickets_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/tickets"
)

func repoPath(t *testing.T, rel ...string) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	root := filepath.Join(filepath.Dir(file), "..", "..", "..")
	return filepath.Join(append([]string{root}, rel...)...)
}

func readFile(t *testing.T, rel ...string) []byte {
	t.Helper()
	b, err := os.ReadFile(repoPath(t, rel...))
	if err != nil {
		t.Fatalf("read %v: %v", rel, err)
	}
	return b
}

func mustParse(t *testing.T, source common.TicketSource, raw []byte) (common.Ticket, []tickets.Warning) {
	t.Helper()
	tk, warns, err := tickets.Parse(source, raw)
	if err != nil {
		t.Fatalf("Parse(%s): %v", source, err)
	}
	return tk, warns
}

// canon is the JSON of a ticket with the fields that legitimately differ
// between two renderings of the same ticket removed: the source and the raw
// source line of each criterion.
func canon(t *testing.T, tk common.Ticket) string {
	t.Helper()
	tk.Source = ""
	acs := make([]common.AcceptanceCriterion, len(tk.AcceptanceCriteria))
	copy(acs, tk.AcceptanceCriteria)
	for i := range acs {
		acs[i].Raw = ""
	}
	tk.AcceptanceCriteria = acs
	b, err := json.Marshal(tk)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func exampleTickets(t *testing.T) []json.RawMessage {
	t.Helper()
	var doc struct {
		Tickets []json.RawMessage `json:"tickets"`
	}
	if err := json.Unmarshal(readFile(t, "FORGEQA", "jira", "forge-qa-jira-tickets.example.json"), &doc); err != nil {
		t.Fatal(err)
	}
	return doc.Tickets
}

func validPass(t *testing.T) common.Ticket {
	t.Helper()
	tk, _ := mustParse(t, common.TicketSourcePasted, readFile(t, "fixtures", "data", "tickets", "gate", "pass-01-retry-count-default-in-settings.md"))
	return tk
}
