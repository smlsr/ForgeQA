package observe

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"time"
)

type outcome struct {
	matched    bool
	observed   float64
	hint       Hint
	detail     string
	expected   string
	candidates int
	lines      []LogLine
	spans      []Span
	samples    []Sample
}

type check struct {
	desc string
	ok   bool
}

func evaluate(a Assertion, res Result, marker string, from, to time.Time) outcome {
	switch a.Kind {
	case KindLog:
		return evaluateLogs(a, res, marker, from, to)
	case KindTrace:
		return evaluateSpans(a, res, marker, from, to)
	default:
		return evaluateSamples(a, res, from, to)
	}
}

func inWindow(t, from, to time.Time) bool {
	if t.IsZero() {
		return true
	}
	if !from.IsZero() && t.Before(from) {
		return false
	}
	if !to.IsZero() && t.After(to) {
		return false
	}
	return true
}

func evaluateLogs(a Assertion, res Result, marker string, from, to time.Time) outcome {
	var cands, matches []LogLine
	for _, l := range res.Lines {
		if !inWindow(l.Time, from, to) {
			continue
		}
		if marker != "" && !lineHasMarker(l, marker) {
			continue
		}
		cands = append(cands, l)
		if fieldsMatch(a.Expect.Fields, func(k string) (string, bool) { v, ok := l.Fields[k]; return v, ok }) {
			matches = append(matches, l)
		}
	}
	out := judgeSet(a.Expect, len(matches), len(cands), "lines")
	out.lines = matches
	if len(matches) == 0 {
		out.lines = cands
	}
	return out
}

func lineHasMarker(l LogLine, marker string) bool {
	if strings.Contains(l.Text, marker) {
		return true
	}
	for _, v := range l.Fields {
		if v == marker {
			return true
		}
	}
	return false
}

func evaluateSpans(a Assertion, res Result, marker string, from, to time.Time) outcome {
	var cands, matches []Span
	for _, s := range res.Spans {
		if !inWindow(s.Start, from, to) {
			continue
		}
		if marker != "" && !spanHasMarker(s, marker) {
			continue
		}
		cands = append(cands, s)
		get := func(k string) (string, bool) {
			switch k {
			case "status":
				return s.Status, true
			case "name":
				return s.Name, true
			}
			v, ok := s.Attrs[k]
			return v, ok
		}
		if fieldsMatch(a.Expect.Fields, get) {
			matches = append(matches, s)
		}
	}
	out := judgeSet(a.Expect, len(matches), len(cands), "spans")
	out.spans = matches
	if len(matches) == 0 {
		out.spans = cands
	}
	return out
}

func spanHasMarker(s Span, marker string) bool {
	if strings.Contains(s.Name, marker) {
		return true
	}
	for _, v := range s.Attrs {
		if strings.Contains(v, marker) {
			return true
		}
	}
	return false
}

func fieldsMatch(want map[string]FieldMatch, get func(string) (string, bool)) bool {
	for k, m := range want {
		v, ok := get(k)
		switch {
		case m.Regex != "":
			re, err := regexp.Compile(m.Regex)
			if err != nil || !ok || !re.MatchString(v) {
				return false
			}
		case m.Present:
			if !ok {
				return false
			}
		default:
			if !ok || v != m.Equals {
				return false
			}
		}
	}
	return true
}

// judgeSet decides line and span expectations from the number of matches.
func judgeSet(e Expect, matches, candidates int, noun string) outcome {
	n := float64(matches)
	var checks []check
	if e.Present {
		checks = append(checks, check{"present", matches >= 1})
	}
	if e.Absent {
		checks = append(checks, check{"absent", matches == 0})
	}
	if e.Count != nil {
		op, _ := normalizeOp(e.Count.Op)
		checks = append(checks, check{fmt.Sprintf("count %s %g", op, e.Count.N), compare(n, op, e.Count.N)})
	}
	if len(checks) == 0 && len(e.Fields) > 0 {
		checks = append(checks, check{"present with the given fields", matches >= 1})
	}
	out := finish(checks, n, candidates)
	if !out.matched {
		out.detail = fmt.Sprintf("expected %s; observed %d matching %s of %d candidates", out.expected, matches, noun, candidates)
		if e.Absent && matches > 0 {
			out.hint = HintUnexpected
		}
	}
	return out
}

