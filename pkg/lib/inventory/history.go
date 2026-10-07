package inventory

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"io"
	"math"
	"path"
	"sort"
	"strings"

	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// RunJUnit is the junit documents one earlier run stored.
type RunJUnit struct {
	RunID string
	Files [][]byte
}

// History returns the junit documents of the most recent runs of a project,
// newest first.
type History interface {
	Recent(ctx context.Context, projectID string, runs int) ([]RunJUnit, error)
}

// ArtifactRef points at one stored junit artifact.
type ArtifactRef struct {
	RunID     string
	ObjectKey string
}

// ArtifactLister lists the qa_artifacts of kind junit of the latest runs.
type ArtifactLister interface {
	// JUnitArtifacts returns the junit artifacts of the newest runs that have
	// one, newest run first, at most runs distinct runs.
	JUnitArtifacts(ctx context.Context, projectID string, runs int) ([]ArtifactRef, error)
}

// ArtifactHistory is the History over qa_artifacts and the object store.
type ArtifactHistory struct {
	Lister ArtifactLister
	Store  ports.ObjectStore
}

// Recent implements History. An artifact that is gone from the object store is
// skipped: the history is evidence, not a requirement.
func (h ArtifactHistory) Recent(ctx context.Context, projectID string, runs int) ([]RunJUnit, error) {
	refs, err := h.Lister.JUnitArtifacts(ctx, projectID, runs)
	if err != nil {
		return nil, err
	}
	var out []RunJUnit
	index := map[string]int{}
	for _, ref := range refs {
		body, err := h.read(ctx, ref.ObjectKey)
		if errors.Is(err, ports.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		i, ok := index[ref.RunID]
		if !ok {
			i = len(out)
			index[ref.RunID] = i
			out = append(out, RunJUnit{RunID: ref.RunID})
		}
		out[i].Files = append(out[i].Files, body)
	}
	return out, nil
}

func (h ArtifactHistory) read(ctx context.Context, key string) ([]byte, error) {
	rc, _, err := h.Store.Get(ctx, key)
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(rc)
}

// GormArtifactLister lists junit artifacts from qa_artifacts joined to qa_runs.
type GormArtifactLister struct{ DB *db.DB }

// JUnitArtifacts implements ArtifactLister.
func (l GormArtifactLister) JUnitArtifacts(ctx context.Context, projectID string, runs int) ([]ArtifactRef, error) {
	var out []ArtifactRef
	err := l.DB.WithSystem(ctx, projectID, func(tx *gorm.DB) error {
		var rows []struct {
			RunID     string `gorm:"column:run_id"`
			ObjectKey string `gorm:"column:object_key"`
		}
		err := tx.Raw(`
SELECT a.run_id AS run_id, a.object_key AS object_key
FROM qa_artifacts a
JOIN qa_runs r ON r.id = a.run_id
WHERE r.project_id = ? AND a.kind = 'junit' AND a.run_id IN (
  SELECT r2.id FROM qa_runs r2
  WHERE r2.project_id = ? AND EXISTS (SELECT 1 FROM qa_artifacts a2 WHERE a2.run_id = r2.id AND a2.kind = 'junit')
  ORDER BY r2.started_at DESC LIMIT ?)
ORDER BY r.started_at DESC, a.run_id, a.object_key`, projectID, projectID, runs).Scan(&rows).Error
		if err != nil {
			return err
		}
		for _, r := range rows {
			out = append(out, ArtifactRef{RunID: r.RunID, ObjectKey: r.ObjectKey})
		}
		return nil
	})
	return out, err
}

// attempt is one execution of a test inside one run.
type attempt struct {
	failed, skipped, flakyChild bool
	ms                          int64
}

type junitCase struct {
	Name      string     `xml:"name,attr"`
	Classname string     `xml:"classname,attr"`
	Time      float64    `xml:"time,attr"`
	Failure   []struct{} `xml:"failure"`
	Error     []struct{} `xml:"error"`
	Skipped   []struct{} `xml:"skipped"`
	FlakyF    []struct{} `xml:"flakyFailure"`
	FlakyE    []struct{} `xml:"flakyError"`
}

// caseKey identifies a test inside a run's junit documents.
type caseKey struct{ class, name string }

// runOutcome is what one run says about one test.
type runOutcome struct {
	status Status
	ms     int64
}

// parseJUnit reads every testcase of a junit document in order. Documents with
// a testsuites or a testsuite root, and nested suites, are all accepted.
func parseJUnit(doc []byte, into map[caseKey][]attempt, order *[]caseKey) error {
	dec := xml.NewDecoder(bytes.NewReader(doc))
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		start, ok := tok.(xml.StartElement)
		if !ok || start.Name.Local != "testcase" {
			continue
		}
		var c junitCase
		if err := dec.DecodeElement(&c, &start); err != nil {
			return err
		}
		k := caseKey{class: c.Classname, name: c.Name}
		if _, seen := into[k]; !seen {
			*order = append(*order, k)
		}
		into[k] = append(into[k], attempt{
			failed:     len(c.Failure)+len(c.Error) > 0,
			skipped:    len(c.Skipped) > 0,
			flakyChild: len(c.FlakyF)+len(c.FlakyE) > 0,
			ms:         int64(math.Round(c.Time * 1000)),
		})
	}
}

// outcome folds the attempts of one test in one run: flaky when it failed and a
// later attempt passed, or when the document carries flakyFailure children.
func outcome(attempts []attempt) runOutcome {
	last := attempts[len(attempts)-1]
	anyFail := false
	for _, a := range attempts {
		if a.failed || a.flakyChild {
			anyFail = true
		}
	}
	o := runOutcome{ms: last.ms}
	switch {
	case last.skipped && !anyFail:
		o.status = StatusSkipped
	case last.failed:
		o.status = StatusFail
	case anyFail:
		o.status = StatusFlaky
	default:
		o.status = StatusPass
	}
	return o
}

