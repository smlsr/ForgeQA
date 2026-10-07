package main

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

const (
	checkOK     = "ok"
	checkFailed = "fail"
	// checkDegraded is the status of a non-fatal check that failed: /readyz
	// still answers 200 and shows the check as degraded.
	checkDegraded = "degraded"
	checkBudget   = 3 * time.Second
)

// CheckFunc reports whether one dependency is reachable. It returns nil when healthy.
type CheckFunc func(ctx context.Context) error

// Registry holds the readiness checks behind GET /readyz. Later tickets register
// their dependency (db, bus, objstore, vault) from cmd/qa-api/wire.go.
type Registry struct {
	mu     sync.RWMutex
	names  []string
	checks map[string]CheckFunc
	// soft names the checks whose failure is reported as degraded.
	soft map[string]bool
}

// CheckResult is the outcome of one readiness check.
type CheckResult struct {
	Name   string
	Status string
	// Latency is how long the check took, degraded or failed ones included.
	Latency time.Duration
	Err     error
}

// NewRegistry returns an empty registry; /readyz is ok while it stays empty.
func NewRegistry() *Registry {
	return &Registry{checks: map[string]CheckFunc{}}
}

// Register adds a named check. Names are unique and non-empty.
func (r *Registry) Register(name string, check CheckFunc) error {
	if name == "" {
		return errors.New("readiness: check name is empty")
	}
	if check == nil {
		return fmt.Errorf("readiness: check %q is nil", name)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, dup := r.checks[name]; dup {
		return fmt.Errorf("readiness: check %q already registered", name)
	}
	r.checks[name] = check
	r.names = append(r.names, name)
	return nil
}

// RegisterDegradable adds a named check whose failure does not make /readyz
// unavailable: the check reports "degraded" and the process stays ready. The
// model router uses it, because a provider outage must not stop qa-api serving.
func (r *Registry) RegisterDegradable(name string, check CheckFunc) error {
	if err := r.Register(name, check); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.soft == nil {
		r.soft = map[string]bool{}
	}
	r.soft[name] = true
	return nil
}

// Run executes every check in registration order within one shared time budget.
// ok is false when any check failed.
func (r *Registry) Run(ctx context.Context) (results []CheckResult, ok bool) {
	r.mu.RLock()
	names := append([]string(nil), r.names...)
	soft := make(map[string]bool, len(r.soft))
	for name := range r.soft {
		soft[name] = true
	}
	checks := make(map[string]CheckFunc, len(r.checks))
	for name, check := range r.checks {
		checks[name] = check
	}
	r.mu.RUnlock()

	ctx, cancel := context.WithTimeout(ctx, checkBudget)
	defer cancel()

	ok = true
	results = make([]CheckResult, 0, len(names))
	for _, name := range names {
		res := CheckResult{Name: name, Status: checkOK}
		started := time.Now()
		err := checks[name](ctx)
		res.Latency = time.Since(started)
		if err != nil {
			if soft[name] {
				res.Status = checkDegraded
			} else {
				res.Status = checkFailed
				res.Err = err
				ok = false
			}
		}
		results = append(results, res)
	}
	return results, ok
}
