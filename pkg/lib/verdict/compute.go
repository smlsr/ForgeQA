package verdict

import (
	"fmt"
	"sort"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Compute builds the verdict of one pass. It fails closed: a test that failed
// or flipped without a valid classification is an error, not a pass.
func Compute(in Input) (Result, error) {
	if in.RunID == "" || in.ProjectID == "" || in.TicketRef == "" || in.Pass < 1 {
		return Result{}, fmt.Errorf("verdict: run id, project id, ticket ref and a pass of at least 1 are required")
	}
	for _, t := range in.Tests {
		if t.NeedsClass() && !t.Class.Valid() {
			return Result{}, fmt.Errorf("verdict: test %q ended %s without a valid classification (%q)", t.ID, t.Status, t.Class)
		}
	}

	byCase := map[string][]Test{}
	for _, t := range in.Tests {
		if t.CaseID != "" {
			byCase[t.CaseID] = append(byCase[t.CaseID], t)
		}
	}
	idx := caseIndex(in.Cases, in.RTM)

	v := common.Verdict{RunID: in.RunID, ProjectID: in.ProjectID, TicketRef: in.TicketRef, Pass: in.Pass, CostUsdMicros: in.CostUsdMicros}
	var res Result
	var evals []acEval
	for _, ac := range in.ACs {
		ev := evalAC(ac, idx[ac.ID], byCase)
		note, issues := noteFor(ev, in.Artifacts)
		res.NoteIssues = append(res.NoteIssues, issues...)
		if note != "" {
			ev.result.Reasons = append(ev.result.Reasons, notePrefix+note)
		}
		evals = append(evals, ev)
		v.PerAC = append(v.PerAC, ev.result)
	}

	v.Gates = Gates(in)
	v.Integrity = append([]common.IntegrityCheck(nil), in.Integrity...)
	v.Cases, res.Rows = caseResults(in.Cases, byCase)
	v.Classification = classCounts(in.Tests)
	v.AcceptedRisks = acceptedRisks(v.PerAC, in.Approvals)
	v.Reports = in.Reports
	v.EvidenceKeys = evidenceKeys(in)
	v.Overall = overall(v, in, unmapped(in.Tests, evals))
	v.Notes = summary(v, evals, in.Artifacts)

	if in.Previous != nil {
		res.Diff = diffPasses(in.Previous, in.Tests, v)
		d := res.Diff.VerdictDeltas
		v.Deltas = &d
	}
	res.Verdict = v
	return res, nil
}

func overall(v common.Verdict, in Input, unmappedFailure bool) common.Overall {
	accepted := map[string]bool{}
	for _, a := range v.AcceptedRisks {
		accepted[a.ACID] = true
	}
	risk := in.BudgetStopped || len(in.Assumptions) > 0 || unmappedFailure
	for _, ac := range v.PerAC {
		switch {
		case ac.Status == common.AcStatusFail:
			return common.OverallFail
		case ac.Status == common.AcStatusRisk && !accepted[ac.ACID]:
			risk = true
		}
	}
	for _, g := range v.Gates {
		if g.Passed {
			continue
		}
		if g.Severity == common.GateSeverityRisk {
			risk = true
			continue
		}
		return common.OverallFail
	}
	for _, c := range v.Integrity {
		if !c.Passed {
			risk = true
		}
	}
	if risk {
		return common.OverallRisk
	}
	return common.OverallPass
}

// unmapped reports whether a test failed or flipped without proving any
// criterion. It cannot fail an AC, but a verdict must not hide it.
func unmapped(tests []Test, evals []acEval) bool {
	mapped := map[string]bool{}
	for _, ev := range evals {
		for _, t := range ev.tests {
			mapped[t.ID] = true
		}
	}
	for _, t := range tests {
		if t.NeedsClass() && !mapped[t.ID] {
			return true
		}
	}
	return false
}

// acceptedRisks lists the RISK criteria a person accepted with an approved
// approval of kind risk. The status in perAc stays risk.
func acceptedRisks(perAC []common.AcResult, approvals []common.Approval) []common.AcceptedRisk {
	var out []common.AcceptedRisk
	for _, ac := range perAC {
		if ac.Status != common.AcStatusRisk {
			continue
		}
		for _, a := range approvals {
			if a.Kind != common.ApprovalKindRisk || a.State != common.ApprovalApproved || !subjectIs(a.Subject, ac.ACID) {
				continue
			}
			out = append(out, common.AcceptedRisk{ACID: ac.ACID, Reason: a.Reason, Actor: a.DecidedBy})
			break
		}
	}
	return out
}

func subjectIs(subject, acID string) bool {
	return subject == acID || strings.HasSuffix(subject, ":"+acID)
}

// severity ranks a case status; higher is worse.
func severity(s common.TestStatus) int {
	switch s {
	case common.TestStatusFail:
		return 4
	case common.TestStatusError:
		return 3
	case common.TestStatusSkipped:
		return 2
	}
	return 1
}

// classRank orders the classifications of one case: the most serious wins.
var classRank = map[common.Classification]int{
	common.ClassProduct: 5, common.ClassTestDefect: 4, common.ClassInfra: 3, common.ClassEnvironment: 2, common.ClassFlaky: 1,
}

func caseResults(cases []common.TestCase, byCase map[string][]Test) ([]common.CaseResult, []RunCaseRow) {
	var out []common.CaseResult
	rows := map[[2]string]common.TestStatus{}
	for _, c := range cases {
		ts := byCase[c.ID]
		status := common.TestStatusSkipped
		var class common.Classification
		skill := c.SkillKey
		for _, t := range ts {
			if t.Status != common.TestStatusSkipped && (status == common.TestStatusSkipped || severity(t.Status) > severity(status)) {
				status = t.Status
			}
			if skill == "" {
				skill = t.SkillKey
			}
			if t.Class != "" && classRank[t.Class] > classRank[class] {
				class = t.Class
			}
		}
		cr := common.CaseResult{CaseID: c.ID, SkillKey: skill, Status: status, Classification: class}
		if len(c.ACIDs) > 0 {
			cr.ACID = c.ACIDs[0]
		}
		out = append(out, cr)
		for _, ac := range c.ACIDs {
			k := [2]string{ac, skill}
			if cur, ok := rows[k]; !ok || severity(status) > severity(cur) {
				rows[k] = status
			}
		}
	}
	keys := make([][2]string, 0, len(rows))
	for k := range rows {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i][0] != keys[j][0] {
			return keys[i][0] < keys[j][0]
		}
		return keys[i][1] < keys[j][1]
	})
	var out2 []RunCaseRow
	for _, k := range keys {
		out2 = append(out2, RunCaseRow{ACID: k[0], SkillKey: k[1], Status: rows[k]})
	}
	return out, out2
}

