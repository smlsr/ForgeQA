package s07authoring

import (
	"os"
	"path/filepath"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

func TestScope_ContainsJudgesPathsAgainstAllowAndDeny(t *testing.T) {
	root := t.TempDir()
	sc := newScope(root, &common.WriteScope{
		Allow: []string{"tests/**", "e2e", "**/*_test.go", "pkg/*/gen"},
		Deny:  []string{"tests/secret/**"},
	})
	cases := map[string]bool{
		"tests/a/b.ts":           true,
		"tests/secret/a.ts":      false,
		"e2e/x.spec.ts":          true,
		"pkg/orders/a_test.go":   true,
		"src/main.go":            false,
		"src/main_test.go":       true,
		"../outside_test.go":     false,
		"/etc/passwd_test.go":    false,
		"tests/../src/main.go":   false,
		".git/hooks/a_test.go":   false,
		"tests/.git/config":      false,
		"":                       false,
		"pkg/orders/gen/file.go": false,
	}
	for p, want := range cases {
		if got := sc.contains(p); got != want {
			t.Errorf("contains(%q) = %v, want %v", p, got, want)
		}
	}
}

func TestScope_ASymlinkOutOfTheAllowedDirIsRefused(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "tests"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "src"), filepath.Join(root, "tests", "link")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	sc := newScope(root, &common.WriteScope{Allow: []string{"tests/**"}})
	if sc.contains("tests/link/x.go") {
		t.Error("tests/link/x.go resolves to src/x.go and must be outside tests/**")
	}
	if !sc.contains("tests/real/x.go") {
		t.Error("tests/real/x.go must be inside tests/**")
	}
}

func TestScope_NoWriteScopeAllowsNothing(t *testing.T) {
	if newScope(t.TempDir(), nil).contains("tests/a_test.go") {
		t.Error("a nil write scope must deny every path")
	}
}

func TestParseLayout_ReadsLayoutLinesOfActiveConventions(t *testing.T) {
	l := ParseLayout([]common.MemoryEntry{
		{Section: common.MemorySectionConventions, Status: common.MemoryStatusActive,
			Body: "Tests live near the code.\n- `layout.go: internal/orders/`\n* Layout.Languages: Go, TypeScript\nlayout.fixtures: tests/data\nlayout.ci: .github/workflows/qa.yml\nlayout.bad\nlayout.empty:"},
		{Section: common.MemorySectionConventions, Status: common.MemoryStatusStale, Body: "layout.python: old"},
		{Section: common.MemorySectionServices, Status: common.MemoryStatusActive, Body: "layout.python: services"},
	})
	if l.Dirs["go"] != "internal/orders" || len(l.Dirs) != 1 {
		t.Errorf("dirs = %v", l.Dirs)
	}
	if len(l.Languages) != 2 || l.Languages[0] != "go" || l.Languages[1] != "typescript" {
		t.Errorf("languages = %v", l.Languages)
	}
	if l.Fixtures != "tests/data" || l.CI != ".github/workflows/qa.yml" {
		t.Errorf("fixtures = %q, ci = %q", l.Fixtures, l.CI)
	}
}

func TestConcretize_TurnsOutputGlobsIntoFiles(t *testing.T) {
	c := common.TestCase{ID: "c-AC-1", Kind: common.TestKindUnit}
	cases := []struct {
		glob, lang string
		layout     Layout
		want       string
	}{
		{"**/*_test.go", "go", Layout{}, "c_ac_1_test.go"},
		{"**/*_test.go", "go", Layout{Dirs: map[string]string{"go": "internal/x"}}, "internal/x/c_ac_1_test.go"},
		{"tests/tools/**", "python", Layout{}, "tests/tools/c_ac_1_test.py"},
		{"tests/tools/**", "bash", Layout{Dirs: map[string]string{"bash": "elsewhere"}}, "tests/tools/c_ac_1.sh"},
		{"testdata/datasets/**", "go", Layout{}, "testdata/datasets/c_ac_1_test.go"},
		{"tests/*/api/*.spec.ts", "typescript", Layout{}, "tests/c_ac_1/api/c_ac_1.spec.ts"},
		{"tests/one.spec.ts", "typescript", Layout{}, "tests/one.spec.ts"},
		{"tests/tools", "node", Layout{}, "tests/tools/c_ac_1.test.js"},
		{"", "go", Layout{}, ""},
	}
	for _, tc := range cases {
		if got := concretize(tc.glob, tc.lang, c, tc.layout); got != tc.want {
			t.Errorf("concretize(%q, %s) = %q, want %q", tc.glob, tc.lang, got, tc.want)
		}
	}
	data := common.TestCase{ID: "d1", Kind: common.TestKindData}
	if got := concretize("tests/datasets/**", "python", data, Layout{}); got != "tests/datasets/d1.json" {
		t.Errorf("data case = %q, want a .json file", got)
	}
}

func TestLanguage_PrefersTheProjectThenTheSkillOrder(t *testing.T) {
	sk := common.SkillManifest{Languages: []string{"python", "go"}, OutputPaths: map[string][]string{"go": {"a"}, "python": {"b"}, "bash": {"c"}}}
	if got := language(sk, Layout{}); got != "python" {
		t.Errorf("skill order: language = %q, want python", got)
	}
	if got := language(sk, Layout{Languages: []string{"rust", "go"}}); got != "go" {
		t.Errorf("project preference: language = %q, want go", got)
	}
	bare := common.SkillManifest{OutputPaths: map[string][]string{"bash": {"c"}, "node": {"d"}, "go": {"e"}}}
	if got := language(bare, Layout{}); got != "go" {
		t.Errorf("fixed order: language = %q, want go", got)
	}
	if got := language(common.SkillManifest{}, Layout{}); got != "" {
		t.Errorf("no outputPaths: language = %q, want empty", got)
	}
}

func TestSplit_GroupsByFamilyThenBatches(t *testing.T) {
	mk := func(id string, k common.TestKind) authoredCase {
		return authoredCase{c: common.TestCase{ID: id, Kind: k}}
	}
	var cases []authoredCase
	for _, k := range []common.TestKind{common.TestKindUi, common.TestKindApi, common.TestKindUnit, common.TestKindIntegration, common.TestKindUi} {
		cases = append(cases, mk(string(k)+string(rune('a'+len(cases))), k))
	}
	if got := split(cases, 5); len(got) != 1 || len(got[0]) != 5 {
		t.Fatalf("5 cases at max 5 = %d groups, want one of 5", len(got))
	}
	got := split(cases, 4)
	if len(got) != 3 || len(got[0]) != 2 || got[0][0].c.Kind != common.TestKindUnit || got[1][0].c.Kind != common.TestKindApi || len(got[2]) != 2 {
		t.Fatalf("groups = %+v, want unit/integration, api, ui", got)
	}
	if got := split(nil, 4); got != nil {
		t.Errorf("no cases = %v, want nil", got)
	}
}
