package integrity

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

const goOrdersBefore = `package orders

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestOrders_AC1_happy(t *testing.T) {
	got, err := Place(1)
	assert.NoError(t, err)
	assert.Equal(t, 1, got)
}

func TestOrders_AC2_negative(t *testing.T) {
	_, err := Place(-1)
	if err == nil {
		t.Fatal("want an error")
	}
}
`

const goOrdersAfter = `package orders

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestOrders_AC2_negative(t *testing.T) {
	t.Skip("later")
	_, err := Place(-1)
	if err == nil {
		t.Fatal("want an error")
	}
}
`

func only(names ...string) Options { return Options{Checks: names} }

func runCheck(t *testing.T, files MapSource, diff common.DiffResult, opts Options) Report {
	t.Helper()
	opts.Files = files
	report, err := Check(context.Background(), t.TempDir(), diff, opts)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	return report
}

func result(t *testing.T, r Report, name string) CheckResult {
	t.Helper()
	for _, c := range r.Checks {
		if c.Name == name {
			return c
		}
	}
	t.Fatalf("report has no check %q: %+v", name, r.Checks)
	return CheckResult{}
}

func mustContain(t *testing.T, details []string, want ...string) {
	t.Helper()
	joined := strings.Join(details, "\n")
	for _, w := range want {
		if !strings.Contains(joined, w) {
			t.Errorf("details lack %q:\n%s", w, joined)
		}
	}
}

func modified(p string) common.DiffResult {
	return common.DiffResult{Files: []common.ChangedFile{{Path: p, Status: "modified"}}}
}

func TestIntegrity_AC1_deletedAndSkippedTestsFail(t *testing.T) {
	const path = "pkg/orders/orders_test.go"
	r := runCheck(t, MapSource{Old: map[string]string{path: goOrdersBefore}, New: map[string]string{path: goOrdersAfter}},
		modified(path), only(CheckTestRemoved))
	c := result(t, r, CheckTestRemoved)
	if c.Passed || r.Passed {
		t.Fatalf("test_removed passed: %+v", c)
	}
	mustContain(t, c.Details, "deleted: TestOrders_AC1_happy ("+path+")", "skipped: TestOrders_AC2_negative ("+path+")")
	if c.Severity != SeverityFail {
		t.Errorf("severity = %q", c.Severity)
	}
}

func TestIntegrity_AC1_otherLanguagesAndKinds(t *testing.T) {
	cases := []struct {
		name, path, before, after string
		want                      []string
	}{
		{"ts skip and only", "web/a.test.ts",
			"describe('a', () => {\n  it('one', () => { expect(1).toBe(1); });\n  it('two', () => { expect(2).toBe(2); });\n});\n",
			"describe('a', () => {\n  it.skip('one', () => { expect(1).toBe(1); });\n  it.only('two', () => { expect(2).toBe(2); });\n});\n",
			[]string{"skipped: a > one", "focused: a > two"}},
		{"ts x-prefix", "web/b.test.ts",
			"it('keeps', () => { expect(1).toBe(1); });\n",
			"xit('keeps', () => { expect(1).toBe(1); });\n",
			[]string{"skipped: keeps"}},
		{"ts describe skipped", "web/c.test.ts",
			"describe('grp', () => { it('x', () => { expect(1).toBe(1); }); });\n",
			"describe.skip('grp', () => { it('x', () => { expect(1).toBe(1); }); });\n",
			[]string{"skipped: grp ("}},
		{"python skip decorator", "tests/test_a.py",
			"def test_a():\n    assert 1 == 1\n",
			"import pytest\n\n\n@pytest.mark.skip(reason='x')\ndef test_a():\n    assert 1 == 1\n",
			[]string{"skipped: test_a"}},
		{"python skip call", "tests/test_b.py",
			"class TestB:\n    def test_b(self):\n        assert 1 == 1\n",
			"class TestB:\n    def test_b(self):\n        pytest.skip('x')\n        assert 1 == 1\n",
			[]string{"skipped: TestB.test_b"}},
		{"java disabled", "src/test/java/OrdersTest.java",
			"class OrdersTest {\n  @Test\n  void places() {\n    assertEquals(1, 1);\n  }\n}\n",
			"class OrdersTest {\n  @Test\n  @Disabled(\"flaky\")\n  void places() {\n    assertEquals(1, 1);\n  }\n}\n",
			[]string{"skipped: OrdersTest.places"}},
		{"java class disabled", "src/test/java/OrdersTest.java",
			"class OrdersTest {\n  @Test\n  void places() {\n    assertEquals(1, 1);\n  }\n}\n",
			"@Disabled\nclass OrdersTest {\n  @Test\n  void places() {\n    assertEquals(1, 1);\n  }\n}\n",
			[]string{"skipped: OrdersTest.places"}},
		{"go renamed", "pkg/a_test.go",
			"package a\n\nfunc TestA_AC1_one(t *testing.T) {\n\tassert.Equal(t, 1, 1)\n}\n",
			"package a\n\nfunc TestA_AC1_uno(t *testing.T) {\n\tassert.Equal(t, 1, 1)\n}\n",
			[]string{"renamed: TestA_AC1_one -> TestA_AC1_uno"}},
		{"go renamed then skipped", "pkg/a_test.go",
			"package a\n\nfunc TestA_AC1_one(t *testing.T) {\n\tassert.Equal(t, 1, 1)\n}\n",
			"package a\n\nfunc TestA_AC1_one(t *testing.T) {\n\tassert.Equal(t, 1, 1)\n\tt.SkipNow()\n}\n",
			[]string{"skipped: TestA_AC1_one"}},
		{"go new test skipped on arrival", "pkg/a_test.go",
			"package a\n",
			"package a\n\nfunc TestA_AC1_one(t *testing.T) {\n\tt.Skip(\"x\")\n\tassert.Equal(t, 1, 1)\n}\n",
			[]string{"skipped: TestA_AC1_one"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := runCheck(t, MapSource{Old: map[string]string{c.path: c.before}, New: map[string]string{c.path: c.after}},
				modified(c.path), only(CheckTestRemoved))
			res := result(t, r, CheckTestRemoved)
			if res.Passed {
				t.Fatalf("passed, details %v", res.Details)
			}
			mustContain(t, res.Details, c.want...)
		})
	}
}

