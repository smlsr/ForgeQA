package s03impact

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

const apiChange = "testdata/api-change"

func apiChangeRepo(t *testing.T, openapi string) string {
	t.Helper()
	return newRepo(t, filepath.Join(apiChange, "base"), "bug/api-change", func(dir string) {
		copyTree(t, filepath.Join(apiChange, "head"), dir)
		if openapi != "" {
			data, err := os.ReadFile(filepath.Join(apiChange, "variants", openapi))
			if err != nil {
				t.Fatal(err)
			}
			writeFile(t, dir, "openapi.yaml", string(data))
		}
	})
}

func TestS03_AC1_goServiceApiChange(t *testing.T) {
	dir := apiChangeRepo(t, "")
	e := newEnv("bug/api-change")
	e.ticket = ticket("Order response drops totalCents", "Given an order, when read, then the response has no totalCents.")
	out, _ := e.stage(t, Options{Source: gitSource(dir)})

	if !out.DiffAvailable {
		t.Fatal("diffAvailable must be true on a branch")
	}
	if got, ok := opOf(out, "GET", "/orders/{id}"); !ok || got != ChangeBreaking {
		t.Errorf("GET /orders/{id} = %q (found %v), want breaking: the response field was removed. ops = %+v", got, ok, out.Impact.APIOperations)
	}
	if len(out.Impact.APIOperations) != 1 {
		t.Errorf("only the changed operation is reported: %+v", out.Impact.APIOperations)
	}
	if !out.APIBreaking {
		t.Error("apiBreaking must be true")
	}
	for _, want := range []string{"GetOrder", "routes", "Serve"} {
		if !contains(out.Impact.Symbols, want) {
			t.Errorf("symbols %v lack %s: the handler and its two callers", out.Impact.Symbols, want)
		}
	}
	if contains(out.Impact.Symbols, "main") {
		t.Errorf("main is three hops from the handler and must stay out: %v", out.Impact.Symbols)
	}
	if !contains(out.Impact.Symbols, "Total") {
		t.Errorf("the changed shared function must be a symbol: %v", out.Impact.Symbols)
	}
	if !equalStrings(out.Impact.SharedModules, []string{"pkg/common"}) {
		t.Errorf("sharedModules = %v, want [pkg/common]", out.Impact.SharedModules)
	}
	if !contains(out.Impact.Files, "openapi.yaml", "internal/api/handler.go", "internal/api/routes.go", "pkg/common/money.go") {
		t.Errorf("files = %v", out.Impact.Files)
	}
	if len(out.Impact.UIRoutes) != 0 || len(out.Impact.VoiceSurfaces) != 0 {
		t.Errorf("a Go API has no UI routes or voice surfaces: %v %v", out.Impact.UIRoutes, out.Impact.VoiceSurfaces)
	}
}

func TestS03_AC1_modifiedOperationIsChanged(t *testing.T) {
	dir := apiChangeRepo(t, "openapi.changed.yaml")
	e := newEnv("bug/api-change")
	out, _ := e.stage(t, Options{Source: gitSource(dir)})
	got, ok := opOf(out, "GET", "/orders/{id}")
	if !ok || got != ChangeChanged {
		t.Errorf("a description edit is %q (found %v), want %q", got, ok, ChangeChanged)
	}
	if out.APIBreaking {
		t.Error("a description edit is not breaking")
	}
}

func TestS03_AC1_bundleFilesAreWritten(t *testing.T) {
	dir := apiChangeRepo(t, "")
	e := newEnv("bug/api-change")
	out, _ := e.stage(t, Options{Source: gitSource(dir)})
	bw := e.deps.BundleWriter
	idx, err := bw.Index(context.Background(), e.run.ID)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range idx.Files {
		names = append(names, f.Name)
	}
	if !equalStrings(names, []string{AreasBundleName, ImpactBundleName}) {
		t.Fatalf("bundle files = %v", names)
	}
	_ = out
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
