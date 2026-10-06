// Package portstest holds one conformance suite per port in pkg/lib/ports. A
// ticket that implements a port runs the matching suite against its real code:
//
//	portstest.TrackerSuite(t, func() ports.Tracker { return newJiraForTest(t) })
//
// The fake in pkg/lib/ports/fakes passes every suite, so the suite states the
// reference behaviour. A suite uses only the port under test, so it needs no
// seed data; behaviour that needs seeding is tested by the implementation itself.
package portstest

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
)

// T is the part of *testing.T a suite uses. *testing.T satisfies it, and so does
// Recorder, which lets a test assert that a suite fails against a broken
// implementation.
type T interface {
	Helper()
	Errorf(format string, args ...any)
	Fatalf(format string, args ...any)
	Logf(format string, args ...any)
	Name() string
}

// Failure is one failed check of a suite, with the case that raised it.
type Failure struct {
	Case    string
	Message string
}

// Recorder is a T that collects failures instead of failing a test.
type Recorder struct {
	mu       sync.Mutex
	failures []Failure
}

// NewRecorder returns an empty Recorder.
func NewRecorder() *Recorder { return &Recorder{} }

// Failed reports whether any check failed.
func (r *Recorder) Failed() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.failures) > 0
}

// Failures returns every failed check in the order it happened.
func (r *Recorder) Failures() []Failure {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]Failure(nil), r.failures...)
}

// FailedCases returns the names of the cases that failed.
func (r *Recorder) FailedCases() []string {
	seen := map[string]bool{}
	var out []string
	for _, f := range r.Failures() {
		if !seen[f.Case] {
			seen[f.Case] = true
			out = append(out, f.Case)
		}
	}
	return out
}

func (r *Recorder) add(c, msg string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.failures = append(r.failures, Failure{Case: c, Message: msg})
}

// Helper is a no-op.
func (r *Recorder) Helper() {}

// Name returns the root name.
func (r *Recorder) Name() string { return "recorder" }

// Logf discards the message.
func (r *Recorder) Logf(string, ...any) {}

// Errorf records a failure outside any case.
func (r *Recorder) Errorf(format string, args ...any) { r.add("", fmt.Sprintf(format, args...)) }

// Fatalf records a failure outside any case and stops the suite.
func (r *Recorder) Fatalf(format string, args ...any) {
	r.add("", fmt.Sprintf(format, args...))
	panic(stopCase{})
}

type stopCase struct{}

type caseT struct {
	root *Recorder
	name string
}

func (c *caseT) Helper()                   {}
func (c *caseT) Name() string              { return c.name }
func (c *caseT) Logf(string, ...any)       {}
func (c *caseT) Errorf(f string, a ...any) { c.root.add(c.name, fmt.Sprintf(f, a...)) }
func (c *caseT) Fatalf(f string, a ...any) {
	c.root.add(c.name, fmt.Sprintf(f, a...))
	panic(stopCase{})
}

// run executes one named case. Under *testing.T it is a subtest; under a
// Recorder it runs inline and a Fatalf ends only that case.
func run(t T, name string, fn func(T)) {
	t.Helper()
	switch tt := t.(type) {
	case *testing.T:
		tt.Run(name, func(sub *testing.T) { fn(sub) })
	case *Recorder:
		runRecorded(&caseT{root: tt, name: name}, fn)
	case *caseT:
		runRecorded(&caseT{root: tt.root, name: tt.name + "/" + name}, fn)
	default:
		fn(t)
	}
}

func runRecorded(c *caseT, fn func(T)) {
	defer func() {
		if p := recover(); p != nil {
			if _, ok := p.(stopCase); !ok {
				panic(p)
			}
		}
	}()
	fn(c)
}

func ctx() context.Context { return context.Background() }

func fatalIf(t T, err error, what string) {
	t.Helper()
	if err != nil {
		t.Fatalf("%s: unexpected error: %v", what, err)
	}
}

func wantErr(t T, err error, target error, what string) {
	t.Helper()
	if err == nil {
		t.Fatalf("%s: want %v, got no error", what, target)
	}
	if !isErr(err, target) {
		t.Fatalf("%s: want %v, got %v", what, target, err)
	}
}

func isErr(err, target error) bool { return errors.Is(err, target) }

func contains(haystack []string, needle string) bool {
	for _, h := range haystack {
		if h == needle {
			return true
		}
	}
	return false
}

func containsText(s, sub string) bool { return strings.Contains(s, sub) }