func classCounts(tests []Test) map[string]int {
	var out map[string]int
	for _, t := range tests {
		if !t.NeedsClass() {
			continue
		}
		if out == nil {
			out = map[string]int{}
		}
		out[string(t.Class)]++
	}
	return out
}

func evidenceKeys(in Input) []string {
	keys := append([]string(nil), in.Artifacts...)
	for _, t := range in.Tests {
		keys = append(keys, t.Evidence...)
	}
	for _, k := range in.Reports {
		keys = append(keys, k)
	}
	return uniqSorted(keys)
}

// summary is Verdict.notes: at most 60 words, citing an artifact when the run has one.
func summary(v common.Verdict, evals []acEval, artifacts []string) string {
	var parts []string
	for _, ev := range evals {
		if ev.result.Status == common.AcStatusPass || ev.result.Status == common.AcStatusNa {
			continue
		}
		parts = append(parts, fmt.Sprintf("%s %s", ev.result.ACID, ev.result.Status))
	}
	for _, g := range v.Gates {
		if !g.Passed {
			parts = append(parts, fmt.Sprintf("gate %s %g vs %g", g.Name, g.Value, g.Threshold))
		}
	}
	text := fmt.Sprintf("Overall %s.", strings.ToUpper(string(v.Overall)))
	if len(parts) > 0 {
		text += " " + strings.Join(parts, "; ") + "."
	}
	if l := labelsOf(artifacts); len(l) > 0 {
		text += " Evidence: " + l[0] + "."
	}
	return clip(text, maxNoteWords)
}
