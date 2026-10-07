package otel

import (
	"context"
	"errors"
	"strings"
	"testing"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

func TestOtel_AC2_FourthSpanReturnsParentAndLogs(t *testing.T) {
	h := newHarness(t, map[string]string{})
	ctx := WithBudget(context.Background())

	ctx1, s1 := StartSpan(ctx, "api", "one")
	ctx2, s2 := StartSpan(ctx1, "api", "two")
	ctx3, s3 := StartSpan(ctx2, "api", "three")
	_, s4 := StartSpan(ctx3, "api", "four")

	if !s4.SpanContext().Equal(s3.SpanContext()) {
		t.Fatalf("fourth span context %v, want the third's %v", s4.SpanContext(), s3.SpanContext())
	}
	if !s3.SpanContext().IsValid() || s2.SpanContext().Equal(s3.SpanContext()) || s1.SpanContext().Equal(s2.SpanContext()) {
		t.Fatal("first three spans must be distinct real spans")
	}
	if !strings.Contains(h.logs.String(), `"message":"span_budget_exceeded"`) || !strings.Contains(h.logs.String(), `"span":"four"`) {
		t.Fatalf("want a debug span_budget_exceeded line naming the span, got %s", h.logs.String())
	}

	s4.End()
	if n := len(h.spans.GetSpans()); n != 0 {
		t.Fatalf("ending the borrowed span exported %d spans, want 0", n)
	}
	s3.End()
	s2.End()
	s1.End()
	if n := len(h.spans.GetSpans()); n != 3 {
		t.Fatalf("exported %d spans, want exactly 3", n)
	}
}

func TestOtel_SpanBudgetCreatedWithoutWithBudget(t *testing.T) {
	h := newHarness(t, map[string]string{})
	ctx := context.Background()
	var last trace.Span
	for i := 0; i < 5; i++ {
		ctx, last = StartSpan(ctx, "api", "s")
		last.End()
	}
	if n := len(h.spans.GetSpans()); n != MaxSpansPerRequest {
		t.Fatalf("exported %d spans, want %d", n, MaxSpansPerRequest)
	}
}

func TestOtel_WithBudgetStartsOver(t *testing.T) {
	h := newHarness(t, map[string]string{})
	ctx := WithBudget(context.Background())
	for i := 0; i < 4; i++ {
		var sp trace.Span
		ctx, sp = StartSpan(ctx, "api", "a")
		sp.End()
	}
	ctx = WithBudget(ctx)
	_, sp := StartSpan(ctx, "api", "stage")
	sp.End()
	if n := len(h.spans.GetSpans()); n != 4 {
		t.Fatalf("exported %d spans, want 3 + 1 after a fresh budget", n)
	}
}

func TestOtel_AC3_ModuleGatingAndAttributeAllowList(t *testing.T) {
	t.Run("module not listed exports nothing", func(t *testing.T) {
		h := newHarness(t, map[string]string{EnvTraceModules: "worker"})
		_, sp := StartSpan(context.Background(), "api", "http.server", attribute.String("project_id", "p1"))
		sp.SetAttributes(attribute.String("stage", "s"))
		sp.End()
		if n := len(h.spans.GetSpans()); n != 0 {
			t.Fatalf("exported %d spans for a gated module, want 0", n)
		}
		_, sp = StartSpan(context.Background(), "worker", "stage")
		sp.End()
		if n := len(h.spans.GetSpans()); n != 1 {
			t.Fatalf("exported %d spans for the listed module, want 1", n)
		}
	})

	t.Run("gated span does not touch the parent", func(t *testing.T) {
		h := newHarness(t, map[string]string{EnvTraceModules: "api"})
		ctx, parent := StartSpan(context.Background(), "api", "parent")
		_, child := StartSpan(ctx, "worker", "child", attribute.String("stage", "x"))
		child.SetAttributes(attribute.String("project_id", "leak"))
		child.End()
		parent.End()
		got := h.spans.GetSpans()
		if len(got) != 1 {
			t.Fatalf("exported %d spans, want only the parent", len(got))
		}
		if _, ok := spanAttrs(got[0])["project_id"]; ok {
			t.Fatal("attribute of a gated span reached the parent")
		}
	})

	t.Run("body and authorization are dropped", func(t *testing.T) {
		h := newHarness(t, map[string]string{EnvTraceModules: "api"})
		_, sp := StartSpan(context.Background(), "api", "op",
			attribute.String("body", `{"prompt":"secret"}`),
			attribute.String("authorization", "Bearer abcdef0123456789"),
			attribute.String("project_id", "p1"))
		sp.SetAttributes(attribute.String("body", "x"), attribute.String("Authorization", "y"), attribute.String("stage", "s"))
		sp.AddEvent("note", trace.WithAttributes(attribute.String("body", "event-body")))
		sp.RecordError(errors.New("password=hunter2 failed"))
		sp.End()
		got := h.spans.GetSpans()
		if len(got) != 1 {
			t.Fatalf("exported %d spans, want 1", len(got))
		}
		attrs := spanAttrs(got[0])
		for _, k := range []string{"body", "authorization", "Authorization"} {
			if _, ok := attrs[k]; ok {
				t.Errorf("attribute %q was exported", k)
			}
		}
		if attrs["project_id"] != "p1" || attrs["stage"] != "s" || attrs[AttrModule] != "api" {
			t.Errorf("allowed attributes missing: %v", attrs)
		}
		for _, ev := range got[0].Events {
			if len(ev.Attributes) != 0 {
				t.Errorf("event %q kept attributes %v", ev.Name, ev.Attributes)
			}
		}
		for _, bad := range []string{"event-body", "hunter2", "abcdef0123456789"} {
			if strings.Contains(h.spansDump(), bad) {
				t.Errorf("exported spans contain %q", bad)
			}
		}
	})

	t.Run("traces disabled", func(t *testing.T) {
		h := newHarness(t, map[string]string{EnvTracesEnabled: "false"})
		_, sp := StartSpan(context.Background(), "api", "op")
		sp.End()
		if n := len(h.spans.GetSpans()); n != 0 {
			t.Fatalf("exported %d spans with OTEL_TRACES_ENABLED=false", n)
		}
	})

	t.Run("star and empty list enable every module", func(t *testing.T) {
		for _, v := range []string{"", "*", " , "} {
			h := newHarness(t, map[string]string{EnvTraceModules: v})
			_, sp := StartSpan(context.Background(), "anything", "op")
			sp.End()
			if n := len(h.spans.GetSpans()); n != 1 {
				t.Fatalf("OTEL_TRACE_MODULES=%q exported %d spans, want 1", v, n)
			}
		}
	})

	t.Run("module names are case-insensitive", func(t *testing.T) {
		h := newHarness(t, map[string]string{EnvTraceModules: " API , worker"})
		_, sp := StartSpan(context.Background(), "Api", "op")
		sp.End()
		if n := len(h.spans.GetSpans()); n != 1 {
			t.Fatalf("exported %d spans, want 1", n)
		}
	})
}

func TestOtel_AttributeValuesAreRedacted(t *testing.T) {
	h := newHarness(t, map[string]string{})
	_, sp := StartSpan(context.Background(), "api", "op",
		attribute.String("project_id", "Bearer abcdefghijklmnop"),
		attribute.String("stage", "mail me at jane.doe@example.com"))
	sp.SetStatus(codes.Error, "Bearer zzzzzzzzzzzzzzzz")
	sp.End()
	dump := h.spansDump()
	for _, bad := range []string{"abcdefghijklmnop", "jane.doe@example.com", "zzzzzzzzzzzzzzzz"} {
		if strings.Contains(dump, bad) {
			t.Errorf("exported spans contain %q: %s", bad, dump)
		}
	}
}

func TestOtel_NFR1_FiveAttributesMax(t *testing.T) {
	h := newHarness(t, map[string]string{})
	_, sp := StartSpan(context.Background(), "api", "op",
		attribute.String("tenant_id", "t"), attribute.String("project_id", "p"),
		attribute.String("stage", "s"), attribute.String("skill_key", "k"))
	sp.SetAttributes(attribute.String("overall", "pass"), attribute.String("error_code", "e"), attribute.String("http.route", "/x"))
	sp.SetAttributes(attribute.String("stage", "s2"))
	sp.End()
	got := h.spans.GetSpans()
	if len(got) != 1 {
		t.Fatalf("exported %d spans, want 1", len(got))
	}
	if n := len(got[0].Attributes); n != MaxSpanAttributes {
		t.Fatalf("span carries %d attributes, want exactly %d", n, MaxSpanAttributes)
	}
	if spanAttrs(got[0])["stage"] != "s2" {
		t.Errorf("updating a kept attribute must still work, got %v", spanAttrs(got[0]))
	}
	if !strings.Contains(h.logs.String(), "span_attribute_budget_exceeded") {
		t.Errorf("want a debug line for the dropped attribute, got %s", h.logs.String())
	}
}

func TestOtel_RecordFailure(t *testing.T) {
	h := newHarness(t, map[string]string{})
	_, sp := StartSpan(context.Background(), "api", "op")
	RecordFailure(sp, errors.New("upstream said Bearer abcdefghijklmnop"), "tracker_unavailable")
	sp.End()
	got := h.spans.GetSpans()
	if len(got) != 1 {
		t.Fatalf("exported %d spans, want 1", len(got))
	}
	if got[0].Status.Code != codes.Error || got[0].Status.Description != "tracker_unavailable" {
		t.Errorf("status = %+v, want Error/tracker_unavailable", got[0].Status)
	}
	if spanAttrs(got[0])[AttrErrorCode] != "tracker_unavailable" {
		t.Errorf("error_code attribute missing: %v", spanAttrs(got[0]))
	}
	logs := h.logs.String()
	if !strings.Contains(logs, `"level":"error"`) || !strings.Contains(logs, "operation_failed") || !strings.Contains(logs, got[0].SpanContext.TraceID().String()) {
		t.Errorf("want an error line with the trace id, got %s", logs)
	}
	if strings.Contains(logs, "abcdefghijklmnop") {
		t.Errorf("error log leaked the bearer token: %s", logs)
	}
}

func TestOtel_RecordFailureOnBorrowedAndPlainSpans(t *testing.T) {
	h := newHarness(t, map[string]string{})
	ctx := WithBudget(context.Background())
	var sp trace.Span
	for i := 0; i < 4; i++ {
		ctx, sp = StartSpan(ctx, "api", "s")
	}
	RecordFailure(sp, nil, "borrowed_failure")
	RecordFailure(trace.SpanFromContext(context.Background()), errors.New("x"), "plain")
	if !strings.Contains(h.logs.String(), "borrowed_failure") || !strings.Contains(h.logs.String(), `"error_code":"plain"`) {
		t.Fatalf("both failures must be logged, got %s", h.logs.String())
	}
}

func (h *harness) spansDump() string {
	var b strings.Builder
	for _, sp := range h.spans.GetSpans() {
		b.WriteString(sp.Name)
		for _, kv := range sp.Attributes {
			b.WriteString(" " + string(kv.Key) + "=" + kv.Value.Emit())
		}
		b.WriteString(" status=" + sp.Status.Description)
		for _, ev := range sp.Events {
			b.WriteString(" event=" + ev.Name)
			for _, kv := range ev.Attributes {
				b.WriteString(" " + string(kv.Key) + "=" + kv.Value.Emit())
			}
		}
	}
	return b.String()
}
