package models_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/portstest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/otel"
)

type withProject struct {
	r *models.Router
}

func (w withProject) Complete(ctx context.Context, req common.ModelRequest) (common.ModelResponse, error) {
	return w.r.Complete(models.WithWork(ctx, models.Work{ProjectID: project}), req)
}

func (w withProject) Embed(ctx context.Context, logical string, texts []string) ([][]float32, error) {
	return w.r.Embed(models.WithWork(ctx, models.Work{ProjectID: project}), logical, texts)
}

func TestModels_AC6_RouterPassesThePortConformanceSuite(t *testing.T) {
	portstest.ModelsSuite(t, func() ports.Models {
		r := newRig(t, withRoutes(
			models.Route{ProjectID: project, Logical: models.QAPlanner, Provider: models.ProviderMock, Model: "mock-planner"},
			models.Route{ProjectID: project, Logical: models.QAEmbed, Provider: models.ProviderMock, Model: "mock-embed"},
		))
		r.mock.Default(models.MockReply{Text: `{"ok":true}`})
		return withProject{r.router}
	})
}

func TestModels_AC6_MemoryLedgerPassesThePortConformanceSuite(t *testing.T) {
	portstest.LedgerSinkSuite(t, func() ports.LedgerSink { return &models.MemoryLedger{} })
}

func TestModels_AC6_ProbeCoversEveryLogicalWithoutSideEffects(t *testing.T) {
	var rows []models.Route
	for _, l := range models.Logicals {
		rows = append(rows, models.Route{Logical: l, Provider: models.ProviderMock, Model: "m-" + l})
	}
	rows = append(rows, models.Route{ProjectID: project, Logical: models.QAJudge, Provider: models.ProviderAzure, Model: "deploy"})
	r := newRig(t, withRoutes(rows...))
	r.mock.Default(models.MockReply{Text: "pong"})

	results := r.router.Probe(r.ctx, project)
	mustEqual(t, "results", len(results), len(models.Logicals))
	for _, res := range results {
		switch res.Logical {
		case models.QAJudge:
			if res.OK || res.Error != "not_configured" || res.Provider != models.ProviderAzure {
				t.Errorf("judge probe on an unconfigured azure route = %+v, want a not_configured result", res)
			}
		default:
			if !res.OK || res.Provider != models.ProviderMock || res.Model != "m-"+res.Logical {
				t.Errorf("probe of %s = %+v", res.Logical, res)
			}
		}
	}
	mustEqual(t, "ledger rows", len(r.ledger.Entries()), 0)
	mustEqual(t, "bus events", len(r.bus.Events()), 0)
	for _, c := range r.mock.Calls() {
		mustEqual(t, "probe asks for one token", c.MaxTokens, 1)
	}
}

func TestModels_AC6_ProbeReportsMissingRoutesAndOneNamedLogical(t *testing.T) {
	r := newRig(t, withRoutes())
	res := r.router.Probe(r.ctx, project, models.QAPlanner)
	if len(res) != 1 || res[0].OK || res[0].Error != "no_route" {
		t.Fatalf("probe = %+v, want one no_route result", res)
	}
}

func TestModels_AC6_ReadinessChecksQAPlannerOnPlatformRoutes(t *testing.T) {
	r := newRig(t, withRoutes(models.Route{Logical: models.QAPlanner, Provider: models.ProviderMock, Model: "p"}))
	r.mock.Default(models.MockReply{Text: "pong"})
	if err := r.router.ReadinessCheck()(context.Background()); err != nil {
		t.Fatalf("readiness: %v", err)
	}
	broken := newRig(t, withRoutes())
	if err := broken.router.ReadinessCheck()(context.Background()); err == nil {
		t.Fatal("readiness passed with no qa-planner route")
	}
}

func TestModels_AC6_DebugDumpWritesBodiesOnlyInDev(t *testing.T) {
	for _, env := range []string{"dev", "prod"} {
		t.Run(env, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "dump")
			r := newRig(t, withConfig(models.Config{Env: env, DebugDumpDir: dir}))
			r.mock.Default(models.MockReply{Text: "the answer is 42"})
			req := judgeRequest("")
			req.Messages[0].Content = "dump me " + sentinel
			if _, err := r.router.Complete(r.ctx, req); err != nil {
				t.Fatal(err)
			}
			entries, _ := os.ReadDir(dir)
			if env != "dev" {
				mustEqual(t, "files outside dev", len(entries), 0)
				return
			}
			mustEqual(t, "files in dev", len(entries), 1)
			raw, err := os.ReadFile(filepath.Join(dir, entries[0].Name()))
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(raw), sentinel) || !strings.Contains(string(raw), "the answer is 42") {
				t.Fatalf("dump lacks the bodies: %s", raw)
			}
			info, _ := entries[0].Info()
			mustEqual(t, "file mode", info.Mode().Perm(), os.FileMode(0o600))
			if strings.Contains(r.logs.String(), sentinel) {
				t.Fatal("the dump flag made the prompt reach the log")
			}
		})
	}
}

func TestModels_AC3_OTelMetricsReachTheCatalogCounters(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	shutdown, err := otel.InitWith(context.Background(), otel.Options{
		ServiceName: "qa-worker", Getenv: func(string) string { return "" }, MetricReader: reader,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = shutdown(context.Background()) }()

	ctx := context.Background()
	m := models.OTelMetrics{}
	m.ModelTokens(ctx, models.QAJudge, "in", 7)
	m.StageCost(ctx, "S10", models.QAJudge, 90)
	m.BudgetStop(ctx, project)

	var rm metricdata.ResourceMetrics
	if err := reader.Collect(ctx, &rm); err != nil {
		t.Fatal(err)
	}
	sums := map[string]int64{}
	for _, sm := range rm.ScopeMetrics {
		for _, met := range sm.Metrics {
			if data, ok := met.Data.(metricdata.Sum[int64]); ok {
				for _, dp := range data.DataPoints {
					sums[met.Name] += dp.Value
				}
			}
		}
	}
	mustEqual(t, models.MetricModelTokens, sums[models.MetricModelTokens], int64(7))
	mustEqual(t, models.MetricStageCost, sums[models.MetricStageCost], int64(90))
	mustEqual(t, models.MetricBudgetStops, sums[models.MetricBudgetStops], int64(1))
}
