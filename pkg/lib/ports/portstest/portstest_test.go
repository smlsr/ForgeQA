package portstest_test

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/portstest"
)

// duplicatingTracker is a scratch Tracker whose UpsertComment stores a new
// comment on every call instead of updating the one that carries the marker.
type duplicatingTracker struct {
	ports.Tracker
	calls atomic.Int64
}

func (d *duplicatingTracker) UpsertComment(ctx context.Context, key, marker, body string) (string, error) {
	return d.Tracker.UpsertComment(ctx, key, fmt.Sprintf("%s#%d", marker, d.calls.Add(1)), body)
}

func TestPortstest_AC3_trackerSuiteCatchesDuplicateComment(t *testing.T) {
	rec := portstest.NewRecorder()
	portstest.TrackerSuite(rec, func() ports.Tracker { return &duplicatingTracker{Tracker: fakes.NewTracker()} })

	if !rec.Failed() {
		t.Fatal("TrackerSuite passed against a Tracker that creates a second comment for the same marker")
	}
	var named bool
	for _, c := range rec.FailedCases() {
		if strings.Contains(c, "idempotency") {
			named = true
		}
	}
	if !named {
		t.Errorf("failed cases %v do not name the idempotency case", rec.FailedCases())
	}
	for _, f := range rec.Failures() {
		if strings.Contains(f.Case, "idempotency") && !strings.Contains(f.Message, "idempotency") {
			t.Errorf("idempotency case failure %q does not say idempotency", f.Message)
		}
	}
}

func TestPortstest_AC3_trackerSuitePassesTheFake(t *testing.T) {
	rec := portstest.NewRecorder()
	portstest.TrackerSuite(rec, func() ports.Tracker { return fakes.NewTracker() })
	if rec.Failed() {
		t.Fatalf("TrackerSuite failed against the fake: %+v", rec.Failures())
	}
}

func TestPortstest_AC3_aFatalCaseDoesNotStopTheSuite(t *testing.T) {
	rec := portstest.NewRecorder()
	portstest.NotifierSuite(rec, func() ports.Notifier { return silentNotifier{} })
	got := rec.FailedCases()
	if len(got) != 1 || !strings.Contains(got[0], "empty_event") {
		t.Errorf("failed cases = %v, want only the empty_event case", got)
	}
}

type silentNotifier struct{}

func (silentNotifier) Send(context.Context, string, string, map[string]any) error { return nil }
