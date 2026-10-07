package verdict

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Reasons recorded in AcResult.Reasons.
const (
	// ReasonNoExecutedTests marks a criterion none of whose cases ran a test.
	ReasonNoExecutedTests = "no_executed_tests"
	// ReasonAcceptedRisk marks a RISK a person accepted.
	ReasonAcceptedRisk = "accepted_risk"
)

// Input is everything Compute needs. The stage gathers it; Compute does no I/O.
type Input struct {
	// RunID, ProjectID, TicketRef and Pass identify the run.
	RunID     string
	ProjectID string
	TicketRef string
	Pass      int
	// ACs are the in-scope criterion ids in ticket order.
	ACs []string
	// Cases is the S06 plan; RTM adds mappings the cases do not carry.
	Cases []common.TestCase
	RTM   []common.RTMEntry
	// Suites is the S09 execution result.
	Suites []common.SuiteResult
	// Classes holds the class of every problem test, by test id. A problem
	// test without an entry is product when it failed and flaky when it flipped.
	Classes map[string]Classified
	// Thresholds and Measurements drive the gates; Labels are the ticket
	// labels; Severity overrides the severity of a gate by name.
	Thresholds   common.Thresholds
	Measurements Measurements
	Labels       []string
	Severity     map[string]common.GateSeverity
	// EvidenceRules maps a skill key to the evidence kinds its suites must produce.
	EvidenceRules map[string][]string
	// Integrity is the S08 integrity report.
	Integrity []common.IntegrityCheck
	// Accepted are the approved risk approvals of the run.
	Accepted []common.AcceptedRisk
	// BudgetStopped is true when the run stopped at its USD budget.
	BudgetStopped bool
	// Assumptions are the assumptions recorded while planning; any one makes
	// the overall at most RISK.
	Assumptions []string
	// Previous is the previous pass; nil on a first pass.
	Previous *Snapshot
	// CostUsdMicros is the spend of the run.
	CostUsdMicros int64
	// Reports maps api, a11y, perf, security and voice to an evidence key.
	Reports map[string]string
	// AnalystNotes are per-criterion notes from qa-analyst. Each is validated;
	// one that fails is replaced by the deterministic note.
	AnalystNotes map[string]string
	// EvidenceNames are further artifact labels a note may cite, for example
	// the bundle file 09-execution.json.
	EvidenceNames []string
}

// Result is what Compute returns.
type Result struct {
	// Verdict is verdict.json.
	Verdict common.Verdict
	// Diff is the full pass diff; nil on a first pass.
	Diff *Diff
	// NoteErrors maps a criterion to why its analyst note was dropped.
	NoteErrors map[string]error
}

type testRef struct {
	test  common.TestResult
	suite common.SuiteResult
}

func executed(s common.TestStatus) bool {
	return s == common.TestStatusPass || s == common.TestStatusFail || s == common.TestStatusError
}

// Compute derives the verdict. It is deterministic: inputs given in any order
// of map iteration give the same bytes.
func Compute(in Input) Result {
	byCase := map[string][]testRef{}
	var all []testRef
	for _, su := range in.Suites {
		for _, t := range su.Tests {
			r := testRef{test: t, suite: su}
			all = append(all, r)
			if t.CaseID != "" {
				byCase[t.CaseID] = append(byCase[t.CaseID], r)
			}
		}
	}
	classOf := func(t common.TestResult) Classified {
		if c, ok := in.Classes[t.ID]; ok {
			return c
		}
		if failed(t.Status) {
			return Classified{TestID: t.ID, Class: common.ClassProduct, Reason: "unclassified", Source: SourceFallback}
		}
		return Classified{TestID: t.ID, Class: common.ClassFlaky, Reason: "flaky.passed_on_retry", Source: SourceFallback}
	}

	acCases := mapCases(in)
	classes := map[string]Classified{}
	for _, r := range all {
		if Problem(r.test) {
			classes[r.test.ID] = classOf(r.test)
		}
	}

	v := common.Verdict{
		RunID: in.RunID, ProjectID: in.ProjectID, TicketRef: in.TicketRef, Pass: in.Pass,
		Classification: Counts(classes), Integrity: in.Integrity, Reports: in.Reports, CostUsdMicros: in.CostUsdMicros,
	}
	if len(v.Reports) == 0 {
		v.Reports = nil
	}

	mappedTests := map[string]bool{}
	acRefs := map[string][]testRef{}
	for _, ac := range in.ACs {
		res, refs := assessAC(ac, acCases[ac], byCase, classes, in)
		for _, r := range refs {
			mappedTests[r.test.ID] = true
		}
		acRefs[ac] = refs
		v.PerAC = append(v.PerAC, res)
	}

	unmappedFail, unmappedRisk := false, false
	for _, r := range all {
		if mappedTests[r.test.ID] || !Problem(r.test) {
			continue
		}
		if classes[r.test.ID].Class == common.ClassProduct {
			unmappedFail = true
		} else {
			unmappedRisk = true
		}
	}

	v.Cases = caseResults(in.Cases, byCase, classes)
	v.Gates = Gates(in.Thresholds, in.Measurements, in.Labels, in.Severity)
	v.AcceptedRisks = acceptedRisks(v.PerAC, in.Accepted)
	accepted := map[string]bool{}
	for _, a := range v.AcceptedRisks {
		accepted[a.ACID] = true
		for i := range v.PerAC {
			if v.PerAC[i].ACID == a.ACID {
				v.PerAC[i].Reasons = append(v.PerAC[i].Reasons, ReasonAcceptedRisk)
			}
		}
	}
	v.Overall = overall(v, in, accepted, unmappedFail, unmappedRisk)

	var flakes []string
	for id, c := range classes {
		if c.Class == common.ClassFlaky {
			flakes = append(flakes, id)
		}
	}
	res := Result{NoteErrors: map[string]error{}}
	if in.Previous != nil {
		cur := SnapshotOf(in.Suites, in.Cases, in.Measurements.CoverageChangedPct, in.CostUsdMicros)
		d := Compare(*in.Previous, cur, flakes)
		res.Diff = &d
		v.Deltas = d.Deltas()
	}
	v.Notes = notes(&v, acRefs, in, res.NoteErrors)
	v.EvidenceKeys = evidenceKeys(v)
	res.Verdict = v
	return res
}