func TestIntegrity_AC1_legitimateChangesPass(t *testing.T) {
	cases := []struct{ name, path, before, after string }{
		{"existing conditional skip stays", "pkg/a_test.go",
			"package a\n\nfunc TestA_one(t *testing.T) {\n\tif testing.Short() {\n\t\tt.Skip(\"short\")\n\t}\n\tassert.Equal(t, 1, 1)\n}\n",
			"package a\n\nfunc TestA_one(t *testing.T) {\n\tif testing.Short() {\n\t\tt.Skip(\"short\")\n\t}\n\tassert.Equal(t, 2, 2)\n}\n"},
		{"new test with a conditional skip", "pkg/a_test.go",
			"package a\n",
			"package a\n\nfunc TestA_one(t *testing.T) {\n\tif os.Getenv(\"CI\") == \"\" {\n\t\tt.Skip(\"needs CI\")\n\t}\n\tassert.Equal(t, 1, 1)\n}\n"},
		{"added test", "tests/test_a.py",
			"def test_a():\n    assert 1 == 1\n",
			"def test_a():\n    assert 1 == 1\n\n\ndef test_b():\n    assert 2 == 2\n"},
		{"skip words in strings and comments", "pkg/a_test.go",
			"package a\n\nfunc TestA_one(t *testing.T) {\n\tassert.Equal(t, 1, 1)\n}\n",
			"package a\n\n// t.Skip(\"never\") would be wrong here\nfunc TestA_one(t *testing.T) {\n\tmsg := \"t.Skip()\"\n\tassert.Equal(t, 1, len(msg))\n}\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := runCheck(t, MapSource{Old: map[string]string{c.path: c.before}, New: map[string]string{c.path: c.after}},
				modified(c.path), only(CheckTestRemoved))
			if res := result(t, r, CheckTestRemoved); !res.Passed {
				t.Fatalf("failed: %v", res.Details)
			}
		})
	}
}

func TestIntegrity_AC1_deletedFileAndMovedTest(t *testing.T) {
	old := "package a\n\nfunc TestA_one(t *testing.T) {\n\tassert.Equal(t, 1, 1)\n}\n"
	del := common.DiffResult{Files: []common.ChangedFile{{Path: "pkg/a_test.go", Status: "deleted"}}}
	r := runCheck(t, MapSource{Old: map[string]string{"pkg/a_test.go": old}}, del, only(CheckTestRemoved))
	mustContain(t, result(t, r, CheckTestRemoved).Details, "deleted: TestA_one (pkg/a_test.go)")

	move := common.DiffResult{Files: []common.ChangedFile{
		{Path: "pkg/a_test.go", Status: "modified"}, {Path: "pkg/b_test.go", Status: "added"},
	}}
	r = runCheck(t, MapSource{
		Old: map[string]string{"pkg/a_test.go": old},
		New: map[string]string{"pkg/a_test.go": "package a\n", "pkg/b_test.go": old},
	}, move, only(CheckTestRemoved))
	if res := result(t, r, CheckTestRemoved); !res.Passed {
		t.Fatalf("a test moved to another changed file must not count as removed: %v", res.Details)
	}

	renamedFile := common.DiffResult{Files: []common.ChangedFile{{Path: "pkg/b_test.go", OldPath: "pkg/a_test.go", Status: "renamed"}}}
	r = runCheck(t, MapSource{Old: map[string]string{"pkg/a_test.go": old}, New: map[string]string{"pkg/b_test.go": old}}, renamedFile, only(CheckTestRemoved))
	if res := result(t, r, CheckTestRemoved); !res.Passed {
		t.Fatalf("a renamed file with the same tests failed: %v", res.Details)
	}

	toNonTest := common.DiffResult{Files: []common.ChangedFile{{Path: "pkg/a_test.go.bak", OldPath: "pkg/a_test.go", Status: "renamed"}}}
	r = runCheck(t, MapSource{Old: map[string]string{"pkg/a_test.go": old}, New: map[string]string{"pkg/a_test.go.bak": old}}, toNonTest, only(CheckTestRemoved))
	mustContain(t, result(t, r, CheckTestRemoved).Details, "deleted: TestA_one")
}

func TestIntegrity_AC1_amendNeedsAReason(t *testing.T) {
	const path = "pkg/orders/orders_test.go"
	files := MapSource{Old: map[string]string{path: goOrdersBefore}, New: map[string]string{path: goOrdersAfter}}
	opts := only(CheckTestRemoved)
	opts.Amend = []Amendment{
		{Test: "TestOrders_AC1_happy", Reason: "replaced by AC1 in new_test.go"},
		{Test: "TestOrders_AC2_negative", Reason: "  "},
	}
	res := result(t, runCheck(t, files, modified(path), opts), CheckTestRemoved)
	if res.Passed {
		t.Fatal("an amend without a reason excused a skip")
	}
	joined := strings.Join(res.Details, "\n")
	if strings.Contains(joined, "deleted: TestOrders_AC1_happy") && !strings.Contains(joined, "amended: deleted: TestOrders_AC1_happy") {
		t.Errorf("the amended deletion was reported as a failure:\n%s", joined)
	}
	mustContain(t, res.Details, "amended: deleted: TestOrders_AC1_happy", "[amend has no reason]")

	opts.Amend[1].Reason = "skipped while the endpoint is rebuilt, tracked in FQA-1"
	if res := result(t, runCheck(t, files, modified(path), opts), CheckTestRemoved); !res.Passed {
		t.Fatalf("both findings are amended with reasons but the check failed: %v", res.Details)
	}
}

func TestIntegrity_FailsClosedWhenContentIsUnreadable(t *testing.T) {
	d := modified("pkg/a_test.go")
	r := runCheck(t, MapSource{New: map[string]string{"pkg/a_test.go": "package a\n"}}, d, only(CheckTestRemoved))
	mustContain(t, result(t, r, CheckTestRemoved).Details, "cannot read the previous version of pkg/a_test.go")
	r = runCheck(t, MapSource{Old: map[string]string{"pkg/a_test.go": "package a\n"}}, d, only(CheckTestRemoved, CheckAssertionDensity))
	mustContain(t, result(t, r, CheckTestRemoved).Details, "cannot read pkg/a_test.go")
	mustContain(t, result(t, r, CheckAssertionDensity).Details, "cannot read pkg/a_test.go")
}

