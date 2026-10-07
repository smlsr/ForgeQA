package qafixtures

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

type goEvent struct {
	Action string
	Test   string
}

// failures runs go test -json in a nested module and returns the names of the failed tests. bug
// sets FIXTURE_BUG=1; without it the variable is removed from the environment.
func failures(t *testing.T, dir string, bug bool) []string {
	t.Helper()
	cmd := exec.Command("go", "test", "-json", "-count=1", "./...")
	cmd.Dir = filepath.Join(root, "fixtures/qa", dir)
	env := os.Environ()[:0:0]
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "FIXTURE_") && !strings.HasPrefix(kv, "GOFLAGS=") {
			env = append(env, kv)
		}
	}
	if bug {
		env = append(env, "FIXTURE_BUG=1")
	}
	cmd.Env = env
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	runErr := cmd.Run()

	var failed []string
	sc := bufio.NewScanner(&out)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		var ev goEvent
		if json.Unmarshal(sc.Bytes(), &ev) == nil && ev.Action == "fail" && ev.Test != "" {
			failed = append(failed, ev.Test)
		}
	}
	if runErr != nil && len(failed) == 0 {
		t.Fatalf("go test in %s did not run: %v\n%s", dir, runErr, errOut.String())
	}
	sort.Strings(failed)
	return failed
}

// tagged maps each `// @ac AC-n` comment to the test function declared on the next line.
func tagged(t *testing.T, rel string) map[string]string {
	t.Helper()
	tags := regexp.MustCompile(`(?m)^// @ac (AC-\d+)\nfunc (Test\w+)\(`)
	out := map[string]string{}
	for _, m := range tags.FindAllStringSubmatch(read(t, rel), -1) {
		out[m[1]] = m[2]
	}
	return out
}

func TestFixtures_AC4_GoServiceBugFailsExactlyTheTestTaggedAC2(t *testing.T) {
	tags := tagged(t, "fixtures/qa/go-service/service_test.go")
	if tags["AC-1"] == "" || tags["AC-2"] == "" {
		t.Fatalf("go-service tests must carry // @ac AC-1 and AC-2 tags, found %v", tags)
	}
	if got := failures(t, "go-service", false); len(got) != 0 {
		t.Errorf("without FIXTURE_BUG every test must pass, failed: %v", got)
	}
	got := failures(t, "go-service", true)
	if len(got) != 1 || got[0] != tags["AC-2"] {
		t.Errorf("with FIXTURE_BUG=1 exactly %s (tagged @ac AC-2) must fail, failed: %v", tags["AC-2"], got)
	}
}

func TestFixtures_AC4_LoggerServiceBugFailsExactlyTheTestTaggedAC2(t *testing.T) {
	tags := tagged(t, "fixtures/qa/logger-service/logger_test.go")
	if got := failures(t, "logger-service", false); len(got) != 0 {
		t.Errorf("without FIXTURE_BUG every test must pass, failed: %v", got)
	}
	got := failures(t, "logger-service", true)
	if len(got) != 1 || got[0] != tags["AC-2"] {
		t.Errorf("with FIXTURE_BUG=1 exactly %s must fail, failed: %v", tags["AC-2"], got)
	}
}
