package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"
)

const (
	checkOK     = "ok"
	checkFailed = "failed"
	checkBudget = 3 * time.Second
)

// checkFunc reports whether one dependency is reachable. It returns nil when healthy.
type checkFunc func(ctx context.Context) error

// readiness holds the checks behind GET /readyz, in registration order.
type readiness struct {
	mu     sync.RWMutex
	names  []string
	checks map[string]checkFunc
}

func newReadiness() *readiness { return &readiness{checks: map[string]checkFunc{}} }

func (r *readiness) register(name string, check checkFunc) error {
	if name == "" || check == nil {
		return errors.New("readiness: a check needs a name and a function")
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

type checkResult struct {
	name   string
	status string
	err    error
}

// run executes every check within one shared time budget.
func (r *readiness) run(ctx context.Context) (results []checkResult, ok bool) {
	r.mu.RLock()
	names := append([]string(nil), r.names...)
	checks := make(map[string]checkFunc, len(r.checks))
	for k, v := range r.checks {
		checks[k] = v
	}
	r.mu.RUnlock()

	ctx, cancel := context.WithTimeout(ctx, checkBudget)
	defer cancel()
	ok = true
	for _, name := range names {
		res := checkResult{name: name, status: checkOK}
		if err := checks[name](ctx); err != nil {
			res.status, res.err, ok = checkFailed, err, false
		}
		results = append(results, res)
	}
	return results, ok
}

// daprHealthCheck reports whether the Dapr sidecar finished initialising its
// components. /v1.0/healthz/outbound does not wait for this app, so readiness
// cannot deadlock on the sidecar probing the app.
func daprHealthCheck(client *http.Client, httpPort string) checkFunc {
	url := "http://127.0.0.1:" + httpPort + "/v1.0/healthz/outbound"
	return func(ctx context.Context) error {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody)
		if err != nil {
			return err
		}
		resp, err := client.Do(req)
		if err != nil {
			return fmt.Errorf("dapr sidecar: %w", err)
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode/100 != 2 {
			return fmt.Errorf("dapr sidecar: status %d", resp.StatusCode)
		}
		return nil
	}
}
