package observe_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/observe"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
)

func logAdapter(fn func(call int, req observe.Request) (observe.Result, error)) *scripted {
	return &scripted{source: observe.SourceLoki, fn: fn}
}

func TestObserve_AC5_pollingRetriesUntilTheSignalArrives(t *testing.T) {
	e := newEnv(t)
	ad := logAdapter(func(call int, _ observe.Request) (observe.Result, error) {
		if call < 4 {
			return observe.Result{}, nil
		}
		return observe.Result{Lines: []observe.LogLine{line("done req_id=" + testRun.ID)}}, nil
	})
	v := e.verifier(observe.Options{PollInterval: 2 * time.Second}, ad)
	o := e.verifyOne(v, observe.Assertion{Kind: observe.KindLog, Source: observe.SourceLoki, Query: "x", Expect: present()})
	if !o.Matched || o.Attempts != 4 || ad.calls() != 4 {
		t.Fatalf("matched=%v attempts=%d calls=%d", o.Matched, o.Attempts, ad.calls())
	}
	if got := e.clk.Sleeps(); len(got) != 3 || got[0] != 2*time.Second {
		t.Fatalf("sleeps = %v, want three waits of 2s", got)
	}
	if o.DurationMs != 6000 {
		t.Fatalf("duration = %d ms, want 6000 on the fake clock", o.DurationMs)
	}
}

func TestObserve_AC5_pollingStopsAtTheThirtySecondWindow(t *testing.T) {
	e := newEnv(t)
	ad := logAdapter(func(int, observe.Request) (observe.Result, error) { return observe.Result{}, nil })
	v := e.verifier(observe.Options{}, ad)
	o := e.verifyOne(v, observe.Assertion{Kind: observe.KindLog, Source: observe.SourceLoki, Query: "x", Expect: present()})
	if o.Matched || o.Hint != observe.HintMissing {
		t.Fatalf("matched=%v hint=%q", o.Matched, o.Hint)
	}
	if o.Attempts != 30 {
		t.Fatalf("attempts = %d, want 30 polls of 1 s inside the default 30 s", o.Attempts)
	}
	if o.ExcerptKey != "" {
		t.Fatalf("nothing was observed, so there is no excerpt")
	}
	tr := observe.TestResult(o)
	if tr.Status != common.TestStatusFail || !strings.HasPrefix(tr.Attempts[0].Error, "observation_missing") || tr.Attempts[0].N != 30 {
		t.Fatalf("a missing observation must fail with the hint: %+v", tr)
	}
	if c, _ := observe.ClassificationFor(o); c != common.ClassProduct {
		t.Fatalf("classification = %q", c)
	}
}

func TestObserve_AC5_pollingCanBeTurnedOffAndAbsentIsEvaluatedOnce(t *testing.T) {
	e := newEnv(t)
	ad := logAdapter(func(int, observe.Request) (observe.Result, error) {
		return observe.Result{Lines: []observe.LogLine{line("boom req_id=" + testRun.ID)}}, nil
	})
	absent := e.verifyOne(e.verifier(observe.Options{}, ad), observe.Assertion{
		Kind: observe.KindLog, Source: observe.SourceLoki, Query: "boom", Expect: observe.Expect{Absent: true},
	})
	if absent.Matched || absent.Hint != observe.HintUnexpected || absent.Attempts != 1 {
		t.Fatalf("absent: %+v", absent)
	}
	if !strings.Contains(e.excerpt(absent), "boom") {
		t.Fatalf("the unexpected line must be in the evidence")
	}
	off := e.verifyOne(e.verifier(observe.Options{PollTimeout: -1}, logAdapter(func(int, observe.Request) (observe.Result, error) {
		return observe.Result{}, nil
	})), observe.Assertion{Kind: observe.KindLog, Source: observe.SourceLoki, Query: "x", Expect: present()})
	if off.Attempts != 1 {
		t.Fatalf("attempts with polling off = %d", off.Attempts)
	}
	none := e.verifyOne(e.verifier(observe.Options{}, logAdapter(func(int, observe.Request) (observe.Result, error) {
		return observe.Result{}, nil
	})), observe.Assertion{Kind: observe.KindLog, Source: observe.SourceLoki, Query: "x", Expect: observe.Expect{Absent: true}})
	if !none.Matched {
		t.Fatalf("absent with nothing found must match: %+v", none)
	}
}