func finish(checks []check, observed float64, candidates int) outcome {
	out := outcome{matched: true, observed: observed, candidates: candidates}
	descs := make([]string, 0, len(checks))
	for _, c := range checks {
		descs = append(descs, c.desc)
		if !c.ok {
			out.matched = false
		}
	}
	out.expected = strings.Join(descs, "; ")
	if !out.matched {
		out.hint = HintUnmet
		if candidates == 0 {
			out.hint = HintMissing
		}
	}
	return out
}

func evaluateSamples(a Assertion, res Result, from, to time.Time) outcome {
	var samples []Sample
	for _, s := range res.Samples {
		if inWindow(s.Time, from, to) {
			samples = append(samples, s)
		}
	}
	e := a.Expect
	delta, latest := counterDelta(samples), latestValue(samples)
	var checks []check
	observed, set := 0.0, false
	use := func(v float64) {
		if !set {
			observed, set = v, true
		}
	}
	if e.Present {
		checks = append(checks, check{"present", len(samples) >= 1})
	}
	if e.Absent {
		checks = append(checks, check{"absent", len(samples) == 0})
	}
	if e.Count != nil {
		op, _ := normalizeOp(e.Count.Op)
		checks = append(checks, check{fmt.Sprintf("delta %s %g", op, e.Count.N), compare(delta, op, e.Count.N)})
		use(delta)
	}
	if e.Value != nil {
		op, _ := normalizeOp(e.Value.Op)
		checks = append(checks, check{fmt.Sprintf("value %s %g", op, e.Value.V), len(samples) > 0 && compare(latest, op, e.Value.V)})
		use(latest)
	}
	if e.Percentile != nil {
		op, _ := normalizeOp(e.Percentile.Op)
		p := percentile(samples, e.Percentile.P)
		checks = append(checks, check{fmt.Sprintf("p%g %s %g", e.Percentile.P, op, e.Percentile.V), len(samples) > 0 && compare(p, op, e.Percentile.V)})
		use(p)
	}
	use(float64(len(samples)))
	out := finish(checks, observed, len(samples))
	out.samples = samples
	if !out.matched {
		out.detail = fmt.Sprintf("expected %s; observed %.6g from %d samples", out.expected, observed, len(samples))
		if e.Absent && len(samples) > 0 {
			out.hint = HintUnexpected
		}
	}
	return out
}

// bySeries groups samples per series, each ordered by time (input order when
// times are equal or missing).
func bySeries(samples []Sample) [][]Sample {
	idx := map[string]int{}
	var groups [][]Sample
	for _, s := range samples {
		i, ok := idx[s.Series]
		if !ok {
			i = len(groups)
			idx[s.Series] = i
			groups = append(groups, nil)
		}
		groups[i] = append(groups[i], s)
	}
	for _, g := range groups {
		sort.SliceStable(g, func(i, j int) bool { return g[i].Time.Before(g[j].Time) })
	}
	return groups
}

// counterDelta is the increase of a counter over the samples: the sum of
// positive steps per series, where a drop is a reset and counts the new value.
func counterDelta(samples []Sample) float64 {
	total := 0.0
	for _, g := range bySeries(samples) {
		for i := 1; i < len(g); i++ {
			d := g[i].Value - g[i-1].Value
			if d < 0 {
				d = g[i].Value
			}
			total += d
		}
	}
	return total
}

// latestValue sums the newest sample of every series.
func latestValue(samples []Sample) float64 {
	total := 0.0
	for _, g := range bySeries(samples) {
		total += g[len(g)-1].Value
	}
	return total
}

// percentile is the p-th percentile of all sample values by linear interpolation.
func percentile(samples []Sample, p float64) float64 {
	if len(samples) == 0 {
		return 0
	}
	vals := make([]float64, len(samples))
	for i, s := range samples {
		vals[i] = s.Value
	}
	sort.Float64s(vals)
	if len(vals) == 1 {
		return vals[0]
	}
	rank := p / 100 * float64(len(vals)-1)
	lo := int(math.Floor(rank))
	hi := int(math.Ceil(rank))
	return vals[lo] + (vals[hi]-vals[lo])*(rank-float64(lo))
}
