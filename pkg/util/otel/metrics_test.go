package otel

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"go.opentelemetry.io/otel/sdk/metric/metricdata"
)

func mustPanicWith(t *testing.T, want string, fn func()) {
	t.Helper()
	defer func() {
		r := recover()
		if r == nil {
			t.Fatalf("no panic, want one naming %q", want)
		}
		if msg, _ := r.(string); !strings.Contains(msg, want) {
			t.Fatalf("panic %q does not name %q", msg, want)
		}
	}()
	fn()
}

func TestOtel_AC4_UnknownMetricOrLabel(t *testing.T) {
	h := newHarness(t, map[string]string{})
	ctx := context.Background()

	t.Run("go test panics with the offending name", func(t *testing.T) {
		mustPanicWith(t, "forgeqa_nope_total", func() { Counter("forgeqa_nope_total").Add(ctx, 1, nil) })
		mustPanicWith(t, "badlabel", func() {
			Counter("forgeqa_budget_stops_total").Add(ctx, 1, Labels{"badlabel": "x"})
		})
		mustPanicWith(t, "forgeqa_http_request_ms", func() { Counter("forgeqa_http_request_ms") })
		mustPanicWith(t, "forgeqa_voice_wer", func() { Histogram("forgeqa_voice_wer").Record(ctx, 1, Labels{"zzz": "x"}) })
		mustPanicWith(t, "forgeqa_clarifications_open", func() { Gauge("forgeqa_clarifications_open").Set(ctx, 1, Labels{"zzz": "x"}) })
	})

	t.Run("QA_ENV=prod logs error and drops the sample", func(t *testing.T) {
		old := getenv
		getenv = envOf(map[string]string{EnvQAEnv: "prod"})
		t.Cleanup(func() { getenv = old })

		h.logs.Reset()
		Counter("forgeqa_nope_total").Add(ctx, 1, nil)
		Counter("forgeqa_budget_stops_total").Add(ctx, 1, Labels{"badlabel": "x"})
		Counter("forgeqa_budget_stops_total").Add(ctx, 1, Labels{"project_id": "p1"})

		logs := h.logs.String()
		for _, want := range []string{`"level":"error"`, "unknown_metric", "forgeqa_nope_total", "unknown_metric_label", "badlabel"} {
			if !strings.Contains(logs, want) {
				t.Errorf("log lacks %q: %s", want, logs)
			}
		}
		m, ok := h.metric(t, "forgeqa_budget_stops_total")
		if !ok {
			t.Fatal("the valid sample must still be recorded")
		}
		sum := m.Data.(metricdata.Sum[int64])
		if len(sum.DataPoints) != 1 || sum.DataPoints[0].Value != 1 {
			t.Fatalf("data points = %+v, want exactly the one valid sample", sum.DataPoints)
		}
		if _, ok := h.metric(t, "forgeqa_nope_total"); ok {
			t.Fatal("the unknown metric must not be exported")
		}
	})
}

func TestOtel_MetricHandlesRecord(t *testing.T) {
	h := newHarness(t, map[string]string{})
	ctx := context.Background()
	Counter("forgeqa_model_tokens_total").Add(ctx, 7, Labels{"model": "m", "direction": "in"})
	Histogram("forgeqa_stage_duration_ms").Record(ctx, 12.5, Labels{"stage": "s", "status": "ok"})
	Gauge("forgeqa_manual_queue_depth").Set(ctx, 3, Labels{"project_id": "p", "state": "open"})

	if m, ok := h.metric(t, "forgeqa_model_tokens_total"); !ok || m.Data.(metricdata.Sum[int64]).DataPoints[0].Value != 7 {
		t.Errorf("counter not recorded: %+v", m)
	}
	if m, ok := h.metric(t, "forgeqa_stage_duration_ms"); !ok || m.Data.(metricdata.Histogram[float64]).DataPoints[0].Sum != 12.5 {
		t.Errorf("histogram not recorded: %+v", m)
	}
	if m, ok := h.metric(t, "forgeqa_manual_queue_depth"); !ok || m.Data.(metricdata.Gauge[float64]).DataPoints[0].Value != 3 {
		t.Errorf("gauge not recorded: %+v", m)
	}
	if Meter() == nil {
		t.Error("Meter() must never be nil")
	}
}