func TestObserve_AC5_windowMarksBoundTheRequestAndTheLines(t *testing.T) {
	e := newEnv(t)
	var req observe.Request
	ad := logAdapter(func(_ int, r observe.Request) (observe.Result, error) {
		req = r
		return observe.Result{Lines: []observe.LogLine{
			{Time: at(5), Text: "early req_id=" + testRun.ID},
			{Time: at(15), Text: "inside req_id=" + testRun.ID},
			{Time: at(25), Text: "late req_id=" + testRun.ID},
		}}, nil
	})
	v := e.verifier(observe.Options{}, ad)
	e.clk.Advance(10 * time.Second)
	v.Mark("start")
	e.clk.Advance(10 * time.Second)
	v.Mark("end")
	o := e.verifyOne(v, observe.Assertion{
		Kind: observe.KindLog, Source: observe.SourceLoki, Query: "x", Window: observe.Window{FromMark: "start", ToMark: "end"},
		Expect: observe.Expect{Count: &observe.CountExpect{Op: "==", N: 1}},
	})
	if !o.Matched || !req.From.Equal(at(10)) || !req.To.Equal(at(20)) {
		t.Fatalf("matched=%v request window %v..%v", o.Matched, req.From, req.To)
	}
	if got := e.excerpt(o); !strings.Contains(got, "inside") || strings.Contains(got, "early") || strings.Contains(got, "late") {
		t.Fatalf("excerpt = %q", got)
	}

	open := e.verifyOne(v, observe.Assertion{Kind: observe.KindLog, Source: observe.SourceLoki, Query: "x", Window: observe.Window{FromMark: "start"}, Expect: present()})
	if !open.Matched || !req.To.Equal(at(20)) {
		t.Fatalf("an open window ends now (%v): %+v", req.To, open)
	}
	lit := e.verifyOne(v, observe.Assertion{Kind: observe.KindLog, Source: observe.SourceLoki, Query: "x", Window: observe.Window{FromMark: at(14).Format(time.RFC3339Nano), ToMark: at(16).Format(time.RFC3339)}, Expect: observe.Expect{Count: &observe.CountExpect{Op: "==", N: 1}}})
	if !lit.Matched {
		t.Fatalf("RFC 3339 marks: %+v", lit)
	}
	for _, w := range []observe.Window{{FromMark: "never-recorded"}, {FromMark: "end", ToMark: "start"}} {
		bad := e.verifyOne(v, observe.Assertion{Kind: observe.KindLog, Source: observe.SourceLoki, Query: "x", Window: w, Expect: present()})
		if bad.Hint != observe.HintInvalid {
			t.Fatalf("window %+v: hint %q", w, bad.Hint)
		}
	}
}

func TestObserve_AC5_markerCorrelationAndOverrides(t *testing.T) {
	e := newEnv(t)
	ad := logAdapter(func(int, observe.Request) (observe.Result, error) {
		return observe.Result{Lines: []observe.LogLine{line("a req_id=run-marker"), line("b req_id=case-marker"), line("c no marker")}}, nil
	})
	v := e.verifier(observe.Options{Marker: "run-marker"}, ad)
	count := func(a observe.Assertion) float64 {
		a.Kind, a.Source, a.Query, a.Expect = observe.KindLog, observe.SourceLoki, "x", observe.Expect{Count: &observe.CountExpect{Op: ">=", N: 0}}
		return e.verifyOne(v, a).Observed
	}
	if got := count(observe.Assertion{}); got != 1 {
		t.Fatalf("default marker: %v", got)
	}
	if got := count(observe.Assertion{Marker: "case-marker"}); got != 1 {
		t.Fatalf("assertion marker: %v", got)
	}
	if got := count(observe.Assertion{Uncorrelated: true}); got != 3 {
		t.Fatalf("uncorrelated: %v", got)
	}
	e2 := newEnv(t)
	byRun := e2.verifier(observe.Options{}, logAdapter(func(int, observe.Request) (observe.Result, error) {
		return observe.Result{Lines: []observe.LogLine{line("x " + observe.RunEnv + "=" + testRun.ID), line("y")}}, nil
	}))
	if o := e2.verifyOne(byRun, observe.Assertion{Kind: observe.KindLog, Source: observe.SourceLoki, Query: "x", Expect: observe.Expect{Count: &observe.CountExpect{Op: "==", N: 1}}}); !o.Matched {
		t.Fatalf("the run id is the default marker: %+v", o)
	}
	if observe.RunHeader != "X-Forge-QA-Run" {
		t.Fatalf("RunHeader = %q", observe.RunHeader)
	}
}