// runTable is one run's outcomes keyed for lookup.
type runTable struct {
	runID  string
	cases  map[caseKey]runOutcome
	byName map[string][]caseKey
}

func buildRunTable(r RunJUnit) (runTable, error) {
	attempts := map[caseKey][]attempt{}
	var order []caseKey
	for _, f := range r.Files {
		if err := parseJUnit(f, attempts, &order); err != nil {
			return runTable{}, err
		}
	}
	t := runTable{runID: r.RunID, cases: map[caseKey]runOutcome{}, byName: map[string][]caseKey{}}
	for _, k := range order {
		t.cases[k] = outcome(attempts[k])
		for _, n := range nameKeys(k.name) {
			t.byName[n] = append(t.byName[n], k)
		}
	}
	return t, nil
}

// nameKeys are the names a test answers to: its full name and its last segment
// (the test of "describe > test", "Class::test" and "TestParent/sub").
func nameKeys(name string) []string {
	out := []string{name}
	for _, sep := range []string{" > ", "::", "/"} {
		if i := strings.LastIndex(name, sep); i >= 0 {
			out = append(out, name[i+len(sep):])
		}
	}
	return out
}

// classMatches reports whether a junit classname plausibly belongs to a test file.
func classMatches(class, file string) bool {
	if class == "" {
		return false
	}
	c := strings.NewReplacer(".", "/", "\\", "/").Replace(class)
	f := strings.TrimSuffix(file, path.Ext(file))
	return strings.Contains(c, f) || strings.Contains(f, c) || strings.Contains(c, path.Dir(file))
}

// flakeStats are the history facts of one entry.
type flakeStats struct {
	durations []int64
	results   []RunResult
	present   int
	flaky     int
}

// applyHistory fills the history fields of every entry from the runs, which are newest first.
// siblings counts how many entries share a name, so a classname can break ties.
func applyHistory(entries []Entry, runs []RunJUnit, window int, threshold float64) (flaky []string, err error) {
	if len(runs) > window {
		runs = runs[:window]
	}
	tables := make([]runTable, 0, len(runs))
	for _, r := range runs {
		t, err := buildRunTable(r)
		if err != nil {
			return nil, err
		}
		tables = append(tables, t)
	}
	byName := map[string][]int{}
	for i, e := range entries {
		for _, n := range nameKeys(e.Name) {
			byName[n] = append(byName[n], i)
		}
	}
	stats := make([]flakeStats, len(entries))
	for _, t := range tables {
		hit := map[int][]runOutcome{}
		for k, o := range t.cases {
			cand := byName[k.name]
			if len(cand) == 0 {
				cand = lastSegmentCandidates(byName, k.name)
			}
			if len(cand) > 1 {
				var narrowed []int
				for _, idx := range cand {
					if classMatches(k.class, entries[idx].File) {
						narrowed = append(narrowed, idx)
					}
				}
				if len(narrowed) > 0 {
					cand = narrowed
				}
			}
			for _, idx := range dedupe(cand) {
				hit[idx] = append(hit[idx], o)
			}
		}
		for idx, outs := range hit {
			o := mergeOutcomes(outs)
			st := &stats[idx]
			st.present++
			if o.status == StatusFlaky {
				st.flaky++
			}
			if o.status != StatusSkipped {
				st.durations = append(st.durations, o.ms)
			}
			st.results = append(st.results, RunResult{RunID: t.runID, Status: o.status})
		}
	}
	for i := range entries {
		st := stats[i]
		e := &entries[i]
		e.FlakeScore, e.DurationP50Ms, e.LastResults, e.FlakeRisk = 0, 0, nil, false
		if st.present > 0 {
			e.FlakeScore = float64(st.flaky) / float64(st.present)
			e.DurationP50Ms = median(st.durations)
			e.LastResults = st.results[:min(len(st.results), LastResultsKept)]
		}
		if e.FlakeScore > threshold {
			e.FlakeRisk = true
			flaky = append(flaky, e.ID)
		}
	}
	sort.Strings(flaky)
	return flaky, nil
}

func lastSegmentCandidates(byName map[string][]int, name string) []int {
	var out []int
	if i := strings.Index(name, "/"); i > 0 {
		out = append(out, byName[name[:i]]...)
	}
	for _, n := range nameKeys(name)[1:] {
		out = append(out, byName[n]...)
	}
	return out
}

func dedupe(in []int) []int {
	seen := map[int]bool{}
	out := in[:0:0]
	for _, v := range in {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

// mergeOutcomes folds several junit cases that map to one entry: the worst
// status wins, so a failing duplicate is never hidden by a passing one.
func mergeOutcomes(outs []runOutcome) runOutcome {
	rank := map[Status]int{StatusSkipped: 0, StatusPass: 1, StatusFlaky: 2, StatusFail: 3}
	best := outs[0]
	for _, o := range outs[1:] {
		if rank[o.status] > rank[best.status] {
			best = o
		}
	}
	return best
}

func median(v []int64) int64 {
	if len(v) == 0 {
		return 0
	}
	s := append([]int64(nil), v...)
	sort.Slice(s, func(i, j int) bool { return s[i] < s[j] })
	if len(s)%2 == 1 {
		return s[len(s)/2]
	}
	return (s[len(s)/2-1] + s[len(s)/2]) / 2
}
