package s03impact

import (
	"context"
	"path/filepath"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline"
)

// phaseBRepo is a checked-out repository with no branch, commit or pull request on the run.
func phaseBRepo(t *testing.T) string {
	t.Helper()
	return newRepo(t, filepath.Join(apiChange, "base"), "main-work", func(dir string) {})
}

func TestS03_AC4_phaseBWithoutDiff(t *testing.T) {
	dir := phaseBRepo(t)
	e := newEnv("")
	e.run.Phase, e.run.Ref = common.PhaseB, nil
	e.ticket = ticket("Order lookup is slow",
		"Given the file `internal/api/handler.go`, when `GetOrder` runs, then it answers within 200 ms.",
		"Given GET /orders/{id}, when the order exists, then the table orders is read.")
	out, so := e.stage(t, Options{Source: gitSource(dir)})

	if out.DiffAvailable {
		t.Error("diffAvailable must be false with no PR and no diff")
	}
	if len(out.Impact.APIOperations) != 0 || out.APIBreaking {
		t.Errorf("no diff means no API change: %+v", out.Impact.APIOperations)
	}
	if !contains(out.Impact.Files, "internal/api/handler.go", "internal/api/routes.go") {
		t.Errorf("files = %v: the ticket's file and the callers of its handler", out.Impact.Files)
	}
	if !contains(out.Impact.Symbols, "GetOrder", "routes", "Serve") {
		t.Errorf("symbols = %v: seeded from the ticket text alone", out.Impact.Symbols)
	}
	if !contains(out.Seeds.Files, "internal/api/handler.go") || !contains(out.Seeds.Symbols, "GetOrder") || !contains(out.Seeds.Endpoints, "GET /orders/{id}") {
		t.Errorf("seeds = %+v", out.Seeds)
	}
	if so.Status != "" && so.Status != common.StageStatusOk {
		t.Errorf("status = %q", so.Status)
	}
}

func TestS03_AC4_noSeedsAndNoDiffIsAnEmptyImpact(t *testing.T) {
	dir := phaseBRepo(t)
	e := newEnv("")
	e.run.Phase, e.run.Ref = common.PhaseB, &common.RunRef{}
	e.ticket = ticket("Make it nicer")
	out, _ := e.stage(t, Options{Source: gitSource(dir)})
	if out.DiffAvailable || len(out.Impact.Files) != 0 || len(out.Impact.Symbols) != 0 {
		t.Errorf("out = %+v", out)
	}
}

func TestS03_AC4_aTicketlessRunDoesNotCrash(t *testing.T) {
	dir := phaseBRepo(t)
	e := newEnv("")
	e.run.Ref, e.ticket = nil, nil
	st, _ := New(Options{Source: gitSource(dir)})
	if _, err := st.Run(context.Background(), e.runContext()); err != nil {
		t.Errorf("Run: %v", err)
	}
}

func TestS03_AC4_aSourceFailureFailsTheStage(t *testing.T) {
	st, _ := New(Options{Source: SourceFunc(func(context.Context, *pipeline.RunContext) (Workspace, error) {
		return Workspace{}, context.DeadlineExceeded
	})})
	if _, err := st.Run(context.Background(), newEnv("").runContext()); err == nil {
		t.Error("an unreadable repository is a stage failure")
	}
	if _, err := New(Options{}); err == nil {
		t.Error("a stage without a source is a configuration error")
	}
}

func TestS03_AC4_modelSeedsRunOnlyForProse(t *testing.T) {
	dir := phaseBRepo(t)
	prose := &stubModels{seeds: `{"symbols":["GetOrder"],"files":["internal/api/handler.go"]}`}
	e := newEnv("")
	e.run.Ref = nil
	e.deps.Models = prose
	e.ticket = ticket("Speed up how a customer reads their order", "Given a customer, when they open the order, then it loads fast.")
	out, so := e.stage(t, Options{Source: gitSource(dir)})
	if prose.count("software ticket and list") != 1 {
		t.Errorf("seed extraction calls = %d, want 1 for a prose ticket", prose.count("software ticket and list"))
	}
	if !contains(out.Impact.Symbols, "GetOrder") || so.CostUSDMicros != 7 {
		t.Errorf("symbols = %v cost = %d", out.Impact.Symbols, so.CostUSDMicros)
	}

	rich := &stubModels{}
	e = newEnv("")
	e.run.Ref = nil
	e.deps.Models = rich
	e.ticket = ticket("Fix `GetOrder` and `Serve` in internal/api/handler.go and internal/api/routes.go",
		"Given GET /orders/{id} and POST /orders, when the order_total is read from the table orders, then `routes` stays fast.")
	e.stage(t, Options{Source: gitSource(dir)})
	if rich.count("software ticket and list") != 0 {
		t.Errorf("a ticket with 5 or more seeds must skip the model: %d calls", rich.count("software ticket and list"))
	}
}
