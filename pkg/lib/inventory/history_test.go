package inventory_test

import (
	"bytes"
	"context"
	"fmt"
	"math"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/inventory"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
)

const (
	flakyTest  = "TestService_OrderIsStored"
	stableTest = "TestService_TotalIncludesTax"
	failTest   = "TestHTTP_AC4_Healthz"
)

// junitRun writes the junit of one run: flakyTest fails and then passes on retry
// when flaky is set, failTest always fails, stableTest always passes.
func junitRun(flaky bool) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0"?><testsuites><testsuite name="example.com/go-service">`)
	if flaky {
		fmt.Fprintf(&b, `<testcase classname="example.com/go-service" name=%q time="0.100"><failure message="boom"/></testcase>`, flakyTest)
		fmt.Fprintf(&b, `<testcase classname="example.com/go-service" name=%q time="0.020"/>`, flakyTest)
	} else {
		fmt.Fprintf(&b, `<testcase classname="example.com/go-service" name=%q time="0.020"/>`, flakyTest)
	}
	fmt.Fprintf(&b, `<testcase classname="example.com/go-service" name=%q time="0.5"/>`, stableTest)
	fmt.Fprintf(&b, `<testcase classname="example.com/go-service" name=%q time="0.1"><failure/></testcase>`, failTest)
	b.WriteString(`</testsuite></testsuites>`)
	return b.String()
}

// lister ignores the requested number of runs, so the window is the builder's own.
type lister struct{ refs []inventory.ArtifactRef }

func (l lister) JUnitArtifacts(context.Context, string, int) ([]inventory.ArtifactRef, error) {
	return l.refs, nil
}

func historyOf(t testing.TB, docs []string) inventory.History {
	t.Helper()
	store := fakes.NewObjectStore()
	var refs []inventory.ArtifactRef
	for i, d := range docs {
		key := fmt.Sprintf("qa/t/p/run-%02d/junit.xml", i)
		if _, err := store.Put(context.Background(), key, bytes.NewReader([]byte(d)), int64(len(d)), "application/xml"); err != nil {
			t.Fatal(err)
		}
		refs = append(refs, inventory.ArtifactRef{RunID: fmt.Sprintf("run-%02d", i), ObjectKey: key})
	}
	refs = append(refs, inventory.ArtifactRef{RunID: "run-gone", ObjectKey: "qa/t/p/run-gone/junit.xml"})
	return inventory.ArtifactHistory{Lister: lister{refs}, Store: store}
}

func TestInventory_AC4_FlakeScoreIsTheFractionOfRunsThatFailedThenPassed(t *testing.T) {
	var docs []string
	for i := 0; i < 20; i++ {
		docs = append(docs, junitRun(i%3 == 0 && i < 18))
	}
	// Runs 0, 3, 6, 9, 12 and 15 are flaky: 6 of 20.
	src := load(t, mono, "go-service")
	r := newRig(t, inventory.Config{
		Source:         src,
		History:        historyOf(t, docs),
		FlakeScoreRisk: func(context.Context, string) (float64, error) { return 0.2, nil },
	})
	res, err := r.b.Build(context.Background(), project, "c1", nil)
	if err != nil {
		t.Fatal(err)
	}

	x := byName(t, res.Index, "service_test.go", flakyTest)
	if math.Abs(x.FlakeScore-0.3) > 1e-9 {
		t.Errorf("X.flakeScore = %v, want 0.3 (6 of 20 runs)", x.FlakeScore)
	}
	if !x.FlakeRisk || !contains(res.Index.Flaky, x.ID) {
		t.Errorf("X is not flagged above flakeScoreRisk %v: risk %v flaky %v", res.Index.FlakeScoreRisk, x.FlakeRisk, res.Index.Flaky)
	}
	if len(res.Index.Flaky) != 1 {
		t.Errorf("flagged = %v, want only X", res.Index.Flaky)
	}
	if s := byName(t, res.Index, "service_test.go", stableTest); s.FlakeScore != 0 || s.FlakeRisk {
		t.Errorf("stable test flake %v risk %v, want 0", s.FlakeScore, s.FlakeRisk)
	}
	if f := byName(t, res.Index, "service_test.go", failTest); f.FlakeScore != 0 || f.LastResults[0].Status != inventory.StatusFail {
		t.Errorf("always failing test flake %v last %v: a test that never passes is not flaky", f.FlakeScore, f.LastResults)
	}

	st := byName(t, res.Index, "service_test.go", stableTest)
	if st.DurationP50Ms != 500 {
		t.Errorf("durationP50 = %d ms, want 500", st.DurationP50Ms)
	}
	if len(x.LastResults) != inventory.LastResultsKept || x.LastResults[0].RunID != "run-00" || x.LastResults[0].Status != inventory.StatusFlaky {
		t.Errorf("lastResults = %+v, want the 5 newest runs, newest first", x.LastResults)
	}
	if x.DurationP50Ms != 20 {
		t.Errorf("durationP50 of X = %d ms, want 20 (the passing attempt)", x.DurationP50Ms)
	}

	var row float64
	for _, fr := range r.store.Rows(project.ID) {
		if fr.Path == "service_test.go" {
			row = fr.FlakeScore
		}
	}
	if math.Abs(row-0.3) > 1e-9 {
		t.Errorf("qa_inventory_files.flake_score = %v, want the worst test of the file, 0.3", row)
	}
}