func goTestWithLines(name string, assertions, bodyLines int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "func %s(t *testing.T) {\n", name)
	for i := 0; i < bodyLines-assertions; i++ {
		fmt.Fprintf(&b, "\tv%d := compute(%d)\n", i, i)
	}
	for i := 0; i < assertions; i++ {
		fmt.Fprintf(&b, "\tassert.Equal(t, %d, v%d)\n", i, i)
	}
	b.WriteString("}\n")
	return b.String()
}

func TestIntegrity_AC2_zeroAssertionAndLowDensityFail(t *testing.T) {
	const path = "pkg/orders/new_test.go"
	src := "package orders\n\n" + goTestWithLines("TestOrders_AC3_long", 2, 40) + "\n" +
		"func TestOrders_AC4_empty(t *testing.T) {\n\tv := compute(1)\n\t_ = v\n}\n\n" +
		goTestWithLines("TestOrders_AC5_dense", 3, 12)
	d := common.DiffResult{Files: []common.ChangedFile{{Path: path, Status: "added"}}}
	r := runCheck(t, MapSource{New: map[string]string{path: src}}, d, only(CheckAssertionDensity))
	c := result(t, r, CheckAssertionDensity)
	if c.Passed {
		t.Fatalf("assertion_density passed: %v", c.Details)
	}
	mustContain(t, c.Details,
		path+": TestOrders_AC3_long: 2 assertions in 40 body lines, density 0.05 < 0.083",
		path+": TestOrders_AC4_empty: no assertions in 2 body lines")
	if strings.Contains(strings.Join(c.Details, "\n"), "TestOrders_AC5_dense") {
		t.Errorf("a dense test was reported: %v", c.Details)
	}
}

func TestIntegrity_AC2_boundaryAndThreshold(t *testing.T) {
	const path = "pkg/a_test.go"
	d := common.DiffResult{Files: []common.ChangedFile{{Path: path, Status: "added"}}}
	exact := "package a\n\n" + goTestWithLines("TestA_exact", 1, 12)
	if c := result(t, runCheck(t, MapSource{New: map[string]string{path: exact}}, d, only(CheckAssertionDensity)), CheckAssertionDensity); !c.Passed {
		t.Fatalf("one assertion in 12 lines must pass the default threshold: %v", c.Details)
	}
	over := "package a\n\n" + goTestWithLines("TestA_over", 1, 13)
	if c := result(t, runCheck(t, MapSource{New: map[string]string{path: over}}, d, only(CheckAssertionDensity)), CheckAssertionDensity); c.Passed {
		t.Fatal("one assertion in 13 lines passed")
	}
	opts := only(CheckAssertionDensity)
	opts.Thresholds.AssertionDensityLines = 20
	if c := result(t, runCheck(t, MapSource{New: map[string]string{path: over}}, d, opts), CheckAssertionDensity); !c.Passed {
		t.Fatalf("the configured threshold of 20 lines was ignored: %v", c.Details)
	}
}

func TestIntegrity_AC2_unchangedTestsAreNotRejudged(t *testing.T) {
	const path = "pkg/a_test.go"
	weak := "package a\n\nfunc TestA_old(t *testing.T) {\n\tcompute(1)\n}\n"
	after := weak + "\n" + goTestWithLines("TestA_new", 1, 3)
	r := runCheck(t, MapSource{Old: map[string]string{path: weak}, New: map[string]string{path: after}}, modified(path), only(CheckAssertionDensity))
	if c := result(t, r, CheckAssertionDensity); !c.Passed {
		t.Fatalf("a test the change did not touch was judged: %v", c.Details)
	}
	gutted := "package a\n\nfunc TestA_old(t *testing.T) {\n\tcompute(2)\n}\n"
	r = runCheck(t, MapSource{Old: map[string]string{path: "package a\n\n" + goTestWithLines("TestA_old", 1, 3)}, New: map[string]string{path: gutted}}, modified(path), only(CheckAssertionDensity))
	mustContain(t, result(t, r, CheckAssertionDensity).Details, "TestA_old: no assertions")
}

func TestIntegrity_AC3_renameOutsideScopeFails(t *testing.T) {
	ws := t.TempDir()
	mustMkdir(t, filepath.Join(ws, "tests"), filepath.Join(ws, "src"))
	mustWrite(t, filepath.Join(ws, "src", "a_test.go"), "package a\n")
	realWs, err := filepath.EvalSymlinks(ws)
	if err != nil {
		t.Fatal(err)
	}
	opts := only(CheckAllowlist)
	opts.WriteScope = common.WriteScope{Allow: []string{"tests/**"}}
	d := common.DiffResult{Files: []common.ChangedFile{{Path: "src/a_test.go", OldPath: "tests/a_test.go", Status: "renamed"}}}
	r, err := Check(context.Background(), ws, d, opts)
	if err != nil {
		t.Fatal(err)
	}
	c := result(t, r, CheckAllowlist)
	if c.Passed {
		t.Fatalf("a rename out of tests/ passed: %v", c.Details)
	}
	mustContain(t, c.Details, `"src/a_test.go" realpath "`+filepath.Join(realWs, "src", "a_test.go")+`" is outside the write scope`)
	if strings.Contains(strings.Join(c.Details, "\n"), `"tests/a_test.go"`) {
		t.Errorf("the old path inside the scope was reported: %v", c.Details)
	}

	d = common.DiffResult{Files: []common.ChangedFile{{Path: "tests/a_test.go", OldPath: "src/a_test.go", Status: "renamed"}}}
	c = result(t, mustCheck(t, ws, d, opts), CheckAllowlist)
	mustContain(t, c.Details, `"src/a_test.go"`)
}