func TestObserve_AC5_metricExpectations(t *testing.T) {
	series := func(name string, vals ...float64) []observe.Sample {
		var s []observe.Sample
		for i, v := range vals {
			s = append(s, observe.Sample{Time: at(i), Series: name, Value: v})
		}
		return s
	}
	cases := []struct {
		name     string
		samples  []observe.Sample
		expect   observe.Expect
		matched  bool
		observed float64
		hint     observe.Hint
	}{
		{"delta with a counter reset", series("c", 8, 9, 2, 3), observe.Expect{Count: &observe.CountExpect{Op: "==", N: 4}}, true, 4, ""},
		{"delta sums series", append(series("a", 1, 2), series("b", 10, 13)...), observe.Expect{Count: &observe.CountExpect{Op: "==", N: 4}}, true, 4, ""},
		{"value is the latest sample", series("g", 5, 1, 3), observe.Expect{Value: &observe.ValueExpect{Op: "==", V: 3}}, true, 3, ""},
		{"p95 under a threshold", series("lat", 10, 20, 30, 40, 50, 60, 70, 80, 90, 100), observe.Expect{Percentile: &observe.PercentileExpect{P: 95, Op: "<", V: 100}}, true, 95.5, ""},
		{"p95 over a threshold", series("lat", 10, 20, 30, 200), observe.Expect{Percentile: &observe.PercentileExpect{P: 95, Op: "<=", V: 100}}, false, 174.5, observe.HintUnmet},
		{"p100 of one sample", series("lat", 42), observe.Expect{Percentile: &observe.PercentileExpect{P: 100, Op: "==", V: 42}}, true, 42, ""},
		{"no samples", nil, observe.Expect{Value: &observe.ValueExpect{Op: ">", V: 0}}, false, 0, observe.HintMissing},
		{"absent holds", nil, observe.Expect{Absent: true}, true, 0, ""},
		{"absent violated", series("c", 1), observe.Expect{Absent: true}, false, 1, observe.HintUnexpected},
		{"present", series("c", 1, 1), observe.Expect{Present: true}, true, 2, ""},
		{"unicode operator", series("c", 1, 3), observe.Expect{Count: &observe.CountExpect{Op: "\u2265", N: 2}}, true, 2, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			ad := &scripted{source: observe.SourcePrometheus, fn: func(int, observe.Request) (observe.Result, error) {
				return observe.Result{Samples: tc.samples}, nil
			}}
			v := e.verifier(observe.Options{}, ad)
			o := e.verifyOne(v, observe.Assertion{Kind: observe.KindMetric, Source: observe.SourcePrometheus, Query: "q", Expect: tc.expect})
			if o.Matched != tc.matched || math.Abs(o.Observed-tc.observed) > 1e-9 || o.Hint != tc.hint {
				t.Fatalf("matched=%v observed=%v hint=%q (%s), want %v %v %q", o.Matched, o.Observed, o.Hint, o.Detail, tc.matched, tc.observed, tc.hint)
			}
		})
	}
}