func TestInventory_AC4_OnlyTheLast20RunsCountAndThresholdMovesTheFlag(t *testing.T) {
	var docs []string
	for i := 0; i < 30; i++ {
		docs = append(docs, junitRun(i >= 20))
	}
	src := load(t, mono, "go-service")
	r := newRig(t, inventory.Config{Source: src, History: historyOf(t, docs)})
	res, err := r.b.Build(context.Background(), project, "c1", nil)
	if err != nil {
		t.Fatal(err)
	}
	if x := byName(t, res.Index, "service_test.go", flakyTest); x.FlakeScore != 0 || x.FlakeRisk {
		t.Errorf("flaky runs older than the newest 20 leaked in: score %v risk %v", x.FlakeScore, x.FlakeRisk)
	}

	src = load(t, mono, "go-service")
	r = newRig(t, inventory.Config{Source: src, History: historyOf(t, []string{junitRun(true), junitRun(false)}), FlakeScoreRisk: func(context.Context, string) (float64, error) { return 0.5, nil }})
	res, err = r.b.Build(context.Background(), project, "c1", nil)
	if err != nil {
		t.Fatal(err)
	}
	x := byName(t, res.Index, "service_test.go", flakyTest)
	if x.FlakeScore != 0.5 || x.FlakeRisk {
		t.Errorf("1 of 2 runs flaky at threshold 0.5: score %v risk %v, want 0.5 and not above the threshold", x.FlakeScore, x.FlakeRisk)
	}
}

func TestInventory_AC4_JUnitRetryShapes(t *testing.T) {
	surefire := `<testsuite name="s"><testcase classname="com.acme.OrderTest" name="storesOrder" time="1"><flakyFailure message="x"/></testcase></testsuite>`
	vitest := `<testsuites><testsuite name="src/app.test.jsx"><testcase classname="src/app.test.jsx" name="web-app routes &gt; settings renders the retry field" time="0.5"/></testsuite></testsuites>`
	skipped := `<testsuite><testcase classname="com.acme.OrderTest" name="totalIncludesTax"><skipped/></testcase></testsuite>`
	src := load(t, mono, "")
	r := newRig(t, inventory.Config{Source: src, History: historyOf(t, []string{surefire, vitest, skipped})})
	res, err := r.b.Build(context.Background(), project, "c1", nil)
	if err != nil {
		t.Fatal(err)
	}
	if x := byName(t, res.Index, "java-service/src/test/java/com/acme/OrderTest.java", "storesOrder"); x.FlakeScore != 1 || x.LastResults[0].Status != inventory.StatusFlaky {
		t.Errorf("flakyFailure child: score %v results %v, want flaky in the 1 run it appears", x.FlakeScore, x.LastResults)
	}
	if x := byName(t, res.Index, "java-service/src/test/java/com/acme/OrderTest.java", "totalIncludesTax"); x.DurationP50Ms != 0 || x.LastResults[0].Status != inventory.StatusSkipped {
		t.Errorf("skipped test: p50 %d results %v", x.DurationP50Ms, x.LastResults)
	}
	e := byName(t, res.Index, "web-app/src/app.test.jsx", "web-app routes > settings renders the retry field")
	if e.DurationP50Ms != 500 {
		t.Errorf("vitest name with describe prefix not matched: p50 %d", e.DurationP50Ms)
	}
}

func TestInventory_AC4_BrokenJUnitFailsTheBuild(t *testing.T) {
	src := load(t, mono, "go-service")
	r := newRig(t, inventory.Config{Source: src, History: historyOf(t, []string{"<testsuite><testcase name="})})
	if _, err := r.b.Build(context.Background(), project, "c1", nil); err == nil {
		t.Fatal("a build over an unreadable junit history succeeded: flake scores would be silently wrong")
	}
}
