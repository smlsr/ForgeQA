package otel

import (
	"context"
	"fmt"
	"os"
	"sort"
	"testing"

	"github.com/rs/zerolog"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

// EnvQAEnv names the deployment environment. "prod" makes metric misuse log
// and drop the sample; "dev", "test" and any `go test` run panic instead.
const EnvQAEnv = "QA_ENV"

// meterName is the instrumentation scope of every FORGE-QA instrument.
const meterName = "forgeqa"

// getenv is replaced by tests.
var getenv = os.Getenv

// Labels are the label values of one sample, keyed by label name.
type Labels map[string]string

type instrumentSet struct {
	counters   map[string]metric.Int64Counter
	histograms map[string]metric.Float64Histogram
	gauges     map[string]metric.Float64Gauge
}

var specs = func() map[string]Instrument {
	m := make(map[string]Instrument, len(catalog))
	for _, in := range catalog {
		m[in.Name] = in
	}
	return m
}()

func newInstrumentSet(m metric.Meter) (*instrumentSet, error) {
	s := &instrumentSet{
		counters:   map[string]metric.Int64Counter{},
		histograms: map[string]metric.Float64Histogram{},
		gauges:     map[string]metric.Float64Gauge{},
	}
	for _, in := range catalog {
		var err error
		switch in.Kind {
		case KindCounter:
			s.counters[in.Name], err = m.Int64Counter(in.Name)
		case KindHistogram:
			s.histograms[in.Name], err = m.Float64Histogram(in.Name)
		case KindGauge:
			s.gauges[in.Name], err = m.Float64Gauge(in.Name)
		}
		if err != nil {
			return nil, fmt.Errorf("otel: register %s: %w", in.Name, err)
		}
	}
	return s, nil
}

func strictMisuse() bool {
	switch getenv(EnvQAEnv) {
	case "prod", "production":
		return false
	case "dev", "test":
		return true
	}
	return testing.Testing()
}

// misuse reports a metric call that the catalog does not allow. Outside prod
// it panics with msg so the offending name fails the test or the dev run; in
// prod it logs at error level and the caller drops the sample.
func misuse(log zerolog.Logger, event, name, detail string) {
	if strictMisuse() {
		panic(fmt.Sprintf("otel: %s: %s (%s)", event, name, detail))
	}
	log.Error().Str("metric", name).Str("detail", detail).Msg(event)
}

func checkLabels(log zerolog.Logger, in Instrument, labels Labels) bool {
	for k := range labels {
		if !containsString(in.Labels, k) {
			misuse(log, "unknown_metric_label", in.Name, "label "+k)
			return false
		}
	}
	return true
}

func containsString(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func attrSet(labels Labels) attribute.Set {
	keys := make([]string, 0, len(labels))
	for k := range labels {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	kvs := make([]attribute.KeyValue, 0, len(keys))
	for _, k := range keys {
		kvs = append(kvs, attribute.String(k, labels[k]))
	}
	return attribute.NewSet(kvs...)
}

// Meter returns the FORGE-QA meter of the current provider. Before Init it is
// a no-op meter. Prefer Counter, Histogram and Gauge, which check the catalog.
func Meter() metric.Meter { return current().meter }

// CounterHandle adds to one catalog counter.
type CounterHandle struct{ spec Instrument }

// Counter returns the handle of a catalog counter. An unknown name, or a name
// of another kind, panics outside prod and logs an error in prod; the handle
// then drops every sample.
func Counter(name string) CounterHandle { return CounterHandle{spec: lookup(name, KindCounter)} }

// Add adds n to the counter. Unknown label keys are rejected like unknown names.
func (h CounterHandle) Add(ctx context.Context, n int64, labels Labels) {
	st := current()
	if h.spec.Name == "" || !checkLabels(st.logger, h.spec, labels) {
		return
	}
	if c, ok := st.instruments.counters[h.spec.Name]; ok {
		c.Add(ctx, n, metric.WithAttributeSet(attrSet(labels)))
	}
}

// HistogramHandle records into one catalog histogram.
type HistogramHandle struct{ spec Instrument }

// Histogram returns the handle of a catalog histogram.
func Histogram(name string) HistogramHandle {
	return HistogramHandle{spec: lookup(name, KindHistogram)}
}

// Record adds one observation.
func (h HistogramHandle) Record(ctx context.Context, v float64, labels Labels) {
	st := current()
	if h.spec.Name == "" || !checkLabels(st.logger, h.spec, labels) {
		return
	}
	if hist, ok := st.instruments.histograms[h.spec.Name]; ok {
		hist.Record(ctx, v, metric.WithAttributeSet(attrSet(labels)))
	}
}

// GaugeHandle sets one catalog gauge.
type GaugeHandle struct{ spec Instrument }

// Gauge returns the handle of a catalog gauge.
func Gauge(name string) GaugeHandle { return GaugeHandle{spec: lookup(name, KindGauge)} }

// Set records the current value.
func (h GaugeHandle) Set(ctx context.Context, v float64, labels Labels) {
	st := current()
	if h.spec.Name == "" || !checkLabels(st.logger, h.spec, labels) {
		return
	}
	if g, ok := st.instruments.gauges[h.spec.Name]; ok {
		g.Record(ctx, v, metric.WithAttributeSet(attrSet(labels)))
	}
}

func lookup(name string, want Kind) Instrument {
	in, ok := specs[name]
	switch {
	case !ok:
		misuse(current().logger, "unknown_metric", name, "not in the catalog")
		return Instrument{}
	case in.Kind != want:
		misuse(current().logger, "wrong_metric_kind", name, "is a "+string(in.Kind)+", not a "+string(want))
		return Instrument{}
	}
	return in
}