func TestObserve_AC5_excerptsAreCappedAndRedacted(t *testing.T) {
	e := newEnv(t)
	var lines []observe.LogLine
	for i := 0; i < 300; i++ {
		lines = append(lines, line(fmt.Sprintf("n=%d req_id=%s", i, testRun.ID)))
	}
	lines[0] = line("n=0 req_id=" + testRun.ID + " Authorization: Bearer abcdefghijklmnop.qrstuvwx.yz0123")
	v := e.verifier(observe.Options{}, logAdapter(func(int, observe.Request) (observe.Result, error) { return observe.Result{Lines: lines}, nil }))
	o := e.verifyOne(v, observe.Assertion{Kind: observe.KindLog, Source: observe.SourceLoki, Query: "x", Expect: observe.Expect{Count: &observe.CountExpect{Op: "==", N: 300}}})
	if !o.Matched {
		t.Fatalf("%+v", o)
	}
	body := e.excerpt(o)
	if got := strings.Count(body, "req_id="); got != 200 {
		t.Fatalf("excerpt has %d lines, want 200", got)
	}
	if !strings.Contains(body, "# truncated: 100 more lines") || strings.Contains(body, "abcdefghijklmnop") {
		t.Fatalf("excerpt = %.300s", body)
	}

	var samples []observe.Sample
	for i := 0; i < 150; i++ {
		samples = append(samples, observe.Sample{Time: at(i), Series: "s", Value: float64(i)})
	}
	m := e.verifier(observe.Options{}, &scripted{source: observe.SourcePrometheus, fn: func(int, observe.Request) (observe.Result, error) {
		return observe.Result{Samples: samples}, nil
	}})
	mo := e.verifyOne(m, observe.Assertion{Kind: observe.KindMetric, Source: observe.SourcePrometheus, Query: "s", Expect: present()})
	var doc struct {
		Samples   []map[string]any
		Truncated int
	}
	if err := json.Unmarshal([]byte(e.excerpt(mo)), &doc); err != nil || len(doc.Samples) != 100 || doc.Truncated != 50 {
		t.Fatalf("metric excerpt: %v samples=%d truncated=%d", err, len(doc.Samples), doc.Truncated)
	}
	if v := doc.Samples[99]["value"]; v != float64(149) {
		t.Fatalf("the excerpt must keep the newest samples, last = %v", v)
	}
}

