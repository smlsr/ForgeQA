package qafixtures

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

const root = "../.."

var systems = []string{"web-app", "api-service", "go-service", "logger-service", "voice-mock", "python-service"}

func read(t *testing.T, rel string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, rel))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func glob(t *testing.T, pattern string) []string {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(root, pattern))
	if err != nil {
		t.Fatal(err)
	}
	return matches
}

var firstCell = regexp.MustCompile(`^\| ([^|]+?) \|`)

// listed returns the paths FIXTURES.md names in its two tables, resolved from the repository root.
func listed(t *testing.T) (data []string, dirs []string) {
	t.Helper()
	section := ""
	for _, line := range strings.Split(read(t, "FORGEQA/spec/FIXTURES.md"), "\n") {
		if strings.HasPrefix(line, "## ") {
			section = line
			continue
		}
		m := firstCell.FindStringSubmatch(line)
		if m == nil || m[1] == "File" || m[1] == "dir" || strings.HasPrefix(m[1], "---") {
			continue
		}
		switch {
		case strings.HasPrefix(section, "## Token / seed"):
			data = append(data, m[1])
		case strings.HasPrefix(section, "## Systems under test"):
			dirs = append(dirs, m[1])
		}
	}
	return data, dirs
}

func TestFixtures_AC5_InventoryListsEveryFile(t *testing.T) {
	data, dirs := listed(t)
	if len(data) < 9 || len(dirs) != 6 {
		t.Fatalf("FIXTURES.md parsed to %d data entries and %d systems: %v %v", len(data), len(dirs), data, dirs)
	}
	for _, entry := range data {
		for _, pattern := range strings.Split(entry, ", ") {
			rel := "fixtures/data/" + pattern
			if strings.HasPrefix(pattern, "FORGEQA/") {
				rel = pattern
			}
			if len(glob(t, rel)) == 0 {
				t.Errorf("FIXTURES.md lists %s, nothing matches %s", pattern, rel)
			}
		}
	}
	for _, name := range dirs {
		if !contains(systems, name) {
			t.Errorf("FIXTURES.md lists system %s which this ticket does not know", name)
		}
	}
	for _, name := range systems {
		if !contains(dirs, name) {
			t.Errorf("system %s is not in FIXTURES.md", name)
		}
	}
}

func TestFixtures_AC5_EverySystemHasItsFiles(t *testing.T) {
	spec := regexp.MustCompile(`\.forge/qa/\{([^}]+)\}`).FindStringSubmatch(read(t, "FORGEQA/spec/FIXTURES.md"))
	if spec == nil {
		t.Fatal("FIXTURES.md no longer lists the .forge/qa files")
	}
	required := []string{"README.md", "docker-compose.yml", "Makefile"}
	for _, f := range strings.Split(spec[1], ",") {
		required = append(required, ".forge/qa/"+strings.TrimSpace(f))
	}
	for _, name := range systems {
		for _, f := range required {
			if _, err := os.Stat(filepath.Join(root, "fixtures/qa", name, f)); err != nil {
				t.Errorf("%s: %v", name, err)
			}
		}
		makefile := read(t, "fixtures/qa/"+name+"/Makefile")
		for _, target := range []string{"build:", "test:", "run:", "selftest-pass:", "selftest-bug:"} {
			if !strings.Contains(makefile, "\n"+target) {
				t.Errorf("%s/Makefile has no target %s", name, strings.TrimSuffix(target, ":"))
			}
		}
	}
}

func TestFixtures_AC5_DataSetsHaveTheirSizes(t *testing.T) {
	gate := glob(t, "fixtures/data/tickets/gate/*.md")
	var pass, fail []string
	for _, p := range gate {
		base := filepath.Base(p)
		switch {
		case strings.HasPrefix(base, "pass-"):
			pass = append(pass, base)
		case strings.HasPrefix(base, "fail-"):
			fail = append(fail, base)
		}
	}
	if len(pass) != 6 || len(fail) != 6 {
		t.Errorf("gate tickets: %d pass and %d fail, want 6 and 6", len(pass), len(fail))
	}
	reasons := map[string]bool{}
	for _, f := range fail {
		reasons[strings.TrimSuffix(f[len("fail-NN-"):], ".md")] = true
	}
	if len(reasons) != 6 {
		t.Errorf("fail tickets must miss six distinct items, got %v", reasons)
	}
	if n := len(glob(t, "fixtures/data/failures/*.log")); n != 20 {
		t.Errorf("failure logs = %d, want 20", n)
	}
	classes := map[string]int{}
	for _, p := range glob(t, "fixtures/data/failures/*.log") {
		classes[strings.SplitN(filepath.Base(p), "-", 2)[0]]++
	}
	for _, c := range []string{"product", "environment", "flaky", "infra", "test_defect"} {
		if classes[c] == 0 {
			t.Errorf("no failure log of class %s: %v", c, classes)
		}
	}
	if n := len(glob(t, "fixtures/data/events/*.json")); n != 8 {
		t.Errorf("webhook payloads = %d, want 4 sources x valid and invalid", n)
	}
}

func contains(in []string, s string) bool {
	i := sort.SearchStrings(sorted(in), s)
	return i < len(in) && sorted(in)[i] == s
}

func sorted(in []string) []string {
	out := append([]string(nil), in...)
	sort.Strings(out)
	return out
}
