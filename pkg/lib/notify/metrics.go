package notify

import (
	"sort"
	"strings"
	"sync"
)

// Metric names of the notifier. Labels are in the comments.
const (
	// MetricSent counts deliveries that succeeded. Labels: channel, event.
	MetricSent = "forgeqa_notify_sent_total"
	// MetricFailed counts deliveries that failed after their retries. Labels: channel, event.
	MetricFailed = "forgeqa_notify_failed_total"
	// MetricRateLimited counts notifications dropped by the per-project limit. Label: project_id.
	MetricRateLimited = "forgeqa_notify_rate_limited_total"
)

// Metrics receives counter increments. The telemetry wiring supplies an
// OpenTelemetry meter behind this interface; Counters is the in-memory one.
type Metrics interface {
	// Inc adds one to the counter name with the given label name/value pairs.
	Inc(name string, labels ...string)
}

type noopMetrics struct{}

func (noopMetrics) Inc(string, ...string) {}

// Counters is a goroutine-safe in-memory Metrics.
type Counters struct {
	mu sync.Mutex
	m  map[string]int64
}

// NewCounters returns an empty Counters.
func NewCounters() *Counters { return &Counters{m: map[string]int64{}} }

// Inc adds one to the counter.
func (c *Counters) Inc(name string, labels ...string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.m[counterKey(name, labels)]++
}

// Value returns the counter for exactly these label pairs, 0 when never incremented.
func (c *Counters) Value(name string, labels ...string) int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.m[counterKey(name, labels)]
}

func counterKey(name string, labels []string) string {
	pairs := make([]string, 0, len(labels)/2)
	for i := 0; i+1 < len(labels); i += 2 {
		pairs = append(pairs, labels[i]+"="+labels[i+1])
	}
	sort.Strings(pairs)
	return name + "{" + strings.Join(pairs, ",") + "}"
}
