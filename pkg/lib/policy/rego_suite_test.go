package policy

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/open-policy-agent/opa/v1/ast"
	"github.com/open-policy-agent/opa/v1/loader"
	"github.com/open-policy-agent/opa/v1/storage/inmem"
	"github.com/open-policy-agent/opa/v1/tester"
)

// minRegoCases is the number of rego tests the ticket requires.
const minRegoCases = 25

// TestPolicy_AC5_RegoSuiteAndWrapper runs policies/qa_test.rego in-process, the
// same suite `opa test policies/` runs, so `go test` fails when a rule breaks
// even where the opa binary is not installed.
func TestPolicy_AC5_RegoSuiteAndWrapper(t *testing.T) {
	dir := filepath.Join("..", "..", "..", "policies")
	loaded, err := loader.NewFileLoader().Filtered([]string{dir}, func(_ string, info os.FileInfo, _ int) bool {
		return !info.IsDir() && !strings.HasSuffix(info.Name(), ".rego") && !strings.HasSuffix(info.Name(), ".json")
	})
	if err != nil {
		t.Fatalf("load %s: %v", dir, err)
	}
	modules := map[string]*ast.Module{}
	for name, f := range loaded.Modules {
		modules[name] = f.Parsed
	}
	compiler := ast.NewCompiler()
	if compiler.Compile(modules); compiler.Failed() {
		t.Fatalf("compile policies: %v", compiler.Errors)
	}
	runner := tester.NewRunner().SetCompiler(compiler).SetStore(inmem.NewFromObject(loaded.Documents))
	results, err := runner.RunTests(context.Background(), nil)
	if err != nil {
		t.Fatalf("run rego tests: %v", err)
	}
	passed := 0
	for r := range results {
		switch {
		case r.Fail || r.Error != nil:
			t.Errorf("rego test %s failed: %v", r.Name, r.Error)
		case r.Skip:
		default:
			passed++
		}
	}
	if passed < minRegoCases {
		t.Errorf("%d rego cases passed, want at least %d", passed, minRegoCases)
	}
	t.Logf("%d rego cases passed", passed)
}
