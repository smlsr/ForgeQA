package s10analyze

import (
	"context"
	"testing"

	"go.opentelemetry.io/otel/attribute"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/otel"
)

func counterValue(t *testing.T, rm metricdata.ResourceMetrics, name, label, value string) int64 {
	t.Helper()
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			if m.Name != name {
				continue
			}
			sum, ok := m.Data.(metricdata.Sum[int64])
			if !ok {
				t.Fatalf("%s is %T, want a counter", name, m.Data)
			}
			for _, dp := range sum.DataPoints {
				if v, found := dp.Attributes.Value(attribute.Key(label)); found && v.AsString() == value {
					return dp.Value
				}
			}
		}
	}
	return 0
}

func TestRecord_countsClassificationsAndFailedIntegrityChecks(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	shutdown, err := otel.InitWith(context.Background(), otel.Options{
		ServiceName: "qa-worker", MetricReader: reader, Getenv: func(string) string { return "" },
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = shutdown(context.Background()) })

	record(context.Background(), common.Verdict{
		Classification: map[string]int{"product": 2, "flaky": 1},
		Integrity: []common.IntegrityCheck{
			{Check: "assertion_density", Passed: false}, {Check: "path-allowlist", Passed: true}, {Check: "assertion_density", Passed: false},
		},
	})
	var rm metricdata.ResourceMetrics
	if err := reader.Collect(context.Background(), &rm); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, label, value string
		want               int64
	}{
		{"forgeqa_classification_total", "class", "product", 2},
		{"forgeqa_classification_total", "class", "flaky", 1},
		{"forgeqa_integrity_failures_total", "check", "assertion_density", 2},
		{"forgeqa_integrity_failures_total", "check", "path-allowlist", 0},
	} {
		if got := counterValue(t, rm, tc.name, tc.label, tc.value); got != tc.want {
			t.Errorf("%s{%s=%s} = %d, want %d", tc.name, tc.label, tc.value, got, tc.want)
		}
	}
}