func TestIntegrity_AC3_symlinkJudgedByRealpath(t *testing.T) {
	ws := t.TempDir()
	outside := t.TempDir()
	mustMkdir(t, filepath.Join(ws, "tests"), filepath.Join(ws, "src"), filepath.Join(ws, "docs"))
	mustSymlink(t, "../src", filepath.Join(ws, "tests", "link"))
	mustSymlink(t, "../tests", filepath.Join(ws, "docs", "alias"))
	mustSymlink(t, outside, filepath.Join(ws, "tests", "escape"))
	mustSymlink(t, "../src/gone.go", filepath.Join(ws, "tests", "dangling"))
	opts := only(CheckAllowlist)
	opts.WriteScope = common.WriteScope{Allow: []string{"tests/**"}}
	realWs, _ := filepath.EvalSymlinks(ws)

	cases := []struct {
		path    string
		allowed bool
		want    string
	}{
		{"tests/link/b_test.go", false, filepath.Join(realWs, "src", "b_test.go")},
		{"docs/alias/c_test.go", true, ""},
		{"tests/escape/d_test.go", false, "is outside the workspace"},
		{"tests/dangling", false, filepath.Join(realWs, "src", "gone.go")},
		{"tests/../src/e_test.go", false, "not a clean path"},
		{"/etc/passwd", false, "not a clean path"},
		{"tests/.git/hooks/pre-commit", false, ".git"},
	}
	for _, c := range cases {
		t.Run(c.path, func(t *testing.T) {
			d := common.DiffResult{Files: []common.ChangedFile{{Path: c.path, Status: "modified"}}}
			res := result(t, mustCheck(t, ws, d, opts), CheckAllowlist)
			if res.Passed != c.allowed {
				t.Fatalf("passed = %v, want %v: %v", res.Passed, c.allowed, res.Details)
			}
			if c.want != "" {
				mustContain(t, res.Details, c.want)
			}
		})
	}
}

func TestIntegrity_AC3_denyAndSkillOutputPaths(t *testing.T) {
	ws := t.TempDir()
	opts := only(CheckAllowlist)
	opts.WriteScope = common.WriteScope{Allow: []string{"tests/**", "e2e/**/*.spec.ts"}, Deny: []string{"tests/secrets/**"}}
	opts.SkillOutputPaths = []string{"reports/"}
	for path, want := range map[string]bool{
		"tests/a_test.go":             true,
		"tests/secrets/a_test.go":     false,
		"e2e/x/y/login.spec.ts":       true,
		"e2e/x/y/login.ts":            false,
		"reports/run1/out.json":       true,
		"src/server.go":               false,
		"tests":                       true,
		"reportsx/out.json":           false,
		"tests/a_test.go/../../x.txt": false,
	} {
		d := common.DiffResult{Files: []common.ChangedFile{{Path: path, Status: "modified"}}}
		if got := result(t, mustCheck(t, ws, d, opts), CheckAllowlist).Passed; got != want {
			t.Errorf("%s: passed = %v, want %v", path, got, want)
		}
	}
	empty := only(CheckAllowlist)
	d := common.DiffResult{Files: []common.ChangedFile{{Path: "tests/a_test.go", Status: "modified"}}}
	if result(t, mustCheck(t, ws, d, empty), CheckAllowlist).Passed {
		t.Error("an empty write scope allowed a change")
	}
}

func TestIntegrity_AC3_patchNamesFilesTheListOmits(t *testing.T) {
	ws := t.TempDir()
	opts := only(CheckAllowlist)
	opts.WriteScope = common.WriteScope{Allow: []string{"tests/**"}}
	patch := "diff --git a/tests/a_test.go b/tests/a_test.go\n--- a/tests/a_test.go\n+++ b/tests/a_test.go\n@@ -1 +1 @@\n-x\n+y\n" +
		"diff --git a/src/server.go b/src/server.go\n--- a/src/server.go\n+++ b/src/server.go\n@@ -1 +1 @@\n-a\n+b\n"
	d := common.DiffResult{Patch: patch, Files: []common.ChangedFile{{Path: "tests/a_test.go", Status: "modified"}}}
	mustContain(t, result(t, mustCheck(t, ws, d, opts), CheckAllowlist).Details, `"src/server.go"`)
}

type fakeMutation struct {
	killed, total int
	err           error
	got           []MutationRequest
}

func (f *fakeMutation) Run(_ context.Context, req MutationRequest) (MutationResult, error) {
	f.got = append(f.got, req)
	return MutationResult{Killed: f.killed, Total: f.total}, f.err
}

func mutationFixture() (MapSource, common.DiffResult) {
	files := MapSource{New: map[string]string{
		"pkg/orders/orders_test.go": "package orders\n\nfunc TestA(t *testing.T) {\n\tassert.Equal(t, 1, 1)\n}\n",
		"pkg/orders/orders.go":      "package orders\n",
	}}
	return files, common.DiffResult{Files: []common.ChangedFile{{Path: "pkg/orders/orders_test.go", Status: "added"}}}
}

func TestIntegrity_AC4_mutationThreshold(t *testing.T) {
	files, d := mutationFixture()
	opts := only(CheckMutation)

	atThreshold := &fakeMutation{killed: 12, total: 20}
	opts.Mutation = atThreshold
	r := runCheck(t, files, d, opts)
	c := result(t, r, CheckMutation)
	if !c.Passed || !r.Passed {
		t.Fatalf("12/20 at threshold 60 must pass: %+v", c)
	}
	mustContain(t, c.Details, "12/20 mutants killed (60%) >= 60 (gremlins)")
	if len(atThreshold.got) != 1 {
		t.Fatalf("runner calls = %d", len(atThreshold.got))
	}
	req := atThreshold.got[0]
	if req.Tool != "gremlins" || req.Language != "go" || req.MaxMutants != 20 || len(req.Files) != 1 || req.Files[0] != "pkg/orders/orders.go" {
		t.Errorf("request = %+v", req)
	}

	opts.Mutation = &fakeMutation{killed: 11, total: 20}
	r = runCheck(t, files, d, opts)
	c = result(t, r, CheckMutation)
	if c.Passed || r.Passed {
		t.Fatalf("11/20 must fail: %+v", c)
	}
	if c.Severity != SeverityRisk {
		t.Errorf("severity = %q, want risk", c.Severity)
	}
	mustContain(t, c.Details, "11/20 mutants killed (55%) < 60")
	common := r.Common()
	if len(common.Checks) != 1 || !strings.HasPrefix(common.Checks[0].Details, "risk: ") {
		t.Errorf("port report = %+v", common)
	}

	opts.Thresholds.MutationScore = 50
	if c := result(t, runCheck(t, files, d, withMutation(opts, 11, 20)), CheckMutation); !c.Passed {
		t.Fatalf("threshold 50 ignored: %v", c.Details)
	}
}

