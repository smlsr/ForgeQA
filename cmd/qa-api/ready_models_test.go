package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rs/zerolog"
)

func TestModels_AC6_ADegradableCheckReportsDegradedWithoutMakingReadyzUnavailable(t *testing.T) {
	reg := NewRegistry()
	if err := reg.RegisterDegradable("models", func(context.Context) error { return errors.New("qa-planner probe failed") }); err != nil {
		t.Fatal(err)
	}
	if err := reg.Register("db", func(context.Context) error { return nil }); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	handleReadyz(reg, zerolog.Nop())(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body)
	}
	if body := rec.Body.String(); !strings.Contains(body, `"models":{"status":"degraded"`) || !strings.Contains(body, `"db":{"status":"ok"`) || !strings.Contains(body, `"status":"degraded","checks"`) {
		t.Errorf("body = %s", body)
	}

	if err := reg.Register("models", func(context.Context) error { return nil }); err == nil {
		t.Error("duplicate name must be refused")
	}
	hard := NewRegistry()
	_ = hard.Register("models", func(context.Context) error { return errors.New("down") })
	rec = httptest.NewRecorder()
	handleReadyz(hard, zerolog.Nop())(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("a plain failed check must stay 503, got %d", rec.Code)
	}
}