func TestObserve_AC5_verifyKeepsOrderAndReportsEveryHint(t *testing.T) {
	e := newEnv(t)
	loki := logAdapter(func(_ int, r observe.Request) (observe.Result, error) {
		if r.Query == "boom" {
			return observe.Result{}, fmt.Errorf("%w: loki: nope", observe.ErrUnreachable)
		}
		return observe.Result{Lines: []observe.LogLine{line("ok req_id=" + testRun.ID)}}, nil
	})
	v := e.verifier(observe.Options{PollTimeout: -1}, loki)
	obs, err := v.Verify(e.ctx, []observe.Assertion{
		{Kind: observe.KindLog, Source: observe.SourceLoki, Query: "ok", Expect: present(), ACID: "AC-1", CaseID: "c1"},
		{Kind: observe.KindLog, Source: observe.SourceLoki, Query: "boom", Expect: present(), ACID: "AC-2"},
		{Kind: observe.KindLog, Source: observe.SourceDatadog, Query: "x", Expect: present()},
		{Kind: observe.KindMetric, Source: observe.SourceLoki, Query: "x", Expect: present()},
		{Kind: observe.KindLog, Source: observe.SourceLoki, Query: "ok", Expect: observe.Expect{Fields: map[string]observe.FieldMatch{"absent_key": {Present: true}}}},
		{Kind: observe.KindLog, Source: observe.SourceLoki, Query: "ok", Expect: observe.Expect{Fields: map[string]observe.FieldMatch{"req_id": {Regex: "^[0-9A-Z]+$"}}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	wantHints := []observe.Hint{"", observe.HintUnreachable, observe.HintUnconfigured, observe.HintInvalid, observe.HintUnmet, ""}
	for i, h := range wantHints {
		if obs[i].Hint != h || obs[i].Matched != (h == "") {
			t.Fatalf("observation %d: matched=%v hint=%q (%s), want hint %q", i, obs[i].Matched, obs[i].Hint, obs[i].Detail, h)
		}
	}
	if obs[0].ACID != "AC-1" || obs[0].CaseID != "c1" || obs[1].ACID != "AC-2" || obs[0].RunID != testRun.ID {
		t.Fatalf("identity fields: %+v %+v", obs[0], obs[1])
	}
	ids := map[string]bool{}
	for _, o := range obs {
		ids[o.ID] = true
	}
	if len(ids) != len(obs) || len(e.store.Rows()) != len(obs) {
		t.Fatalf("every observation needs its own id and row: %d ids, %d rows", len(ids), len(e.store.Rows()))
	}
	results := observe.TestResults(obs)
	wantStatus := []common.TestStatus{common.TestStatusPass, common.TestStatusError, common.TestStatusError, common.TestStatusFail, common.TestStatusFail, common.TestStatusPass}
	for i, s := range wantStatus {
		if results[i].Status != s {
			t.Fatalf("result %d status %q, want %q", i, results[i].Status, s)
		}
	}
	if !strings.HasPrefix(results[1].Name, "AC-2 observe log loki") {
		t.Fatalf("name = %q", results[1].Name)
	}
}

func TestObserve_AC5_verifyNeedsARunAndFailuresOfStoresAreReported(t *testing.T) {
	e := newEnv(t)
	v := e.verifier(observe.Options{}, logAdapter(func(int, observe.Request) (observe.Result, error) { return observe.Result{}, nil }))
	if _, err := v.Verify(context.Background(), nil); !errors.Is(err, ports.ErrInvalid) {
		t.Fatalf("no run: %v", err)
	}
	if obs, err := v.Verify(e.ctx, nil); err != nil || len(obs) != 0 {
		t.Fatalf("empty: %v %v", obs, err)
	}

	ev := fakes.NewEvidence()
	ev.FailWith("Save", errors.New("object store down"))
	failing := e.verifier(observe.Options{Evidence: ev, Store: failingStore{}}, logAdapter(func(int, observe.Request) (observe.Result, error) {
		return observe.Result{Lines: []observe.LogLine{line("hi req_id=" + testRun.ID)}}, nil
	}))
	obs, err := failing.Verify(e.ctx, []observe.Assertion{{Kind: observe.KindLog, Source: observe.SourceLoki, Query: "hi", Expect: present()}})
	if err == nil || !strings.Contains(err.Error(), "object store down") || !strings.Contains(err.Error(), "db down") {
		t.Fatalf("err = %v", err)
	}
	if len(obs) != 1 || !obs[0].Matched || obs[0].ExcerptKey != "" || !strings.Contains(obs[0].Detail, "excerpt not stored") {
		t.Fatalf("the observation survives a storage failure: %+v", obs)
	}

	ctx, cancel := context.WithCancel(e.ctx)
	cancel()
	if _, err := v.Verify(ctx, []observe.Assertion{{Kind: observe.KindLog, Source: observe.SourceLoki, Query: "x", Expect: present()}}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled: %v", err)
	}
	if _, err := observe.New(observe.Options{Adapters: []observe.ObservationAdapter{&scripted{source: observe.SourceLoki}, &scripted{source: observe.SourceLoki}}}); err == nil {
		t.Fatalf("two adapters for one source must fail")
	}
	if _, err := observe.New(observe.Options{Adapters: []observe.ObservationAdapter{nil}}); err == nil {
		t.Fatalf("a nil adapter must fail")
	}
}

type failingStore struct{}

func (failingStore) Save(context.Context, common.Observation) error { return errors.New("db down") }

func TestObserve_AC5_concurrentAssertionsAreIndependent(t *testing.T) {
	e := newEnv(t)
	var n atomic.Int32
	ad := logAdapter(func(_ int, r observe.Request) (observe.Result, error) {
		n.Add(1)
		return observe.Result{Lines: []observe.LogLine{line(r.Query + " req_id=" + testRun.ID)}}, nil
	})
	v := e.verifier(observe.Options{Concurrency: 8}, ad)
	var in []observe.Assertion
	for i := 0; i < 40; i++ {
		in = append(in, observe.Assertion{Kind: observe.KindLog, Source: observe.SourceLoki, Query: fmt.Sprintf("q%d", i), Expect: present()})
	}
	obs, err := v.Verify(e.ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	for i, o := range obs {
		if !o.Matched || o.Query != fmt.Sprintf("q%d", i) || !strings.Contains(e.excerpt(o), fmt.Sprintf("q%d ", i)) {
			t.Fatalf("observation %d: %+v", i, o)
		}
	}
	if n.Load() != 40 {
		t.Fatalf("fetches = %d", n.Load())
	}
}

func TestObserve_AC5_portBridgeImplementsPortsObserve(t *testing.T) {
	e := newEnv(t)
	v := e.verifier(observe.Options{}, logAdapter(func(int, observe.Request) (observe.Result, error) {
		return observe.Result{Lines: []observe.LogLine{line("found req_id=" + testRun.ID)}}, nil
	}))
	var port ports.Observe = v.Port()
	out, err := port.Verify(e.ctx, []common.ObserveAssertion{{CaseID: "c1", Kind: "log", Source: "loki", Query: "found"}, {Kind: "bogus", Source: "loki", Query: "x"}})
	if err != nil || len(out) != 2 {
		t.Fatalf("%v %v", out, err)
	}
	if !out[0].Matched || out[0].CaseID != "c1" || out[1].Matched {
		t.Fatalf("out = %+v", out)
	}
}

func TestObserve_AC5_validateRejectsMalformedAssertions(t *testing.T) {
	base := func(mut func(*observe.Assertion)) observe.Assertion {
		a := observe.Assertion{Kind: observe.KindLog, Source: observe.SourceStdout, Query: "q", Expect: present()}
		mut(&a)
		return a
	}
	bad := map[string]observe.Assertion{
		"unknown source":       base(func(a *observe.Assertion) { a.Source = "splunk" }),
		"unknown kind":         base(func(a *observe.Assertion) { a.Kind = "audit" }),
		"source cannot answer": base(func(a *observe.Assertion) { a.Kind = observe.KindMetric }),
		"empty query":          base(func(a *observe.Assertion) { a.Query = "  " }),
		"no expectation":       base(func(a *observe.Assertion) { a.Expect = observe.Expect{} }),
		"present and absent":   base(func(a *observe.Assertion) { a.Expect = observe.Expect{Present: true, Absent: true} }),
		"bad count op":         base(func(a *observe.Assertion) { a.Expect = observe.Expect{Count: &observe.CountExpect{Op: "~", N: 1}} }),
		"negative count":       base(func(a *observe.Assertion) { a.Expect = observe.Expect{Count: &observe.CountExpect{Op: ">=", N: -1}} }),
		"value on logs":        base(func(a *observe.Assertion) { a.Expect = observe.Expect{Value: &observe.ValueExpect{Op: ">", V: 1}} }),
		"percentile on stat": base(func(a *observe.Assertion) {
			a.Kind, a.Source = observe.KindStat, observe.SourceTwoway
			a.Expect = observe.Expect{Percentile: &observe.PercentileExpect{P: 95, Op: "<", V: 1}}
		}),
		"percentile out of range": base(func(a *observe.Assertion) {
			a.Kind, a.Source = observe.KindMetric, observe.SourcePrometheus
			a.Expect = observe.Expect{Percentile: &observe.PercentileExpect{P: 101, Op: "<", V: 1}}
		}),
		"fields on metrics": base(func(a *observe.Assertion) {
			a.Kind, a.Source = observe.KindMetric, observe.SourcePrometheus
			a.Expect = observe.Expect{Fields: map[string]observe.FieldMatch{"k": {Equals: "v"}}}
		}),
		"bad regex": base(func(a *observe.Assertion) {
			a.Expect = observe.Expect{Fields: map[string]observe.FieldMatch{"k": {Regex: "("}}}
		}),
		"empty field": base(func(a *observe.Assertion) {
			a.Expect = observe.Expect{Fields: map[string]observe.FieldMatch{" ": {Equals: "v"}}}
		}),
	}
	for name, a := range bad {
		if err := observe.Validate(a); !errors.Is(err, observe.ErrInvalidAssertion) {
			t.Errorf("%s: Validate = %v, want ErrInvalidAssertion", name, err)
		}
	}
	for _, name := range []string{"authorization", "Authorization", "proxy-authorization", "set-cookie", "user.password", "api_key", "x-api-key", "access_token", "client_secret", "private-key", "credentials", "session_id"} {
		a := base(func(a *observe.Assertion) {
			a.Expect = observe.Expect{Fields: map[string]observe.FieldMatch{name: {Present: true}}}
		})
		if err := observe.Validate(a); !errors.Is(err, observe.ErrForbiddenAttribute) {
			t.Errorf("%q: Validate = %v, want ErrForbiddenAttribute", name, err)
		}
	}
	for _, name := range []string{"tenant_id", "req_id", "removed", "tokens_used", "http.status_code"} {
		if observe.IsForbiddenAttribute(name) {
			t.Errorf("%q is a harmless attribute", name)
		}
	}
	if err := observe.Validate(base(func(*observe.Assertion) {})); err != nil {
		t.Fatalf("valid assertion: %v", err)
	}
}

func TestObserve_AC5_assertionJSONRoundTrip(t *testing.T) {
	const doc = `{"kind":"log","source":"stdout","query":"logs.retention.trimmed","window":{"fromMark":"a","toMark":"b"},
	 "expect":{"count":{"op":">=","n":1},"fields":{"removed":"1","req_id":{"regex":"^req-"},"user":{"present":true}}},"acId":"AC-1","caseId":"c1"}`
	var a observe.Assertion
	if err := json.Unmarshal([]byte(doc), &a); err != nil {
		t.Fatal(err)
	}
	f := a.Expect.Fields
	if f["removed"].Equals != "1" || f["req_id"].Regex != "^req-" || !f["user"].Present || a.Window.ToMark != "b" || a.Expect.Count.N != 1 {
		t.Fatalf("decoded %+v", a)
	}
	out, err := json.Marshal(a.Expect.Fields)
	if err != nil || !strings.Contains(string(out), `"removed":"1"`) || !strings.Contains(string(out), `"regex":"^req-"`) {
		t.Fatalf("encoded %s %v", out, err)
	}
	var bad observe.FieldMatch
	if err := json.Unmarshal([]byte(`[1]`), &bad); err == nil {
		t.Fatalf("an array is not a field match")
	}
}

func TestObserve_AC5_parseLineHandlesLogfmtJSONAndTimestamps(t *testing.T) {
	f, ts := observe.ParseLine(`2026-01-01T00:00:03Z level=info msg="two words" removed=1 empty= quoted="a \"b\""`)
	if f["msg"] != "two words" || f["removed"] != "1" || f["empty"] != "" || f["quoted"] != `a "b"` || !ts.Equal(at(3)) {
		t.Fatalf("logfmt: %v %v", f, ts)
	}
	f, ts = observe.ParseLine(`{"ts":1767225604,"level":"warn","req":{"id":"r1","n":3},"ok":true,"skip":null}`)
	if f["level"] != "warn" || f["req.id"] != "r1" || f["req.n"] != "3" || f["ok"] != "true" || !ts.Equal(at(4)) {
		t.Fatalf("json: %v %v", f, ts)
	}
	if _, ts := observe.ParseLine(`time=1767225605000 x=1`); !ts.Equal(at(5)) {
		t.Fatalf("millisecond time: %v", ts)
	}
	f, ts = observe.ParseLine("plain text with no fields")
	if len(f) != 0 || !ts.IsZero() {
		t.Fatalf("plain: %v %v", f, ts)
	}
	if f, _ := observe.ParseLine(`{not json} a=1`); f["a"] != "1" {
		t.Fatalf("broken json falls back to logfmt: %v", f)
	}
}

func TestObserve_AC5_skillExampleAssertionsAreValid(t *testing.T) {
	raw, err := os.ReadFile("../../../skills/observability-logs-metrics/examples/retention.assertions.json")
	if err != nil {
		t.Fatal(err)
	}
	var in []observe.Assertion
	if err := json.Unmarshal(raw, &in); err != nil {
		t.Fatal(err)
	}
	if len(in) != 4 {
		t.Fatalf("example has %d assertions", len(in))
	}
	for _, a := range in {
		if err := observe.Validate(a); err != nil {
			t.Errorf("%s: %v", a.ACID, err)
		}
	}
}
