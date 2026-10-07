package models

import (
	"context"
	"errors"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// ProbeResult is the outcome of a one-token completion on one logical model.
type ProbeResult struct {
	Logical   string `json:"logical"`
	Provider  string `json:"provider,omitempty"`
	Model     string `json:"model,omitempty"`
	OK        bool   `json:"ok"`
	LatencyMs int64  `json:"latencyMs"`
	// Error is a short code (rate_limited, provider_unavailable, ...), never a
	// provider message.
	Error string `json:"error,omitempty"`
}

// Probe sends one one-token completion (an embedding of one word for qa-embed)
// through the route of logical for projectID and reports the latency. It
// retries nothing, checks no budget and writes no ledger row or event.
func (r *Router) Probe(ctx context.Context, projectID, logical string) ProbeResult {
	out := ProbeResult{Logical: logical}
	rt, err := r.resolver.Resolve(ctx, projectID, logical)
	if err != nil {
		out.Error = errorCode(err)
		return out
	}
	out.Provider, out.Model = rt.Provider, rt.Model
	prov, err := r.provider(rt)
	if err != nil {
		out.Error = errorCode(err)
		return out
	}
	start := time.Now()
	if logical == LogicalEmbed {
		_, err = prov.Embed(ctx, rt, []string{"ping"})
	} else {
		_, err = prov.Complete(ctx, rt, Call{
			Model: rt.Model, Messages: []common.ModelMessage{{Role: "user", Content: "ping"}},
			MaxTokens: 1, Attempt: 1, PromptHash: PromptHash(common.ModelRequest{Logical: logical, Messages: []common.ModelMessage{{Role: "user", Content: "ping"}}}),
		})
	}
	out.LatencyMs = time.Since(start).Milliseconds()
	if err != nil {
		out.Error = errorCode(err)
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			out.Error = "timeout"
		}
		return out
	}
	out.OK = true
	return out
}

// ProbeAll probes every logical model that has a route.
func (r *Router) ProbeAll(ctx context.Context, projectID string) []ProbeResult {
	out := make([]ProbeResult, 0, len(Logicals))
	for _, l := range Logicals {
		res := r.Probe(ctx, projectID, l)
		if res.Error == "no_route" {
			continue
		}
		out = append(out, res)
	}
	return out
}

// ReadyCheck returns the readiness check named "models": a probe of qa-planner
// on the platform route. A failure is reported by the caller as degraded, not
// as unavailable.
func (r *Router) ReadyCheck() func(ctx context.Context) error {
	return func(ctx context.Context) error {
		res := r.Probe(ctx, "", LogicalPlanner)
		if res.OK {
			return nil
		}
		return errors.New("models: qa-planner probe failed: " + res.Error)
	}
}
