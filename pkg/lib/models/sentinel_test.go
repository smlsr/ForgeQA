package models_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/otel"
)

const sentinel = "PROMPT-SECRET-XYZ"

// everythingObserved returns the text of every span, log line and bus event.
func everythingObserved(t *testing.T, r *rig, spans *tracetest.InMemoryExporter) string {
	t.Helper()
	var sb strings.Builder
	sb.WriteString(r.logs.String())
	for _, s := range spans.GetSpans() {
		sb.WriteString(s.Name)
		for _, a := range s.Attributes {
			sb.WriteString(string(a.Key) + "=" + a.Value.Emit() + "\n")
		}
		for _, e := range s.Events {
			sb.WriteString(e.Name)
			for _, a := range e.Attributes {
				sb.WriteString(string(a.Key) + "=" + a.Value.Emit() + "\n")
			}
		}
		sb.WriteString(s.Status.Description)
	}
	for _, e := range r.bus.Events() {
		raw, err := json.Marshal(e)
		if err != nil {
			t.Fatal(err)
		}
		sb.Write(raw)
	}
	return sb.String()
}

func startTelemetry(t *testing.T) *tracetest.InMemoryExporter {
	t.Helper()
	spans := tracetest.NewInMemoryExporter()
	shutdown, err := otel.InitWith(context.Background(), otel.Options{
		ServiceName:  "qa-worker",
		Getenv:       func(string) string { return "" },
		SpanExporter: spans,
		MetricReader: sdkmetric.NewManualReader(),
	})
	if err != nil {
		t.Fatalf("otel init: %v", err)
	}
	t.Cleanup(func() { _ = shutdown(context.Background()) })
	return spans
}

func TestModels_AC5_PromptNeverReachesLogsSpansOrBus(t *testing.T) {
	spans := startTelemetry(t)

	// Success with a retry, a rate limit and a failure that echoes the prompt:
	// every path a prompt could leak through.
	r := newRig(t)
	r.mock.Default(
		models.MockReply{Err: &models.StatusError{Provider: "mock", Status: 429, RetryAfter: 1}},
		models.MockReply{Text: `{"verdict":"` + sentinel + `-in-reply"}`},
		models.MockReply{Text: `{"verdict":7}`},
	)
	req := common.ModelRequest{
		Logical:  models.QAJudge,
		System:   "system " + sentinel,
		Messages: []common.ModelMessage{{Role: "user", Content: "judge this: " + sentinel}},
		RunID:    runID,
		Stage:    "S10",
	}
	schema := verdictSchema
	req.JSONSchema = &schema

	resp, err := r.router.Complete(r.ctx, req)
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if !strings.Contains(string(resp.JSON), sentinel) {
		t.Fatalf("the caller must still get the completion: %s", resp.JSON)
	}

	r2 := newRig(t)
	r2.mock.Default(models.MockReply{Text: `{"verdict":9 ` + sentinel}, models.MockReply{Text: sentinel})
	_, err = r2.router.Complete(r2.ctx, req)
	if err == nil {
		t.Fatal("want ErrInvalidJSON")
	}
	if strings.Contains(err.Error(), sentinel) {
		t.Fatalf("the error leaks the sentinel: %v", err)
	}

	for name, rr := range map[string]*rig{"success": r, "invalid": r2} {
		if seen := everythingObserved(t, rr, spans); strings.Contains(seen, sentinel) {
			t.Fatalf("%s: sentinel found in logs, spans or bus events:\n%s", name, seen)
		}
	}
	if strings.TrimSpace(r.logs.String()) == "" {
		t.Fatal("the router logged nothing at debug level; the test would pass vacuously")
	}
	if len(spans.GetSpans()) == 0 {
		t.Fatal("no span was recorded; the test would pass vacuously")
	}
	if len(r.bus.Events()) == 0 {
		t.Fatal("no bus event was published; the test would pass vacuously")
	}
}

func TestModels_AC5_ProviderErrorBodyThatEchoesThePromptIsNotSurfaced(t *testing.T) {
	spans := startTelemetry(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(req.Body).Decode(&body)
		w.WriteHeader(http.StatusBadRequest)
		_, _ = fmt.Fprintf(w, `{"error":"bad prompt %v"}`, body["messages"])
	}))
	defer srv.Close()

	r := newRig(t,
		withConfig(models.Config{Endpoints: map[string]models.Endpoint{models.ProviderOpenAI: {BaseURL: srv.URL}}}),
		withRoutes(models.Route{ProjectID: project, Logical: models.QAJudge, Provider: models.ProviderOpenAI, Model: "gpt-x"}),
	)
	req := judgeRequest("")
	req.Messages[0].Content = "judge this: " + sentinel
	_, err := r.router.Complete(r.ctx, req)
	if err == nil {
		t.Fatal("want an error from a 400")
	}
	if strings.Contains(err.Error(), sentinel) {
		t.Fatalf("the error leaks the provider body: %v", err)
	}
	if seen := everythingObserved(t, r, spans); strings.Contains(seen, sentinel) {
		t.Fatalf("sentinel found in logs, spans or bus events:\n%s", seen)
	}
}