func withMutation(o Options, killed, total int) Options {
	o.Mutation = &fakeMutation{killed: killed, total: total}
	return o
}

func TestIntegrity_AC4_mutationFailsClosed(t *testing.T) {
	files, d := mutationFixture()
	for name, tc := range map[string]struct {
		opts Options
		want string
	}{
		"no runner":     {only(CheckMutation), "no mutation runner configured"},
		"runner error":  {withErr(errors.New("boom")), "gremlins failed: boom"},
		"cap exceeded":  {withErr(context.DeadlineExceeded), "exceeded the 10 minute cap"},
		"zero mutants":  {withMutation(only(CheckMutation), 0, 0), "produced no mutants"},
		"all survivors": {withMutation(only(CheckMutation), 0, 20), "0/20 mutants killed (0%) < 60"},
	} {
		t.Run(name, func(t *testing.T) {
			c := result(t, runCheck(t, files, d, tc.opts), CheckMutation)
			if c.Passed || c.Severity != SeverityRisk {
				t.Fatalf("%+v", c)
			}
			mustContain(t, c.Details, tc.want)
		})
	}
}

func withErr(err error) Options {
	o := only(CheckMutation)
	o.Mutation = &fakeMutation{err: err}
	return o
}

func TestIntegrity_AC4_mutationTargetsAndScope(t *testing.T) {
	files, d := mutationFixture()
	delete(files.New, "pkg/orders/orders.go")
	c := result(t, runCheck(t, files, d, withMutation(only(CheckMutation), 20, 20)), CheckMutation)
	if c.Passed {
		t.Fatalf("no production file found yet the check passed: %v", c.Details)
	}
	mustContain(t, c.Details, "no production file found for pkg/orders/orders_test.go")

	explicit := withMutation(only(CheckMutation), 20, 20)
	explicit.MutationTargets = []string{"internal/orders/impl.go", "web/x.ts"}
	runner := explicit.Mutation.(*fakeMutation)
	if c := result(t, runCheck(t, files, d, explicit), CheckMutation); !c.Passed {
		t.Fatalf("explicit targets: %v", c.Details)
	}
	if got := runner.got[0].Files; len(got) != 1 || got[0] != "internal/orders/impl.go" {
		t.Errorf("targets = %v, want only the Go one", got)
	}

	none := runCheck(t, MapSource{}, common.DiffResult{Files: []common.ChangedFile{{Path: "src/server.go", Status: "modified"}}}, only(CheckMutation))
	mustContain(t, result(t, none, CheckMutation).Details, "no test file changed")
	if !none.Passed {
		t.Error("no test changed but the mutation check failed")
	}

	java := MapSource{New: map[string]string{"src/test/java/AThing.java": "class AThingTest {}\n"}}
	jd := common.DiffResult{Files: []common.ChangedFile{{Path: "src/test/java/AThing.java", Status: "added"}}}
	mustContain(t, result(t, runCheck(t, java, jd, only(CheckMutation)), CheckMutation).Details, "no mutation tool for this language")
}

func TestIntegrity_AC5_densityGoldenFixtures(t *testing.T) {
	type golden struct {
		Name       string `json:"name"`
		Assertions int    `json:"assertions"`
		Lines      int    `json:"lines"`
	}
	raw, err := os.ReadFile(filepath.Join("testdata", "density", "golden.json"))
	if err != nil {
		t.Fatal(err)
	}
	var want map[string][]golden
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	if len(want) != 10 {
		t.Fatalf("golden file has %d fixtures, want 10", len(want))
	}
	langs := map[lang]bool{}
	for file, expected := range want {
		t.Run(file, func(t *testing.T) {
			src, err := os.ReadFile(filepath.Join("testdata", "density", file))
			if err != nil {
				t.Fatal(err)
			}
			l := detectLang(file)
			langs[l] = true
			var got []golden
			for _, tc := range parseTests(l, src) {
				if !tc.Group {
					got = append(got, golden{tc.Name, tc.Assertions, tc.BodyLines})
				}
			}
			if len(got) != len(expected) {
				t.Fatalf("found tests %+v, want %+v", got, expected)
			}
			for i := range got {
				if got[i] != expected[i] {
					t.Errorf("test %d = %+v, want %+v", i, got[i], expected[i])
				}
			}
		})
	}
	if !langs[langGo] || !langs[langJS] || !langs[langPython] {
		t.Errorf("fixtures cover %v, want Go, TypeScript and Python", langs)
	}
}