func mapCases(in Input) map[string][]string {
	out := map[string][]string{}
	add := func(ac, c string) {
		if !slices.Contains(out[ac], c) {
			out[ac] = append(out[ac], c)
		}
	}
	for _, c := range in.Cases {
		for _, ac := range c.ACIDs {
			add(ac, c.ID)
		}
	}
	for _, e := range in.RTM {
		for _, c := range e.CaseIDs {
			add(e.ACID, c)
		}
	}
	return out
}

func assessAC(ac string, caseIDs []string, byCase map[string][]testRef, classes map[string]Classified, in Input) (common.AcResult, []testRef) {
	res := common.AcResult{ACID: ac, CaseIDs: caseIDs}
	var refs []testRef
	runs := 0
	product := false
	var risks []string
	for _, cid := range caseIDs {
		ran := 0
		for _, r := range byCase[cid] {
			refs = append(refs, r)
			t := r.test
			switch {
			case !executed(t.Status):
				risks = append(risks, "skipped:"+t.ID)
				continue
			case Problem(t):
				c := classes[t.ID]
				if c.Class == common.ClassProduct {
					product = true
					res.Reasons = append(res.Reasons, "product:"+t.ID)
				} else {
					risks = append(risks, string(c.Class)+":"+t.ID)
				}
			default:
				for _, kind := range in.EvidenceRules[r.suite.SkillKey] {
					if !hasKind(r.suite, kind) {
						risks = append(risks, fmt.Sprintf("missing_evidence:%s:%s", r.suite.SkillKey, kind))
					}
				}
			}
			ran++
		}
		runs += ran
		if ran == 0 && len(byCase[cid]) == 0 {
			risks = append(risks, "case_not_executed:"+cid)
		}
	}
	switch {
	case runs == 0:
		res.Status = common.AcStatusRisk
		res.Reasons = append([]string{ReasonNoExecutedTests}, dedupe(risks)...)
	case product:
		res.Status = common.AcStatusFail
		res.Reasons = append(res.Reasons, dedupe(risks)...)
	case len(risks) > 0:
		res.Status = common.AcStatusRisk
		res.Reasons = dedupe(risks)
	default:
		res.Status = common.AcStatusPass
	}
	res.EvidenceKeys = refKeys(refs)
	return res, refs
}

func hasKind(s common.SuiteResult, kind string) bool {
	for _, a := range s.Artifacts {
		if a.Kind == kind {
			return true
		}
	}
	return false
}

