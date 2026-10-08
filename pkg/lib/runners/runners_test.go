package runners_test

import (
	"reflect"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/runners"
)

func TestRunners_Split(t *testing.T) {
	cases := map[string][]string{
		`go test ./... -run 'Redis|Kafka' -json`: {"go", "test", "./...", "-run", "Redis|Kafka", "-json"},
		`sh -c "echo \"hi there\" > out"`:        {"sh", "-c", `echo "hi there" > out`},
		`  a   b  `:                              {"a", "b"},
		`a '' b`:                                 {"a", "", "b"},
	}
	for in, want := range cases {
		got, err := runners.Split(in)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("Split(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := runners.Split(`echo "open`); err == nil {
		t.Error("an open quote must be an error")
	}
}

func TestRunners_ParseJUnit(t *testing.T) {
	doc := `<?xml version="1.0"?>
<testsuites>
 <testsuite name="a">
  <testcase classname="pkg.A" name="TestOne" time="0.250"/>
  <testcase classname="pkg.A" name="TestTwo" time="1"><failure message="boom">stack</failure></testcase>
  <testcase classname="pkg.A" name="TestThree"><error message="crashed"/></testcase>
  <testcase classname="pkg.A" name="TestFour"><skipped/></testcase>
  <testcase classname="pkg.A" name="TestFive"><properties><property name="ac" value="AC-5"/></properties></testcase>
 </testsuite>
</testsuites>`
	got, err := runners.ParseJUnit([]byte(doc))
	if err != nil || len(got) != 5 {
		t.Fatalf("got %d cases, err %v", len(got), err)
	}
	want := []common.TestStatus{common.TestStatusPass, common.TestStatusFail, common.TestStatusError, common.TestStatusSkipped, common.TestStatusPass}
	for i, w := range want {
		if got[i].Status != w {
			t.Errorf("case %d status = %s, want %s", i, got[i].Status, w)
		}
	}
	if got[0].DurationMs != 250 || got[1].Message != "boom" || got[4].Properties["ac"] != "AC-5" || got[1].ID() != "pkg.A.TestTwo" {
		t.Errorf("parsed = %+v", got)
	}
	if _, err := runners.ParseJUnit([]byte("")); err == nil {
		t.Error("an empty document must be an error")
	}
	round, err := runners.MarshalJUnit(got)
	if err != nil {
		t.Fatal(err)
	}
	again, err := runners.ParseJUnit(round)
	if err != nil || len(again) != 5 || again[1].Status != common.TestStatusFail || again[2].Status != common.TestStatusError {
		t.Fatalf("round trip = %+v, %v", again, err)
	}
}

func TestRunners_GoTestJSON(t *testing.T) {
	stream := strings.Join([]string{
		`{"Action":"run","Package":"x/p","Test":"TestA"}`,
		`{"Action":"output","Package":"x/p","Test":"TestA","Output":"=== RUN   TestA\n"}`,
		`{"Action":"pass","Package":"x/p","Test":"TestA","Elapsed":0.5}`,
		`{"Action":"run","Package":"x/p","Test":"TestB"}`,
		`{"Action":"output","Package":"x/p","Test":"TestB","Output":"    b_test.go:9: got 1, want 2\n"}`,
		`{"Action":"output","Package":"x/p","Test":"TestB","Output":"--- FAIL: TestB (0.00s)\n"}`,
		`{"Action":"fail","Package":"x/p","Test":"TestB","Elapsed":0.1}`,
		`{"Action":"fail","Package":"x/p","Elapsed":0.1}`,
		`# x/q [build failed]`,
		`x/q/q.go:3:1: undefined: nope`,
		`{"Action":"output","Package":"x/q","Output":"FAIL\tx/q [build failed]\n"}`,
		`{"Action":"fail","Package":"x/q","Elapsed":0}`,
		`{"Action":"run","Package":"x/r","Test":"TestS"}`,
		`{"Action":"skip","Package":"x/r","Test":"TestS","Elapsed":0}`,
	}, "\n")
	got := runners.GoTestJSON([]byte(stream))
	byName := map[string]runners.TestCase{}
	for _, c := range got {
		byName[c.Class+"."+c.Name] = c
	}
	if len(got) != 4 {
		t.Fatalf("got %d cases: %+v", len(got), got)
	}
	if byName["x/p.TestA"].Status != common.TestStatusPass || byName["x/p.TestA"].DurationMs != 500 {
		t.Errorf("TestA = %+v", byName["x/p.TestA"])
	}
	if b := byName["x/p.TestB"]; b.Status != common.TestStatusFail || !strings.Contains(b.Message, "got 1, want 2") || strings.Contains(b.Message, "--- FAIL") {
		t.Errorf("TestB = %+v", b)
	}
	if q := byName["x/q."+runners.BuildFailedName]; q.Status != common.TestStatusError || !strings.Contains(q.Message, "undefined: nope") {
		t.Errorf("a package that failed to build must be reported as an error with the compiler output: %+v", q)
	}
	if byName["x/r.TestS"].Status != common.TestStatusSkipped {
		t.Errorf("TestS = %+v", byName["x/r.TestS"])
	}
	if len(runners.GoTestJSON([]byte("not json at all"))) != 0 {
		t.Error("text without events has no tests")
	}
}

