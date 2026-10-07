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
	checkFailed = "failed"
	checkBudget = 3 * time.Second
)

// CheckFunc reports whether one dependency is reachable. It returns nil when healthy.
type CheckFunc func(ctx context.Context) error

// Registry holds the readiness checks behind GET /readyz. Later tickets register
// their dependency (db, bus, objstore, vault) from cmd/qa-api/wire.go.
type Registry struct {
	mu     sync.RWMutex
	names  []string
	checks map[string]CheckFunc
}

// CheckResult is the outcome of one readiness check.
type CheckResult struct {
	Name   string
	Status string
	Err    error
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

// Run executes every check in registration order within one shared time budget.
// ok is false when any check failed.
func (r *Registry) Run(ctx context.Context) (results []CheckResult, ok bool) {
	r.mu.RLock()
	names := append([]string(nil), r.names...)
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
		if err := checks[name](ctx); err != nil {
			res.Status = checkFailed
			res.Err = err
			ok = false
		}
		results = append(results, res)
	}
	return results, ok
}