func dedupe(in []string) []string {
	var out []string
	for _, s := range in {
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}

func refKeys(refs []testRef) []string {
	var keys []string
	for _, r := range refs {
		keys = append(keys, r.test.Evidence...)
		for _, a := range r.suite.Artifacts {
			keys = append(keys, a.Key)
		}
	}
	slices.Sort(keys)
	return slices.Compact(keys)
}

func caseResults(cases []common.TestCase, byCase map[string][]testRef, classes map[string]Classified) []common.CaseResult {
	var out []common.CaseResult
	for _, c := range cases {
		cr := common.CaseResult{CaseID: c.ID, SkillKey: c.SkillKey, Status: common.TestStatusSkipped}
		if len(c.ACIDs) > 0 {
			cr.ACID = c.ACIDs[0]
		}
		seen := false
		for _, r := range byCase[c.ID] {
			if cr.SkillKey == "" {
				cr.SkillKey = r.suite.SkillKey
			}
			if seen {
				cr.Status = worse(cr.Status, r.test.Status)
			} else {
				cr.Status, seen = r.test.Status, true
			}
			if cl, ok := classes[r.test.ID]; ok && (cr.Classification == "" || classRank(cl.Class) < classRank(cr.Classification)) {
				cr.Classification = cl.Class
			}
		}
		out = append(out, cr)
	}
	return out
}

// worse picks the more serious of two statuses: error, fail, skipped, pass.
func worse(cur, next common.TestStatus) common.TestStatus {
	rank := map[common.TestStatus]int{common.TestStatusError: 3, common.TestStatusFail: 2, common.TestStatusSkipped: 1, common.TestStatusPass: 0}
	if rank[next] > rank[cur] {
		return next
	}
	return cur
}

func acceptedRisks(perAC []common.AcResult, accepted []common.AcceptedRisk) []common.AcceptedRisk {
	var out []common.AcceptedRisk
	for _, a := range accepted {
		for _, ac := range perAC {
			if ac.ACID == a.ACID && ac.Status == common.AcStatusRisk && !slices.ContainsFunc(out, func(x common.AcceptedRisk) bool { return x.ACID == a.ACID }) {
				out = append(out, a)
			}
		}
	}
	slices.SortFunc(out, func(a, b common.AcceptedRisk) int { return strings.Compare(a.ACID, b.ACID) })
	return out
}

func overall(v common.Verdict, in Input, accepted map[string]bool, unmappedFail, unmappedRisk bool) common.Overall {
	fail, risk := unmappedFail, unmappedRisk || len(in.ACs) == 0
	for _, ac := range v.PerAC {
		switch {
		case ac.Status == common.AcStatusFail:
			fail = true
		case ac.Status != common.AcStatusPass && !accepted[ac.ACID]:
			risk = true
		}
	}
	for _, g := range v.Gates {
		switch {
		case g.Passed:
		case g.Severity == common.GateSeverityRisk:
			risk = true
		default:
			fail = true
		}
	}
	for _, c := range in.Integrity {
		if !c.Passed {
			risk = true
		}
	}
	if in.BudgetStopped || len(in.Assumptions) > 0 {
		risk = true
	}
	switch {
	case fail:
		return common.OverallFail
	case risk:
		return common.OverallRisk
	}
	return common.OverallPass
}

func notes(v *common.Verdict, acRefs map[string][]testRef, in Input, noteErrors map[string]error) string {
	var lines []string
	for _, ac := range v.PerAC {
		var arts []common.ArtifactRef
		for _, r := range acRefs[ac.ACID] {
			arts = append(arts, r.suite.Artifacts...)
		}
		names := append(ArtifactNames(arts), cleanNames(in.EvidenceNames)...)
		note := in.AnalystNotes[ac.ACID]
		if note != "" {
			if err := ValidateNote(note, names); err != nil {
				noteErrors[ac.ACID] = err
				note = ""
			}
		}
		if note == "" {
			note = deterministicNote(ac, arts, in.EvidenceNames)
		}
		lines = append(lines, ac.ACID+": "+strings.TrimSpace(note))
	}
	return strings.Join(lines, "\n")
}

func deterministicNote(ac common.AcResult, arts []common.ArtifactRef, fallback []string) string {
	cite := ""
	for _, a := range arts {
		if a.Kind == "junit" {
			cite = path.Base(a.Key)
			break
		}
	}
	if cite == "" && len(arts) > 0 {
		cite = path.Base(arts[0].Key)
	}
	if cite == "" && len(fallback) > 0 {
		cite = fallback[0]
	}
	msg := string(ac.Status)
	if len(ac.Reasons) > 0 {
		msg += " (" + strings.Join(ac.Reasons, ", ") + ")"
	}
	if cite != "" {
		msg += "; evidence " + cite
	}
	return msg
}

func evidenceKeys(v common.Verdict) []string {
	var keys []string
	for _, ac := range v.PerAC {
		keys = append(keys, ac.EvidenceKeys...)
	}
	for _, k := range v.Reports {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return slices.Compact(keys)
}