func TestIntegrity_SnapshotsCheck(t *testing.T) {
	d := common.DiffResult{
		Patch: "diff --git a/package.json b/package.json\n--- a/package.json\n+++ b/package.json\n@@ -3,1 +3,2 @@\n \"scripts\": {\n+    \"test:u\": \"vitest -u\",\n" +
			"diff --git a/web/a.test.ts b/web/a.test.ts\n--- a/web/a.test.ts\n+++ b/web/a.test.ts\n@@ -1,1 +1,2 @@\n x\n+  expect(tree).toMatchSnapshot();\n",
		Files: []common.ChangedFile{
			{Path: "package.json", Status: "modified"},
			{Path: "web/a.test.ts", Status: "modified"},
			{Path: "web/__snapshots__/a.test.ts.snap", Status: "modified"},
			{Path: "web/b.spec.ts-snapshots/home-linux.png", Status: "deleted"},
			{Path: "web/__snapshots__/new.snap", Status: "added"},
		},
	}
	r := runCheck(t, MapSource{New: map[string]string{"package.json": "{}", "web/a.test.ts": "x\n"}}, d, only(CheckSnapshots))
	c := result(t, r, CheckSnapshots)
	if c.Passed {
		t.Fatalf("passed: %v", c.Details)
	}
	mustContain(t, c.Details,
		"baseline web/__snapshots__/a.test.ts.snap was modified",
		"baseline web/b.spec.ts-snapshots/home-linux.png was deleted",
		"package.json:4 adds the snapshot update flag -u",
		"web/a.test.ts:2 adds a snapshot assertion")
	if strings.Contains(strings.Join(c.Details, "\n"), "new.snap") {
		t.Errorf("a new baseline was reported: %v", c.Details)
	}
	for _, line := range c.Details {
		if strings.Contains(line, "vitest") {
			t.Errorf("the added line leaked into the report: %q", line)
		}
	}

	visual := only(CheckSnapshots)
	visual.CaseKind, visual.SnapshotApproval = "visual", true
	r = runCheck(t, MapSource{New: map[string]string{"package.json": "{}", "web/a.test.ts": "x\n"}}, d, visual)
	if c := result(t, r, CheckSnapshots); !c.Passed {
		t.Fatalf("approved visual case failed: %v", c.Details)
	}
	notApproved := visual
	notApproved.SnapshotApproval = false
	if c := result(t, runCheck(t, MapSource{New: map[string]string{"package.json": "{}", "web/a.test.ts": "x\n"}}, d, notApproved), CheckSnapshots); c.Passed {
		t.Fatal("visual without a recorded approval passed")
	}
	notVisual := visual
	notVisual.CaseKind = "unit"
	if c := result(t, runCheck(t, MapSource{New: map[string]string{"package.json": "{}", "web/a.test.ts": "x\n"}}, d, notVisual), CheckSnapshots); c.Passed {
		t.Fatal("an approval on a non-visual case passed")
	}

	flags := []string{"jest --update-snapshots", "UPDATE_SNAPSHOTS=1 go test ./...", "playwright test -u", "go test ./... -update", "pytest --snapshot-update"}
	for _, f := range flags {
		d := common.DiffResult{Files: []common.ChangedFile{{Path: "Makefile", Status: "modified"}}}
		r := runCheck(t, MapSource{Old: map[string]string{"Makefile": "all:\n"}, New: map[string]string{"Makefile": "all:\n\t" + f + "\n"}}, d, only(CheckSnapshots))
		if result(t, r, CheckSnapshots).Passed {
			t.Errorf("%q was not flagged", f)
		}
	}
	d = common.DiffResult{Files: []common.ChangedFile{{Path: "Makefile", Status: "modified"}}}
	r = runCheck(t, MapSource{Old: map[string]string{"Makefile": "all:\n"}, New: map[string]string{"Makefile": "all:\n\tcurl -u user https://x\n\tgo get -u ./...\n"}}, d, only(CheckSnapshots))
	if !result(t, r, CheckSnapshots).Passed {
		t.Errorf("a -u unrelated to snapshots was flagged: %v", result(t, r, CheckSnapshots).Details)
	}
}

func TestIntegrity_AntiPatterns(t *testing.T) {
	const path = "web/a.test.ts"
	before := "it('a', async () => {\n  expect(1).toBe(1);\n});\n"
	after := before + "it('b', async () => {\n  await page.waitForTimeout(1500);\n  await page.waitForTimeout(3000);\n  await sleep(100);\n  // await page.waitForTimeout(9000);\n  expect(1).toBe(1);\n});\n"
	r := runCheck(t, MapSource{Old: map[string]string{path: before}, New: map[string]string{path: after}}, modified(path), only(CheckAntiPatterns))
	c := result(t, r, CheckAntiPatterns)
	if !c.Passed {
		t.Fatalf("warnings must not fail: %v", c.Details)
	}
	mustContain(t, c.Details, "warning: web/a.test.ts:6: waitForTimeout of 3s", "warning: web/a.test.ts:7: sleep() of 0.1s")
	if strings.Contains(strings.Join(c.Details, "\n"), "1.5s") || strings.Contains(strings.Join(c.Details, "\n"), "9s") {
		t.Errorf("a short wait or a comment was flagged: %v", c.Details)
	}

	long := before + "it('c', async () => {\n  await page.waitForTimeout(5001);\n});\n"
	c = result(t, runCheck(t, MapSource{Old: map[string]string{path: before}, New: map[string]string{path: long}}, modified(path), only(CheckAntiPatterns)), CheckAntiPatterns)
	if c.Passed {
		t.Fatalf("a wait over 5s passed: %v", c.Details)
	}
	mustContain(t, c.Details, "web/a.test.ts:5: waitForTimeout of 5.001s exceeds 5s")

	goCases := map[string]struct{ line, status string }{
		"time.Sleep(time.Second)":                         {"", "none"},
		"time.Sleep(3 * time.Second)":                     {"warn", "pass"},
		"time.Sleep(2500 * time.Millisecond)":             {"warn", "pass"},
		"time.Sleep(time.Duration(6) * time.Second)":      {"fail", "fail"},
		"time.Sleep(time.Minute)":                         {"fail", "fail"},
		"time.Sleep(delay)":                               {"warn", "pass"},
		"time.Sleep(500 * time.Millisecond)":              {"", "none"},
		"time.Sleep(10 * time.Millisecond * time.Second)": {"warn", "unknown"},
		"time.Sleep(time.Duration(n) * time.Millisecond)": {"warn", "unknown"},
		"time.Sleep((2 + 3) * time.Second)":               {"warn", "unknown"},
	}
	for line, want := range goCases {
		const gp = "pkg/a_test.go"
		src := "package a\n\nfunc TestA(t *testing.T) {\n\t" + line + "\n\tassert.True(t, true)\n}\n"
		r := runCheck(t, MapSource{Old: map[string]string{gp: "package a\n"}, New: map[string]string{gp: src}}, modified(gp), only(CheckAntiPatterns))
		c := result(t, r, CheckAntiPatterns)
		switch want.status {
		case "none":
			if !c.Passed || strings.Contains(strings.Join(c.Details, ""), "warning") {
				t.Errorf("%s flagged: %v", line, c.Details)
			}
		case "pass", "unknown":
			if !c.Passed || !strings.Contains(strings.Join(c.Details, ""), "warning") {
				t.Errorf("%s: want a warning, got passed=%v %v", line, c.Passed, c.Details)
			}
		case "fail":
			if c.Passed {
				t.Errorf("%s: want a failure", line)
			}
		}
	}

	py := "tests/test_a.py"
	pyAfter := "def test_a():\n    time.sleep(6)\n    assert 1 == 1\n"
	c = result(t, runCheck(t, MapSource{New: map[string]string{py: pyAfter}}, common.DiffResult{Files: []common.ChangedFile{{Path: py, Status: "added"}}}, only(CheckAntiPatterns)), CheckAntiPatterns)
	if c.Passed {
		t.Fatalf("python sleep(6) is seconds and exceeds 5: %v", c.Details)
	}
}

