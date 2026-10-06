package bus

import (
	"sort"
	"strings"
	"sync"
)

// Metric names of the bus; labels are in the comments. They match the metric
// catalog in docs/technical/contracts/OTEL.md.
const (
	// MetricPublished counts events sent to the sidecar. Label: type.
	MetricPublished = "forgeqa_bus_published_total"
	// MetricConsumed counts deliveries by outcome. Labels: type, status
	// (ok, deduped, dropped, retry).
	MetricConsumed = "forgeqa_bus_consumed_total"
	// MetricDedupeHits counts redeliveries acknowledged without running the
	// handler. Label: type.
	MetricDedupeHits = "forgeqa_bus_dedupe_hits_total"
)

// Values of the status label on MetricConsumed.
const (
	ConsumedOK      = "ok"
	ConsumedDeduped = "deduped"
	ConsumedDropped = "dropped"
	ConsumedRetry   = "retry"
)

// Metrics receives counter increments. The telemetry wiring supplies an
// OpenTelemetry meter behind this interface; Counters is the in-memory one.
// labels is a flat list of key, value pairs.
type Metrics interface {
	// Inc adds one to the counter name with the given label pairs.
	Inc(name string, labels ...string)
}

// Counters is a goroutine-safe in-memory Metrics. It is the default sink and
// what tests read.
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

type noopMetrics struct{}

func (noopMetrics) Inc(string, ...string) {}
