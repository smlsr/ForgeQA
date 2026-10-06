package ids

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"testing"
)

const coverageChildEnv = "FORGEQA_UTIL_COVERAGE_CHILD"

var utilPackages = []string{"clock", "fsx", "ids", "log", "redact", "retry"}

// TestIds_AC5_UtilPackagesCoverAtLeast90Percent runs the ticket's own command,
// go test ./pkg/util/... -cover, and checks every pkg/util package passes with
// at least 90 % statement coverage.
func TestIds_AC5_UtilPackagesCoverAtLeast90Percent(t *testing.T) {
	if os.Getenv(coverageChildEnv) != "" {
		t.Skip("running inside the coverage child")
	}
	if testing.Short() {
		t.Skip("coverage gate skipped in -short mode")
	}
	root := repoRoot(t)
	goBin := filepath.Join(runtime.GOROOT(), "bin", "go")
	if _, err := os.Stat(goBin); err != nil {
		goBin = "go"
	}
	cmd := exec.Command(goBin, "test", "-count=1", "-cover", "./pkg/util/...")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), coverageChildEnv+"=1")
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		t.Fatalf("go test ./pkg/util/... -cover failed: %v\n%s", err, out.String())
	}
	re := regexp.MustCompile(`(?m)^ok\s+\S+/pkg/util/(\w+)\s+\S+\s+coverage: ([0-9.]+)% of statements`)
	got := map[string]float64{}
	for _, m := range re.FindAllStringSubmatch(out.String(), -1) {
		pct, err := strconv.ParseFloat(m[2], 64)
		if err != nil {
			t.Fatal(err)
		}
		got[m[1]] = pct
	}
	for _, pkg := range utilPackages {
		pct, ok := got[pkg]
		if !ok {
			t.Errorf("pkg/util/%s: no coverage line in output:\n%s", pkg, out.String())
			continue
		}
		if pct < 90 {
			t.Errorf("pkg/util/%s: coverage %.1f%% < 90%%", pkg, pct)
		}
	}
}

func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found above " + dir)
		}
		dir = parent
	}
}
