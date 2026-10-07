package models

import (
	"context"
	"sync"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/otel"
)

// Metric names, rows of the forgeqa_* catalog in pkg/util/otel.
const (
	// MetricModelTokens counts tokens by model (logical name) and direction (in, out).
	MetricModelTokens = "forgeqa_model_tokens_total"
	// MetricStageCost counts spend in USD micros by stage and model.
	MetricStageCost = "forgeqa_stage_cost_usd_micros"
	// MetricBudgetStops counts calls refused by the run budget, by project_id.
	MetricBudgetStops = "forgeqa_budget_stops_total"
)

// Metrics receives the router's counters.
type Metrics interface {
	// ModelTokens adds n tokens in direction "in" or "out" for a logical model.
	ModelTokens(ctx context.Context, model, direction string, n int64)
	// StageCost adds micros of spend for a stage and a logical model.
	StageCost(ctx context.Context, stage, model string, micros int64)
	// BudgetStop counts one call refused by the run budget.
	BudgetStop(ctx context.Context, projectID string)
}

// OTelMetrics writes to the OpenTelemetry instruments of pkg/util/otel. It is
// a no-op until otel.Init has run.
type OTelMetrics struct{}

// ModelTokens implements Metrics.
func (OTelMetrics) ModelTokens(ctx context.Context, model, direction string, n int64) {
	otel.Counter(MetricModelTokens).Add(ctx, n, otel.Labels{"model": model, "direction": direction})
}

// StageCost implements Metrics.
func (OTelMetrics) StageCost(ctx context.Context, stage, model string, micros int64) {
	otel.Counter(MetricStageCost).Add(ctx, micros, otel.Labels{"stage": stage, "model": model})
}

// BudgetStop implements Metrics.
func (OTelMetrics) BudgetStop(ctx context.Context, projectID string) {
	otel.Counter(MetricBudgetStops).Add(ctx, 1, otel.Labels{"project_id": projectID})
}

// Counters is a goroutine-safe in-memory Metrics that tests read.
type Counters struct {
	mu sync.Mutex
	m  map[string]int64
}

// NewCounters returns empty Counters.
func NewCounters() *Counters { return &Counters{m: map[string]int64{}} }

func (c *Counters) add(key string, n int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.m[key] += n
}

// ModelTokens implements Metrics.
func (c *Counters) ModelTokens(_ context.Context, model, direction string, n int64) {
	c.add(MetricModelTokens+"|"+model+"|"+direction, n)
}

// StageCost implements Metrics.
func (c *Counters) StageCost(_ context.Context, stage, model string, micros int64) {
	c.add(MetricStageCost+"|"+stage+"|"+model, micros)
}

// BudgetStop implements Metrics.
func (c *Counters) BudgetStop(_ context.Context, projectID string) {
	c.add(MetricBudgetStops+"|"+projectID, 1)
}

// Value returns the counter for a metric name and its label values in the
// order of the catalog (model, direction; stage, model; project_id).
func (c *Counters) Value(name string, labels ...string) int64 {
	key := name
	for _, l := range labels {
		key += "|" + l
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.m[key]
}