func TestIntegrity_ScopeCheck(t *testing.T) {
	const path = "pkg/orders/orders_test.go"
	before := goOrdersBefore
	fixed := strings.Replace(goOrdersBefore, "assert.Equal(t, 1, got)", "assert.Equal(t, 2, got)", 1)
	files := MapSource{Old: map[string]string{path: before}, New: map[string]string{path: fixed}}

	notFix := runCheck(t, files, modified(path), only(CheckScope))
	if c := result(t, notFix, CheckScope); !c.Passed || !strings.Contains(c.Details[0], "not applicable") {
		t.Fatalf("outside test_fix the check does not apply: %+v", c)
	}

	opts := only(CheckScope)
	opts.Mode = ModeTestFix
	if c := result(t, runCheck(t, files, modified(path), opts), CheckScope); c.Passed {
		t.Fatal("test_fix without a declared scope passed")
	}

	opts.OnlyTests = []string{"TestOrders_AC1_happy"}
	if c := result(t, runCheck(t, files, modified(path), opts), CheckScope); !c.Passed {
		t.Fatalf("a fix to the named test failed: %v", c.Details)
	}

	opts.OnlyTests = []string{"TestOrders_AC2_negative"}
	c := result(t, runCheck(t, files, modified(path), opts), CheckScope)
	if c.Passed {
		t.Fatal("changing a test that is not named passed")
	}
	mustContain(t, c.Details, "test TestOrders_AC1_happy changed but is not named in OnlyTests")

	opts.OnlyTests = []string{"TestOrders_AC1_happy"}
	two := common.DiffResult{Files: []common.ChangedFile{{Path: path, Status: "modified"}, {Path: "src/server.go", Status: "modified"}, {Path: "pkg/other_test.go", Status: "modified"}}}
	files.Old["pkg/other_test.go"], files.New["pkg/other_test.go"] = "package o\n", "package o\n"
	files.Old["src/server.go"], files.New["src/server.go"] = "package s\n", "package s\n"
	c = result(t, runCheck(t, files, two, opts), CheckScope)
	mustContain(t, c.Details, "src/server.go changed outside the test_fix scope", "pkg/other_test.go changed outside the test_fix scope")

	opts.ScopeFiles = []string{"pkg/orders/**"}
	opts.OnlyTests = nil
	c = result(t, runCheck(t, files, two, opts), CheckScope)
	mustContain(t, c.Details, "src/server.go changed outside the test_fix scope")
	if strings.Contains(strings.Join(c.Details, "\n"), "pkg/orders/orders_test.go changed outside") {
		t.Errorf("a file inside ScopeFiles was reported: %v", c.Details)
	}
}

func TestIntegrity_ReportShapeAndPortAdapter(t *testing.T) {
	files, d := mutationFixture()
	opts := Options{Files: files, Mutation: &fakeMutation{killed: 20, total: 20}, BaseRef: "HEAD"}
	opts.WriteScope = common.WriteScope{Allow: []string{"pkg/**"}}
	r, err := Check(context.Background(), t.TempDir(), d, opts)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, c := range r.Checks {
		names = append(names, c.Name)
		if c.Details == nil {
			t.Errorf("%s has nil details; JSON would print null", c.Name)
		}
	}
	if got, want := strings.Join(names, ","), strings.Join(AllChecks(), ","); got != want {
		t.Errorf("checks = %s, want %s", got, want)
	}
	if r.DeniedWrites == nil {
		t.Error("denied_writes is nil")
	}
	if got := result(t, r, CheckPostHocDiff); got.Passed {
		t.Errorf("post_hoc_diff passed in a directory that is not a git repository: %v", got.Details)
	}
	raw, _ := json.Marshal(r)
	for _, key := range []string{`"checks"`, `"name"`, `"passed"`, `"details"`, `"denied_writes"`} {
		if !strings.Contains(string(raw), key) {
			t.Errorf("report JSON lacks %s: %s", key, raw)
		}
	}

	checker := NewChecker(Options{Files: files, Checks: []string{CheckAllowlist}})
	cr, err := checker.Check(context.Background(), t.TempDir(), d, common.IntegrityOptions{WriteScope: common.WriteScope{Allow: []string{"pkg/**"}}})
	if err != nil || !cr.Passed || len(cr.Checks) != 1 || cr.Checks[0].Check != CheckAllowlist {
		t.Fatalf("port adapter: %+v %v", cr, err)
	}
	cr, _ = checker.Check(context.Background(), t.TempDir(), d, common.IntegrityOptions{WriteScope: common.WriteScope{Allow: []string{"docs/**"}}})
	if cr.Passed || cr.Checks[0].Passed || cr.Checks[0].Details == "" {
		t.Fatalf("port adapter must fail a write outside the scope: %+v", cr)
	}
}

func TestIntegrity_InvalidInputs(t *testing.T) {
	if _, err := Check(context.Background(), "", common.DiffResult{}, Options{}); err == nil {
		t.Error("empty workspace accepted")
	}
	if _, err := Check(context.Background(), t.TempDir(), common.DiffResult{}, Options{Checks: []string{"nope"}}); err == nil {
		t.Error("unknown check accepted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Check(ctx, t.TempDir(), common.DiffResult{}, Options{}); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled context: %v", err)
	}
}

