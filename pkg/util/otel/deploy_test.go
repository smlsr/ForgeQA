package otel

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

type collectorConfig struct {
	Receivers  map[string]any `yaml:"receivers"`
	Processors map[string]any `yaml:"processors"`
	Exporters  map[string]any `yaml:"exporters"`
	Service    struct {
		Pipelines map[string]struct {
			Receivers  []string `yaml:"receivers"`
			Processors []string `yaml:"processors"`
			Exporters  []string `yaml:"exporters"`
		} `yaml:"pipelines"`
	} `yaml:"service"`
}

func loadCollector(t *testing.T, name string) (collectorConfig, string) {
	t.Helper()
	raw, err := os.ReadFile(repoFile(t, "deploy", "otel", name))
	if err != nil {
		t.Fatal(err)
	}
	var cfg collectorConfig
	if err := yaml.Unmarshal(raw, &cfg); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return cfg, string(raw)
}

func TestOtel_CollectorConfigs(t *testing.T) {
	for _, name := range []string{"collector.yaml", "collector.local.yaml"} {
		t.Run(name, func(t *testing.T) {
			cfg, _ := loadCollector(t, name)
			if _, ok := cfg.Receivers["otlp"]; !ok {
				t.Error("otlp receiver missing")
			}
			for _, p := range []string{"batch", "memory_limiter"} {
				if _, ok := cfg.Processors[p]; !ok {
					t.Errorf("processor %s missing", p)
				}
			}
			if _, ok := cfg.Exporters["debug"]; !ok {
				t.Error("debug (logging) exporter missing")
			}
			for _, pipe := range []string{"traces", "metrics"} {
				p, ok := cfg.Service.Pipelines[pipe]
				if !ok {
					t.Fatalf("pipeline %s missing", pipe)
				}
				if len(p.Processors) == 0 || p.Processors[0] != "memory_limiter" || p.Processors[len(p.Processors)-1] != "batch" {
					t.Errorf("%s processors = %v, want memory_limiter first and batch last", pipe, p.Processors)
				}
				for _, e := range p.Exporters {
					if _, ok := cfg.Exporters[e]; !ok {
						t.Errorf("%s uses undefined exporter %s", pipe, e)
					}
				}
			}
		})
	}
}

func TestOtel_DatadogOnlyOnTheCollector(t *testing.T) {
	cfg, raw := loadCollector(t, "collector.yaml")
	if _, ok := cfg.Exporters["datadog"]; !ok {
		t.Fatal("datadog exporter missing from collector.yaml")
	}
	if !strings.Contains(raw, "${env:DD_API_KEY}") {
		t.Error("the API key must come from env DD_API_KEY")
	}
	if strings.Contains(raw, "api_key") && !strings.Contains(raw, "${env:") {
		t.Error("no literal API key")
	}
	local, _ := loadCollector(t, "collector.local.yaml")
	if _, ok := local.Exporters["datadog"]; ok {
		t.Error("the compose pipeline must not need a Datadog key")
	}
}

func TestOtel_MonitorsListEveryAlert(t *testing.T) {
	raw, err := os.ReadFile(repoFile(t, "deploy", "otel", "monitors.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Stage error rate", "Manual SLA breach", "Budget stop", "Bus consumer lag", "Webhook signature failures", "Integrity failure"} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("monitors.md lacks the %q alert", want)
		}
	}
}

// The token is assembled so this file does not trip the gate it tests.
const ddTracer = "gopkg.in/Data" + "Dog/dd-" + "trace-go.v1/ddtrace/tracer"

func runForbidden(t *testing.T, root string) (string, int) {
	t.Helper()
	cmd := exec.Command("bash", repoFile(t, "scripts", "forbidden.sh"), root)
	out, err := cmd.CombinedOutput()
	if err == nil {
		return string(out), 0
	}
	var ee *exec.ExitError
	if !errors.As(err, &ee) {
		t.Fatalf("run forbidden.sh: %v", err)
	}
	return string(out), ee.ExitCode()
}

func TestOtel_AC5_ForbiddenGateRejectsDatadogTracer(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash missing")
	}
	tree := t.TempDir()
	scratch := filepath.Join(tree, "pkg", "scratch", "scratch.go")
	if err := os.MkdirAll(filepath.Dir(scratch), 0o750); err != nil {
		t.Fatal(err)
	}
	src := "package scratch\n\nimport _ \"" + ddTracer + "\"\n"
	if err := os.WriteFile(scratch, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	out, code := runForbidden(t, tree)
	if code == 0 {
		t.Fatalf("forbidden.sh passed a file importing the Datadog tracer: %s", out)
	}
	if !strings.Contains(out, "pkg/scratch/scratch.go") || !strings.Contains(out, "dd-"+"trace-go") {
		t.Fatalf("output must name the file and token, got: %s", out)
	}

	clean := t.TempDir()
	if err := os.MkdirAll(filepath.Join(clean, "pkg", "ok"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(clean, "pkg", "ok", "ok.go"), []byte("package ok\n\nimport _ \"go.opentelemetry.io/otel\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, code := runForbidden(t, clean); code != 0 {
		t.Fatalf("an OpenTelemetry import must pass the gate: %s", out)
	}
}

func TestOtel_AC5_RepositoryPassesForbiddenGate(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash missing")
	}
	if out, code := runForbidden(t, repoFile(t)); code != 0 {
		t.Fatalf("make forbidden fails on this tree: %s", out)
	}
}