func TestOtel_MetricsBeforeInitAreNoOps(t *testing.T) {
	Counter("forgeqa_budget_stops_total").Add(context.Background(), 1, Labels{"project_id": "p"})
	_, sp := StartSpan(context.Background(), "api", "op")
	sp.End()
}

func TestOtel_StrictMisuseByEnvironment(t *testing.T) {
	old := getenv
	t.Cleanup(func() { getenv = old })
	for env, want := range map[string]bool{"prod": false, "production": false, "dev": true, "test": true, "": true} {
		getenv = envOf(map[string]string{EnvQAEnv: env})
		if got := strictMisuse(); got != want {
			t.Errorf("QA_ENV=%q: strict = %v, want %v", env, got, want)
		}
	}
	getenv = envOf(map[string]string{EnvQAEnv: "staging"})
	if !strictMisuse() {
		t.Error("under go test every environment but prod is strict")
	}
}

var catalogRow = regexp.MustCompile("^\\|\\s*(forgeqa_[^|]+?)\\s*\\|\\s*(counter|histogram|gauge)\\s*\\|\\s*(.+?)\\s*\\|\\s*$")

// specTable parses the metric catalog table of OTEL.md into name -> kind and labels.
// "forgeqa_bus_published_total / consumed_total" lists two metrics: the later
// names replace the last two words (verb and unit) of the first.
func specTable(t *testing.T, md string) map[string]Instrument {
	t.Helper()
	out := map[string]Instrument{}
	for _, line := range strings.Split(md, "\n") {
		m := catalogRow.FindStringSubmatch(strings.TrimSpace(line))
		if m == nil {
			continue
		}
		var labels []string
		for _, l := range strings.Split(m[3], ",") {
			l = strings.TrimSpace(l)
			if i := strings.Index(l, "("); i >= 0 {
				l = l[:i]
			}
			if l != "" {
				labels = append(labels, l)
			}
		}
		sort.Strings(labels)
		names := strings.Split(m[1], "/")
		first := strings.TrimSpace(names[0])
		words := strings.Split(first, "_")
		prefix := strings.Join(words[:len(words)-2], "_")
		for i, n := range names {
			n = strings.TrimSpace(n)
			if i > 0 {
				n = prefix + "_" + n
			}
			out[n] = Instrument{Name: n, Kind: Kind(m[2]), Labels: labels}
		}
	}
	return out
}

func repoFile(t *testing.T, rel ...string) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return filepath.Join(append([]string{dir}, rel...)...)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found above the test directory")
		}
		dir = parent
	}
}

func TestOtel_CatalogMatchesSpecTable(t *testing.T) {
	path := repoFile(t, "docs", "technical", "contracts", "OTEL.md")
	if _, err := os.Stat(path); err != nil {
		path = repoFile(t, "FORGEQA", "spec", "OTEL.md")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := specTable(t, string(raw))
	if len(want) == 0 {
		t.Fatalf("no catalog rows parsed from %s", path)
	}
	got := map[string]Instrument{}
	for _, in := range Catalog() {
		sort.Strings(in.Labels)
		got[in.Name] = in
	}
	for name, w := range want {
		g, ok := got[name]
		switch {
		case !ok:
			t.Errorf("%s is in the spec table but not in the catalog", name)
		case g.Kind != w.Kind:
			t.Errorf("%s kind = %s, spec says %s", name, g.Kind, w.Kind)
		case strings.Join(g.Labels, ",") != strings.Join(w.Labels, ","):
			t.Errorf("%s labels = %v, spec says %v", name, g.Labels, w.Labels)
		}
	}
	for name := range got {
		if _, ok := want[name]; !ok {
			t.Errorf("%s is in the catalog but not in the spec table", name)
		}
	}
}

func TestOtel_CatalogCopyIsIndependent(t *testing.T) {
	c := Catalog()
	c[0].Labels[0] = "mutated"
	if Catalog()[0].Labels[0] == "mutated" {
		t.Fatal("Catalog must return a copy")
	}
}