const goProfile = `mode: set
example.com/svc/service.go:10.2,11.10 2 1
example.com/svc/service.go:12.2,12.30 1 0
example.com/svc/other.go:3.1,4.2 1 1
`

const lcovDoc = `TN:
SF:src/a.ts
DA:1,1
DA:2,0
DA:3,4
end_of_record
`

const coberturaDoc = `<?xml version="1.0"?>
<coverage><packages><package><classes>
<class filename="app/a.py"><lines><line number="1" hits="1"/><line number="2" hits="0"/></lines></class>
</classes></package></packages></coverage>`

func TestRunners_ParseCoverageFormats(t *testing.T) {
	g, err := runners.ParseCoverage([]byte(goProfile))
	if err != nil || !g["example.com/svc/service.go"][10] || g["example.com/svc/service.go"][12] {
		t.Fatalf("go profile = %v, %v", g, err)
	}
	l, err := runners.ParseCoverage([]byte(lcovDoc))
	if err != nil || !l["src/a.ts"][1] || l["src/a.ts"][2] || !l["src/a.ts"][3] {
		t.Fatalf("lcov = %v, %v", l, err)
	}
	c, err := runners.ParseCoverage([]byte(coberturaDoc))
	if err != nil || !c["app/a.py"][1] || c["app/a.py"][2] {
		t.Fatalf("cobertura = %v, %v", c, err)
	}
	if _, err := runners.ParseCoverage([]byte("garbage")); err == nil {
		t.Error("an unknown format must be an error")
	}
}

const patch = "diff --git a/service.go b/service.go\n--- a/service.go\n+++ b/service.go\n" +
	"@@ -8,3 +8,6 @@ func f() {\n context\n-old\n+new line one\n+new line two\n keep\n+added at end\n+more\n" +
	"diff --git a/docs/readme.md b/docs/readme.md\n--- a/docs/readme.md\n+++ b/docs/readme.md\n@@ -1 +1,2 @@\n title\n+doc line\n" +
	"diff --git a/gone.go b/gone.go\n--- a/gone.go\n+++ /dev/null\n@@ -1,2 +0,0 @@\n-a\n-b\n"

func TestRunners_ChangedLinesAndCoverage(t *testing.T) {
	ch := runners.ParseChangedLines(patch)
	if !reflect.DeepEqual(ch["service.go"], []int{9, 10, 12, 13}) {
		t.Fatalf("service.go changed lines = %v", ch["service.go"])
	}
	if !reflect.DeepEqual(ch["docs/readme.md"], []int{2}) || len(ch["gone.go"]) != 0 {
		t.Fatalf("changed = %v", ch)
	}
	cov, err := runners.ParseCoverage([]byte(goProfile))
	if err != nil {
		t.Fatal(err)
	}
	cc := runners.CoverageOfChanged(ch, cov)
	// Changed and instrumented: 10 (covered) and 12 (not). 9 and 13 are not code.
	if cc.Total != 2 || cc.Covered != 1 || cc.Pct() != 50 || !cc.Measured() {
		t.Fatalf("coverage of changed lines = %+v", cc)
	}
	docsOnly := runners.CoverageOfChanged(runners.ChangedLines{"docs/readme.md": {2}}, cov)
	if docsOnly.Measured() {
		t.Error("a diff with no instrumented line measures nothing")
	}
}

func TestRunners_EvidenceMatch(t *testing.T) {
	yes := [][2]string{
		{"junit", ".qa/out/junit.xml"}, {"junit", "target/surefire-reports/TEST-a.B.xml"},
		{"coverage", ".qa/out/coverage.out"}, {"coverage", ".qa/out/coverage/lcov.info"},
		{"observations", ".qa/out/observations.json"}, {"video", ".qa/out/pw/a/video.webm"},
		{"har", ".qa/out/net.har"}, {"chapters", ".qa/out/steps.vtt"}, {"logs", ".qa/out/stdout.log"},
		{"datasets", ".qa/out/datasets-manifest.json"}, {"report", ".qa/out/k6-summary.json"},
	}
	for _, c := range yes {
		runner := "custom"
		if c[0] == "report" {
			runner = "k6"
		}
		if !runners.Match(runner, c[0], c[1]) {
			t.Errorf("%s should be %s evidence", c[1], c[0])
		}
	}
	no := [][2]string{{"junit", ".qa/out/coverage.out"}, {"observations", ".qa/out/observation-notes.txt"}, {"junit", ".qa/out/junit.json"}, {"video", ".qa/out/a.png"}}
	for _, c := range no {
		if runners.Match("custom", c[0], c[1]) {
			t.Errorf("%s must not be %s evidence", c[1], c[0])
		}
	}
}

func TestRunners_Reports(t *testing.T) {
	n, err := runners.ZapHighCount([]byte(`{"site":[{"alerts":[{"riskcode":"3"},{"riskcode":"2"},{"riskcode":"3"}]}]}`))
	if err != nil || n != 2 {
		t.Errorf("zap high = %d, %v", n, err)
	}
	m, err := runners.AxeSeriousCount([]byte(`[{"violations":[{"impact":"serious"},{"impact":"minor"}]},{"violations":[{"impact":"critical"}]}]`))
	if err != nil || m != 2 {
		t.Errorf("axe serious = %d, %v", m, err)
	}
	if _, err := runners.ZapHighCount([]byte("nope")); err == nil {
		t.Error("a broken report must be an error")
	}
}