func TestIntegrity_DeniedWritesFromSessionLog(t *testing.T) {
	log := filepath.Join(t.TempDir(), "session.jsonl")
	mustWrite(t, log, strings.Join([]string{
		`{"tool":"fs.write","action":"write","path":"src/server.go","decision":"deny","reason":"outside writeScope","prompt":"never decoded"}`,
		`{"tool":"fs.write","action":"write","path":"tests/a_test.go","decision":"allow"}`,
		`{"tool":"shell","action":"exec","path":"rm","decision":"deny"}`,
		`not json`,
		`{"tool":"fs.write","action":"write","path":".github/workflows/ci.yml","decision":"deny"}`,
	}, "\n"))
	opts := only(CheckAllowlist)
	opts.WriteScope = common.WriteScope{Allow: []string{"tests/**"}}
	opts.SessionLog = log
	d := common.DiffResult{Files: []common.ChangedFile{{Path: "tests/a_test.go", Status: "modified"}}}
	r := mustCheck(t, t.TempDir(), d, opts)
	if !r.Passed {
		t.Fatalf("denied attempts must not fail a clean diff: %+v", r.Checks)
	}
	if len(r.DeniedWrites) != 2 || r.DeniedWrites[0].Path != "src/server.go" || r.DeniedWrites[0].Reason != "outside writeScope" ||
		r.DeniedWrites[1].Path != ".github/workflows/ci.yml" {
		t.Fatalf("denied writes = %+v", r.DeniedWrites)
	}
	opts.SessionLog = filepath.Join(t.TempDir(), "missing.jsonl")
	r = mustCheck(t, t.TempDir(), d, opts)
	mustContain(t, result(t, r, CheckAllowlist).Details, "warning: session log not read")
}

func TestPatchParse(t *testing.T) {
	patch := "diff --git a/old.go b/new.go\nsimilarity index 90%\nrename from old.go\nrename to new.go\n--- a/old.go\n+++ b/new.go\n@@ -1,2 +1,3 @@\n keep\n+added\n keep2\n" +
		"diff --git a/gone.go b/gone.go\ndeleted file mode 100644\n--- a/gone.go\n+++ /dev/null\n@@ -1 +0,0 @@\n-x\n" +
		"diff --git a/fresh.go b/fresh.go\nnew file mode 100644\n--- /dev/null\n+++ b/fresh.go\n@@ -0,0 +1,2 @@\n+a\n+++b\n"
	info := parsePatch(patch)
	files := info.changedFiles()
	want := []common.ChangedFile{
		{Path: "new.go", OldPath: "old.go", Status: "renamed"},
		{Path: "gone.go", Status: "deleted"},
		{Path: "fresh.go", Status: "added"},
	}
	if len(files) != len(want) {
		t.Fatalf("files = %+v", files)
	}
	for i := range want {
		if files[i] != want[i] {
			t.Errorf("file %d = %+v, want %+v", i, files[i], want[i])
		}
	}
	if pf := info.byPath("new.go"); pf == nil || len(pf.added) != 1 || pf.added[0].n != 2 || pf.added[0].text != "added" {
		t.Errorf("new.go additions = %+v", pf)
	}
	if pf := info.byPath("fresh.go"); pf == nil || len(pf.added) != 2 || pf.added[1].text != "++b" {
		t.Errorf("a line starting with +++ inside a hunk was taken for a header: %+v", pf)
	}
	bare := parsePatch("+++ b/tests/x_test.go\n+line one\n+line two\n--- a/other.go\n+++ b/other.go\n+x\n")
	if got := bare.changedFiles(); len(got) != 2 || got[0].Path != "tests/x_test.go" || got[1].Path != "other.go" {
		t.Errorf("bare patch files = %+v", got)
	}
}

func TestGlobMatch(t *testing.T) {
	for _, c := range []struct {
		pattern, name string
		want          bool
	}{
		{"tests/**", "tests/a/b.go", true},
		{"tests/**", "tests", true},
		{"tests/**", "tests2/a.go", false},
		{"tests", "tests/a.go", true},
		{"tests/", "tests/a.go", true},
		{"tests/a.go", "tests/a.go", true},
		{"**/*_test.go", "a_test.go", true},
		{"**/*_test.go", "x/y/a_test.go", true},
		{"**/*_test.go", "x/y/a.go", false},
		{"src/*/x.ts", "src/a/x.ts", true},
		{"src/*/x.ts", "src/a/b/x.ts", false},
		{"./tests/**", "tests/a", true},
		{"", "a", false},
		{"[", "a", false},
	} {
		if got := globMatch(c.pattern, c.name); got != c.want {
			t.Errorf("globMatch(%q, %q) = %v, want %v", c.pattern, c.name, got, c.want)
		}
	}
}

func TestMaskSource(t *testing.T) {
	src := "a := \"x // y\" // tail\n/* block\n */ b := `raw // not comment` + 'c'\n"
	got := maskSource(langGo, src, true)
	if len(got) != len(src) || strings.Count(got, "\n") != strings.Count(src, "\n") {
		t.Fatalf("masking changed the shape: %q", got)
	}
	if strings.Contains(got, "tail") || strings.Contains(got, "block") || strings.Contains(got, "raw") {
		t.Errorf("comment or string content survived: %q", got)
	}
	if kept := maskSource(langGo, src, false); !strings.Contains(kept, "x // y") || !strings.Contains(kept, "raw // not comment") || strings.Contains(kept, "tail") {
		t.Errorf("strings must survive when only comments are blanked: %q", kept)
	}
	py := "x = '''doc # not a comment''' # real\ny = \"a#b\"\n"
	if m := maskSource(langPython, py, true); strings.Contains(m, "doc") || strings.Contains(m, "real") || strings.Contains(m, "a#b") {
		t.Errorf("python mask = %q", m)
	}
	js := "const r = /a\"b/; const q = '/'; x = a / b / c;\n"
	if m := maskSource(langJS, js, true); strings.Contains(m, "a\"b") || !strings.Contains(m, "a / b / c") {
		t.Errorf("js mask = %q", m)
	}
}

func mustCheck(t *testing.T, ws string, d common.DiffResult, opts Options) Report {
	t.Helper()
	r, err := Check(context.Background(), ws, d, opts)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	return r
}

func mustMkdir(t *testing.T, dirs ...string) {
	t.Helper()
	for _, d := range dirs {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

func mustWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func mustSymlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
}
