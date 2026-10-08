package connectors_test

import (
	"bytes"
	"context"
	"errors"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/portstest"
)

func TestConnectors_AC5_MockTrackerPassesTheTrackerSuite(t *testing.T) {
	portstest.TrackerSuite(t, func() ports.Tracker { return connectors.NewMockTracker() })
}

func TestConnectors_AC5_MockScmPassesTheScmSuite(t *testing.T) {
	portstest.ScmSuite(t, func() ports.Scm { return connectors.NewMockScm() })
}

func TestConnectors_AC5_AdaptersAreThePorts(t *testing.T) {
	var _ connectors.TrackerAdapter = ports.Tracker(nil)
	var _ connectors.ScmAdapter = ports.Scm(nil)
	var _ ports.Tracker = connectors.NewMockTracker()
	var _ ports.Tracker = connectors.NewLoggingNoopTracker(nil)
	var _ ports.Scm = connectors.NewMockScm()
}

// The no-op tracker cannot satisfy the read-your-writes cases of the tracker
// suite, so this table is its conformance suite: every method of ports.Tracker
// must be listed, writes must record, and the idempotent ones must return the
// same id twice.
func TestConnectors_AC5_NoopTrackerConformance(t *testing.T) {
	ctx := context.Background()
	sink := connectors.NewMemorySink()
	n := connectors.NewLoggingNoopTracker(sink)

	type call struct {
		write bool
		run   func() error
	}
	calls := map[string]call{
		"GetIssue": {run: func() error {
			_, err := n.GetIssue(ctx, "FQA-1")
			if !errors.Is(err, ports.ErrNotFound) {
				t.Errorf("GetIssue err = %v, want ErrNotFound", err)
			}
			return nil
		}},
		"UpsertComment":     {write: true, run: func() error { _, err := n.UpsertComment(ctx, "FQA-1", "m", "b"); return err }},
		"UpdateDescription": {write: true, run: func() error { return n.UpdateDescription(ctx, "FQA-1", "# md") }},
		"SetLabels":         {write: true, run: func() error { return n.SetLabels(ctx, "FQA-1", []string{"qa:pass"}, []string{"qa:fail"}) }},
		"SetFields":         {write: true, run: func() error { return n.SetFields(ctx, "FQA-1", map[string]any{"b": 1, "a": 2}) }},
		"Transition":        {write: true, run: func() error { return n.Transition(ctx, "FQA-1", "QA Ready") }},
		"AddAttachment": {write: true, run: func() error {
			return n.AddAttachment(ctx, "FQA-1", "report.html", strings.NewReader("<html>"))
		}},
		"CreateSubtask": {write: true, run: func() error {
			_, err := n.CreateSubtask(ctx, "FQA-1", map[string]any{"forgeTaskId": "T1", "summary": "s"})
			return err
		}},
		"CreateIssue": {write: true, run: func() error { _, err := n.CreateIssue(ctx, map[string]any{"summary": "s"}); return err }},
		"ListComments": {run: func() error {
			c, err := n.ListComments(ctx, "FQA-1", time.Time{})
			if len(c) != 0 {
				t.Errorf("ListComments = %v, want none", c)
			}
			return err
		}},
		"Search": {run: func() error {
			c, err := n.Search(ctx, "project = FQA")
			if len(c) != 0 {
				t.Errorf("Search = %v, want none", c)
			}
			return err
		}},
		"Probe": {run: func() error {
			p, err := n.Probe(ctx)
			if !p.OK {
				t.Errorf("Probe = %+v, want ok", p)
			}
			return err
		}},
	}

	iface := reflect.TypeOf((*ports.Tracker)(nil)).Elem()
	var declared, tested []string
	for i := 0; i < iface.NumMethod(); i++ {
		declared = append(declared, iface.Method(i).Name)
	}
	for name := range calls {
		tested = append(tested, name)
	}
	sort.Strings(declared)
	sort.Strings(tested)
	if strings.Join(declared, ",") != strings.Join(tested, ",") {
		t.Fatalf("ports.Tracker methods %v and conformance table %v differ: add the new method to the table", declared, tested)
	}

	writes := 0
	for name, c := range calls {
		before := len(sink.Entries())
		if err := c.run(); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		recorded := len(sink.Entries()) - before
		switch {
		case c.write && recorded != 1:
			t.Errorf("%s recorded %d entries, want 1", name, recorded)
		case !c.write && recorded != 0:
			t.Errorf("%s is a read and recorded %d entries", name, recorded)
		}
		if c.write {
			writes++
		}
	}
	if got := len(sink.Entries()); got != writes {
		t.Errorf("sink has %d entries, want %d", got, writes)
	}
}

func TestConnectors_AC5_NoopTrackerIdempotentIdsAndSafeRecords(t *testing.T) {
	ctx := context.Background()
	sink := connectors.NewMemorySink()
	n := connectors.NewLoggingNoopTracker(sink)

	a, _ := n.UpsertComment(ctx, "FQA-1", "qa:gate", "first")
	b, _ := n.UpsertComment(ctx, "FQA-1", "qa:gate", "second")
	c, _ := n.UpsertComment(ctx, "FQA-1", "qa:other", "first")
	if a != b || a == c {
		t.Errorf("comment ids %q %q %q: the same marker must repeat, another marker must differ", a, b, c)
	}
	s1, _ := n.CreateSubtask(ctx, "FQA-1", map[string]any{"forgeTaskId": "T1"})
	s2, _ := n.CreateSubtask(ctx, "FQA-1", map[string]any{"forgeTaskId": "T1"})
	s3, _ := n.CreateSubtask(ctx, "FQA-2", map[string]any{"forgeTaskId": "T1"})
	if s1 != s2 || s1 == s3 {
		t.Errorf("subtask keys %q %q %q: same parent and task id must repeat", s1, s2, s3)
	}
	i1, _ := n.CreateIssue(ctx, map[string]any{"summary": "x"})
	i2, _ := n.CreateIssue(ctx, map[string]any{"summary": "x"})
	if i1 == i2 {
		t.Errorf("CreateIssue returned %q twice", i1)
	}

	if err := n.SetFields(ctx, "FQA-1", map[string]any{"customfield_1": "secret-value", "a": 1}); err != nil {
		t.Fatal(err)
	}
	if err := n.AddAttachment(ctx, "FQA-1", "r.html", bytes.NewReader([]byte("payload"))); err != nil {
		t.Fatal(err)
	}
	for _, w := range sink.Entries() {
		if strings.Contains(w.Detail, "secret-value") || strings.Contains(w.Detail, "payload") {
			t.Errorf("entry %+v carries a value", w)
		}
	}
	last := sink.Entries()[len(sink.Entries())-1]
	if last.Method != "AddAttachment" || last.Detail != "r.html" || len(last.BodySHA) != 64 {
		t.Errorf("attachment entry = %+v", last)
	}
	sink.Reset()
	if len(sink.Entries()) != 0 {
		t.Error("Reset must empty the sink")
	}
	if err := connectors.NewLoggingNoopTracker(nil).Transition(ctx, "FQA-1", "Done"); err != nil {
		t.Errorf("a nil sink must still work: %v", err)
	}
}
