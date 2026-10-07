package models

import (
	"context"
	"errors"
	"fmt"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// ProbeResult is the outcome of one logical model's one-token probe.
type ProbeResult struct {
	Logical   string `json:"logical"`
	Provider  string `json:"provider,omitempty"`
	Model     string `json:"model,omitempty"`
	OK        bool   `json:"ok"`
	LatencyMs int64  `json:"latencyMs"`
	// Error is the failure class (no_route, not_configured, rate_limited,
	// provider_error, unsupported, canceled); it never carries provider text.
	Error string `json:"error,omitempty"`
}

// Probe makes one one-token request per logical model (all of Logicals when
// none is named) with the routes of the project. A probe has no side effects:
// no ledger row, no event, no budget check.
func (r *Router) Probe(ctx context.Context, projectID string, logicals ...string) []ProbeResult {
	if len(logicals) == 0 {
		logicals = Logicals
	}
	out := make([]ProbeResult, 0, len(logicals))
	for _, logical := range logicals {
		out = append(out, r.probeOne(ctx, projectID, logical))
	}
	return out
}

func (r *Router) probeOne(ctx context.Context, projectID, logical string) ProbeResult {
	res := ProbeResult{Logical: logical}
	route, err := r.resolver.Resolve(ctx, projectID, logical)
	if err != nil {
		res.Error = errorCode(err)
		return res
	}
	res.Provider, res.Model = route.Provider, route.Model
	prov, err := r.provider(route.Provider)
	if err != nil {
		res.Error = errorCode(err)
		return res
	}
	start := time.Now()
	if logical == QAEmbed {
		_, _, err = r.embed(ctx, prov, EmbedRequest{Logical: logical, Model: route.Model, Texts: []string{"ping"}})
	} else {
		_, _, err = r.chat(ctx, prov, ChatRequest{
			Logical:     logical,
			Model:       route.Model,
			Messages:    []common.ModelMessage{{Role: "user", Content: "ping"}},
			MaxTokens:   1,
			Temperature: temperatureFor(common.ModelRequest{Logical: logical}, route),
		})
	}
	res.LatencyMs = time.Since(start).Milliseconds()
	if err != nil {
		if errors.Is(err, ErrUnsupported) {
			res.Error = "unsupported"
		} else {
			res.Error = errorCode(err)
		}
		return res
	}
	res.OK = true
	return res
}

// ReadinessCheck returns the check behind the "models" readiness entry: a
// probe of qa-planner on the platform routes and the environment default. A
// failure is meant to be reported as degraded, not as the process being down.
func (r *Router) ReadinessCheck() func(ctx context.Context) error {
	return func(ctx context.Context) error {
		res := r.probeOne(ctx, "", QAPlanner)
		if !res.OK {
			return fmt.Errorf("models: probe of %s failed: %s", QAPlanner, res.Error)
		}
		return nil
	}
}
