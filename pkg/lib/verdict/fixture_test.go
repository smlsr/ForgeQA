package verdict_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

const failuresDir = "../../../fixtures/data/failures"

// failureFixture is one fixtures/data/failures/<class>-NN-<slug>.log file; the
// class is the golden classification.
type failureFixture struct {
	Name   string
	Golden common.Classification
	Log    string
}

func loadFailureFixtures(t testing.TB) []failureFixture {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(failuresDir, "*.log"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no failure fixtures under %s: %v", failuresDir, err)
	}
	var out []failureFixture
	for _, f := range files {
		body, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		name := strings.TrimSuffix(filepath.Base(f), ".log")
		class, err := common.ParseClassification(strings.SplitN(name, "-", 2)[0])
		if err != nil {
			t.Fatalf("fixture %s: %v", name, err)
		}
		out = append(out, failureFixture{Name: name, Golden: class, Log: string(body)})
	}
	return out
}
