package s02judge_test

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline/pipelinetest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/stages/s02judge"
)

var (
	acLineRE   = regexp.MustCompile(`(?i)^AC-\d+\s*(\((proposed|declined)\))?\s*[:.]?\s*given .+ when .+ then .+`)
	proposedRE = regexp.MustCompile(`^AC-(\d+): \(proposed\) Given .+, when .+, then .+`)
)

func TestS02Judge_AC1_goldenSetVerdictsMatchLabels(t *testing.T) {
	g := golden(t)
	m := newMock()
	var acs []common.AcceptanceCriterion
	for i, a := range g {
		acs = append(acs, ac(i+1, common.AcKind(a.Kind), a.Text))
		m.byText[a.Text] = fixture{
			Scores:  common.AcScores{Unambiguous: a.Judge.Scores[0], Observable: a.Judge.Scores[1], Bounded: a.Judge.Scores[2], Coverage: a.Judge.Scores[3], Measurable: a.Judge.Scores[4]},
			Verdict: a.Judge.Verdict, Rewrite: a.Judge.Rewrite, Reasons: a.Judge.Reasons,
		}
	}
	if len(acs) != 30 {
		t.Fatalf("golden set has %d ACs, want 30", len(acs))
	}
	m.proposed = []s02judge.Proposal{{Kind: "nfr", Text: "AC-1: Given 100 concurrent users, when they search, then p95 latency is under 300 ms."}}

	e := run(t, scenario{ticket: newTicket(acs...), models: m, desc: description(acs...)})
	status, out, _ := e.output(t)
	if status != common.StageStatusKickedBack {
		t.Fatalf("status = %s, want kicked_back (the set has failing ACs)", status)
	}
	if len(out.PerAC) != 30 {
		t.Fatalf("perAc has %d items, want 30", len(out.PerAC))
	}

	match := 0
	for i, it := range out.PerAC {
		want := g[i].Label
		if want == "split" || want == "rewrite" {
			want = "not-ok"
		}
		got := it.Verdict
		if got != common.AcVerdictOK {
			got = "not-ok"
		}
		if got == want {
			match++
		}
		if it.Rewrite != "" && !acLineRE.MatchString(it.Rewrite) {
			t.Errorf("%s rewrite %q does not match the AC regex", it.ACID, it.Rewrite)
		}
		if it.Verdict != common.AcVerdictOK && !strings.HasPrefix(it.Rewrite, it.ACID+": ") {
			t.Errorf("%s rewrite = %q, want it to start with %q", it.ACID, it.Rewrite, it.ACID+": ")
		}
	}
	if match < 27 {
		t.Errorf("%d of 30 verdicts match the labels, want at least 27", match)
	}
	if len(out.ProposedNewACs) != 1 {
		t.Fatalf("proposed = %+v, want the nfr proposal", out.ProposedNewACs)
	}
	p := out.ProposedNewACs[0]
	if m := proposedRE.FindStringSubmatch(p.Text); m == nil || m[1] != "31" {
		t.Errorf("proposed AC %q must be numbered 31 = max(existing)+1 and tagged (proposed)", p.Text)
	}
	if p.Kind != common.AcKindNfr {
		t.Errorf("proposed kind = %q, want nfr", p.Kind)
	}
	if got := e.models.Calls(); got != 3 {
		t.Errorf("model calls = %d, want 3 (30 ACs in batches of 12)", got)
	}
}

func TestS02Judge_AC1_everyChunkReadsTheWholeSetAtTemperatureZero(t *testing.T) {
	var acs []common.AcceptanceCriterion
	for i := 1; i <= 30; i++ {
		acs = append(acs, ac(i, common.AcKindHappy, "Given item "+string(rune('a'+i%26))+" exists, when it is read, then 200 is returned."))
	}
	acs = append(acs, ac(31, common.AcKindNegative, "Given no token, when it is read, then 401 is returned."), ac(32, common.AcKindEdge, "Given 0 items, when listed, then an empty list is returned."))
	e := run(t, scenario{ticket: newTicket(acs...), desc: description(acs...)})
	reqs := e.models.Requests()
	if len(reqs) != 3 {
		t.Fatalf("calls = %d, want 3 for 32 ACs", len(reqs))
	}
	var sizes []int
	for _, r := range reqs {
		if r.Logical != "qa-judge" || r.Temperature != 0 || r.JSONSchema == nil || r.Stage != common.StageS02 {
			t.Errorf("request = logical %q temperature %v schema set %v stage %q", r.Logical, r.Temperature, r.JSONSchema != nil, r.Stage)
		}
		var in struct {
			AcceptanceCriteria []any    `json:"acceptanceCriteria"`
			Score              []string `json:"score"`
		}
		if err := json.Unmarshal([]byte(r.Messages[0].Content), &in); err != nil {
			t.Fatal(err)
		}
		if len(in.AcceptanceCriteria) != 32 {
			t.Errorf("a call carries %d ACs of context, want the whole set of 32", len(in.AcceptanceCriteria))
		}
		sizes = append(sizes, len(in.Score))
	}
	if sizes[0] != 12 || sizes[1] != 12 || sizes[2] != 8 {
		t.Errorf("batch sizes = %v, want [12 12 8]", sizes)
	}
	status, out, _ := e.output(t)
	if status != common.StageStatusOk || !out.Passed {
		t.Errorf("status %s passed %v, want ok and passed for a set of 4s", status, out.Passed)
	}
}

func TestS02Judge_AC2_happyPathOnlyIsKickedBackWithProposedNegative(t *testing.T) {
	acs := []common.AcceptanceCriterion{
		ac(1, common.AcKindHappy, "Given a project with 3 runs, when the user opens the list, then 3 rows are shown."),
		ac(2, common.AcKindHappy, "Given a project with 1 run, when the user opens a run, then its verdict badge is shown."),
		ac(4, common.AcKindHappy, "Given a saved filter, when the user reloads, then the filter is still applied.", "proposed"),
	}
	e := run(t, scenario{ticket: newTicket(acs...), desc: description(acs...)})

	status, out, doc := e.output(t)
	if status != common.StageStatusKickedBack || doc["reason"] != "ac_sufficiency" {
		t.Fatalf("status = %s reason = %v, want kicked_back ac_sufficiency", status, doc["reason"])
	}
	if !has(out.SetIssues, s02judge.IssueMissingNegative) || out.Passed {
		t.Fatalf("setIssues = %v passed = %v, want missing_negative and not passed", out.SetIssues, out.Passed)
	}
	var negative string
	for _, p := range out.ProposedNewACs {
		if p.Kind == common.AcKindNegative {
			negative = p.Text
		}
	}
	m := proposedRE.FindStringSubmatch(negative)
	if m == nil || m[1] != "5" {
		t.Fatalf("proposed negative AC = %q, want AC-5 (max existing is the proposed AC-4) tagged (proposed)", negative)
	}

	issue := e.issue(t)
	if got := qaLabels(issue.Labels); len(got) != 1 || got[0] != pipeline.LabelNeedsClarification {
		t.Errorf("qa labels = %v, want exactly qa:needs-clarification", got)
	}
	comments, err := e.tracker.ListComments(context.Background(), ticketKey, zeroTime)
	if err != nil || len(comments) != 1 {
		t.Fatalf("comments = %v, err %v, want one kick-back comment", comments, err)
	}
	body := comments[0].Body
	for _, want := range []string{"| AC | Problem | Proposed rewrite |", "missing_negative", "AC-5: (proposed) Given"} {
		if !strings.Contains(body, want) {
			t.Errorf("comment lacks %q:\n%s", want, body)
		}
	}
	if got := e.WorkState(t); got != common.WorkStateWaitingAuthor {
		t.Errorf("work state = %s, want waiting-author", got)
	}
	if n := len(e.Events("com.forgeqa.run.kicked_back")); n != 1 {
		t.Errorf("run.kicked_back events = %d, want 1", n)
	}
	if _, ok := e.Row(common.StageS03); ok {
		t.Error("S03 ran after a kick-back")
	}
}

func autoApplyScenario(t *testing.T, trust int, apply bool) (*env, []common.AcceptanceCriterion) {
	t.Helper()
	acs := []common.AcceptanceCriterion{
		ac(1, common.AcKindHappy, "Given 3 runs, when the list opens, then 3 rows are shown."),
		ac(2, common.AcKindHappy, "The list works correctly."),
		ac(3, common.AcKindNegative, "Given no token, when the list is requested, then 401 is returned."),
		ac(4, common.AcKindEdge, "Given 0 runs, when the list opens, then the empty state is shown quickly."),
		ac(5, common.AcKindEdge, "Given 100 runs, when page size is 100, then one page is returned."),
	}
	m := newMock()
	bad := good()
	bad.Scores.Unambiguous, bad.Verdict = 1, "rewrite"
	bad.Rewrite = "Given 3 runs, when the list opens, then the response is 200 and has 3 items."
	m.byText[acs[1].Text] = bad
	bad2 := bad
	bad2.Scores.Measurable = 1
	bad2.Rewrite = "AC-4: Given 0 runs, when the list opens, then the empty state text No runs yet appears within 1 s at p95."
	m.byText[acs[3].Text] = bad2
	e := run(t, scenario{
		ticket: newTicket(acs...), models: m, desc: "h2. Acceptance criteria\n" + strings.Join([]string{
			"AC-1 (happy): " + acs[0].Text, "AC-2 (happy): " + acs[1].Text, "AC-3 (negative): " + acs[2].Text,
			"AC-4 (edge): " + acs[3].Text, "AC-5 (edge): " + acs[4].Text,
		}, "\n") + "\n\nSome other text with AC-2 mentioned inline.",
		opts: s02judge.Options{AutoApply: func(context.Context, string) (s02judge.AutoApply, error) {
			return s02judge.AutoApply{Rewrites: apply, TrustLevel: trust}, nil
		}},
	})
	return e, acs
}

func TestS02Judge_AC3_autoApplyRewritesOnlyTheFailingACsAndContinues(t *testing.T) {
	e, acs := autoApplyScenario(t, 3, true)
	status, out, _ := e.output(t)
	if status != common.StageStatusOk {
		t.Fatalf("S02 status = %s, want ok (the run continues)", status)
	}
	if got := strings.Join(out.RewritesApplied, ","); got != "AC-2,AC-4" {
		t.Errorf("rewritesApplied = %q, want AC-2,AC-4", got)
	}
	issue := e.issue(t)
	lines := strings.Split(issue.Description, "\n")
	want := []string{
		"h2. Acceptance criteria",
		"AC-1 (happy): " + acs[0].Text,
		"AC-2 (happy): Given 3 runs, when the list opens, then the response is 200 and has 3 items.",
		"AC-3 (negative): " + acs[2].Text,
		"AC-4 (edge): Given 0 runs, when the list opens, then the empty state text No runs yet appears within 1 s at p95.",
		"AC-5 (edge): " + acs[4].Text,
		"",
		"Some other text with AC-2 mentioned inline.",
	}
	if len(lines) != len(want) {
		t.Fatalf("description has %d lines, want %d:\n%s", len(lines), len(want), issue.Description)
	}
	for i := range want {
		if lines[i] != want[i] {
			t.Errorf("line %d = %q, want %q", i, lines[i], want[i])
		}
	}
	if !has(issue.Labels, "qa:ac-rewritten") {
		t.Errorf("labels = %v, want qa:ac-rewritten", issue.Labels)
	}
	if has(issue.Labels, pipeline.LabelNeedsClarification) {
		t.Error("the ticket was kicked back")
	}
	if comments, _ := e.tracker.ListComments(context.Background(), ticketKey, zeroTime); len(comments) != 0 {
		t.Errorf("auto-apply wrote %d comments, want none", len(comments))
	}
	if row, ok := e.Row(common.StageS03); !ok || row.Status != common.StageStatusOk {
		t.Errorf("S03 row = %+v (found %v), want the run to continue to S03", row, ok)
	}
}

func TestS02Judge_AC3_belowTrustL3OrSwitchOffKicksBackAndLeavesTheDescription(t *testing.T) {
	for name, c := range map[string]struct {
		trust int
		apply bool
	}{"trust L2": {2, true}, "switch off": {4, false}} {
		t.Run(name, func(t *testing.T) {
			e, acs := autoApplyScenario(t, c.trust, c.apply)
			status, out, _ := e.output(t)
			if status != common.StageStatusKickedBack || len(out.RewritesApplied) != 0 {
				t.Fatalf("status = %s applied = %v, want kicked_back and nothing applied", status, out.RewritesApplied)
			}
			issue := e.issue(t)
			if !strings.Contains(issue.Description, "AC-2 (happy): "+acs[1].Text) || has(issue.Labels, "qa:ac-rewritten") {
				t.Errorf("description or labels changed: %q %v", issue.Description, issue.Labels)
			}
			if _, ok := e.Row(common.StageS03); ok {
				t.Error("S03 ran after a kick-back")
			}
		})
	}
}

func TestS02Judge_AC3_aSplitVerdictIsNeverAutoAppliedAsASingleRewrite(t *testing.T) {
	acs := []common.AcceptanceCriterion{
		ac(1, common.AcKindHappy, "Given 3 runs, when the list opens, then 3 rows are shown."),
		ac(2, common.AcKindHappy, "Given a token, when the list opens and a run is deleted, then 3 rows are shown and the run is gone."),
		ac(3, common.AcKindNegative, "Given no token, when the list is requested, then 401 is returned."),
		ac(4, common.AcKindEdge, "Given 0 runs, when the list opens, then the empty state is shown."),
	}
	m := newMock()
	split := good()
	split.Scores.Bounded, split.Verdict = 1, "split"
	split.Rewrite = "Given a token, when the list opens, then 3 rows are shown."
	m.byText[acs[1].Text] = split
	e := run(t, scenario{
		ticket: newTicket(acs...), models: m, desc: description(acs...),
		opts: s02judge.Options{AutoApply: func(context.Context, string) (s02judge.AutoApply, error) {
			return s02judge.AutoApply{Rewrites: true, TrustLevel: 5}, nil
		}},
	})
	status, out, _ := e.output(t)
	if len(out.PerAC) < 2 || out.PerAC[1].Verdict != common.AcVerdictSplit {
		t.Fatalf("perAc = %+v, want AC-2 judged split", out.PerAC)
	}
	if status != common.StageStatusKickedBack || len(out.RewritesApplied) != 0 {
		t.Fatalf("status = %s applied = %v, want kicked_back and nothing applied", status, out.RewritesApplied)
	}
	issue := e.issue(t)
	if strings.Contains(issue.Description, split.Rewrite) || has(issue.Labels, "qa:ac-rewritten") {
		t.Errorf("the split AC was rewritten in place: %q %v", issue.Description, issue.Labels)
	}
}

func TestS02Judge_AC3_aSetIssueRewritesCannotFixStillKicksBack(t *testing.T) {
	acs := []common.AcceptanceCriterion{
		ac(1, common.AcKindHappy, "The list works correctly."),
		ac(2, common.AcKindHappy, "Given 3 runs, when the list opens, then 3 rows are shown."),
	}
	m := newMock()
	bad := good()
	bad.Scores.Unambiguous, bad.Verdict, bad.Rewrite = 1, "rewrite", "Given 3 runs, when the list opens, then 200 is returned."
	m.byText[acs[0].Text] = bad
	e := run(t, scenario{
		ticket: newTicket(acs...), models: m, desc: description(acs...),
		opts: s02judge.Options{AutoApply: func(context.Context, string) (s02judge.AutoApply, error) {
			return s02judge.AutoApply{Rewrites: true, TrustLevel: 5}, nil
		}},
	})
	status, out, _ := e.output(t)
	if status != common.StageStatusKickedBack || !has(out.SetIssues, s02judge.IssueMissingNegative) {
		t.Fatalf("status = %s setIssues = %v, want kicked_back with missing_negative", status, out.SetIssues)
	}
	if has(e.issue(t).Labels, "qa:ac-rewritten") {
		t.Error("rewrites were applied although the set still misses a negative AC")
	}
}

// previousPass runs pass 1 of the ticket and returns its S02 row.
func previousPass(t *testing.T, sc scenario) common.StageResult {
	t.Helper()
	e := run(t, sc)
	row, ok := e.Row(common.StageS02)
	if !ok {
		t.Fatal("pass 1 wrote no S02 row")
	}
	return row
}

func seedPreviousPass(row common.StageResult) func(h *pipelinetest.Harness) {
	return func(h *pipelinetest.Harness) {
		const prevID = "01HZZZZZZZZZZZZZZZZZZZZZP1"
		h.Store.AddRun(common.Run{ID: prevID, ProjectID: pipelinetest.ProjectID, TicketRef: ticketKey, Pass: 1, Mode: common.RunModeFresh, Status: common.RunStatusFailed})
		row.RunID = prevID
		h.Store.AddResult(row)
		cur, _ := h.Store.Run(pipelinetest.RunID)
		cur.PreviousRunID = prevID
		h.Store.AddRun(cur)
	}
}

func TestS02Judge_AC4_unchangedACsReuseThePreviousAssessmentWithoutModelCalls(t *testing.T) {
	acs := []common.AcceptanceCriterion{
		ac(1, common.AcKindHappy, "Given 3 runs, when the list opens, then 3 rows are shown."),
		ac(2, common.AcKindHappy, "The list works correctly."),
	}
	m1 := newMock()
	bad := good()
	bad.Scores.Unambiguous, bad.Verdict, bad.Rewrite = 1, "rewrite", "Given 3 runs, when the list opens, then 200 is returned."
	m1.byText[acs[1].Text] = bad
	row := previousPass(t, scenario{ticket: newTicket(acs...), models: m1, desc: description(acs...)})
	if row.Status != common.StageStatusKickedBack || m1.Calls() != 1 {
		t.Fatalf("pass 1: status %s calls %d, want kicked_back after one call", row.Status, m1.Calls())
	}

	m2 := newMock()
	e := run(t, scenario{ticket: newTicket(acs...), models: m2, desc: description(acs...), pass: 2, prepare: seedPreviousPass(row)})
	if got := m2.Calls(); got != 0 {
		t.Errorf("pass 2 made %d model calls, want 0", got)
	}
	status, out, doc := e.output(t)
	if status != common.StageStatusKickedBack {
		t.Fatalf("pass 2 status = %s, want kicked_back with the stored verdicts", status)
	}
	if doc["reusedFromPass"] != float64(1) || len(out.Reused) != 2 {
		t.Errorf("reusedFromPass = %v reused = %v, want 1 and both ACs", doc["reusedFromPass"], out.Reused)
	}
	if out.PerAC[1].Verdict != common.AcVerdictRewrite || out.PerAC[1].Rewrite != "AC-2: Given 3 runs, when the list opens, then 200 is returned." {
		t.Errorf("AC-2 = %+v, want the pass 1 rewrite", out.PerAC[1])
	}
	if !has(out.SetIssues, s02judge.IssueMissingNegative) {
		t.Errorf("setIssues = %v, want missing_negative recomputed", out.SetIssues)
	}
}

func TestS02Judge_AC4_onlyChangedACsAreScoredAgain(t *testing.T) {
	acs := []common.AcceptanceCriterion{
		ac(1, common.AcKindHappy, "Given 3 runs, when the list opens, then 3 rows are shown."),
		ac(2, common.AcKindNegative, "Given no token, when the list is requested, then 401 is returned."),
		ac(3, common.AcKindEdge, "Given 0 runs, when the list opens, then the empty state is shown."),
	}
	row := previousPass(t, scenario{ticket: newTicket(acs...), desc: description(acs...)})
	if row.Status != common.StageStatusOk {
		t.Fatalf("pass 1 status = %s, want ok", row.Status)
	}

	changed := append([]common.AcceptanceCriterion(nil), acs...)
	changed[2] = ac(3, common.AcKindEdge, "Given 0 runs, when the list opens, then the text No runs yet is shown.")
	m2 := newMock()
	e := run(t, scenario{ticket: newTicket(changed...), models: m2, desc: description(changed...), pass: 2, noStore: true, prepare: seedPreviousPass(row)})
	reqs := m2.Requests()
	if len(reqs) != 1 {
		t.Fatalf("pass 2 made %d calls, want 1 for the changed AC", len(reqs))
	}
	var in struct {
		Score []string `json:"score"`
	}
	_ = json.Unmarshal([]byte(reqs[0].Messages[0].Content), &in)
	if len(in.Score) != 1 || in.Score[0] != "AC-3" {
		t.Errorf("scored = %v, want only AC-3", in.Score)
	}
	_, out, _ := e.output(t)
	if len(out.Reused) != 2 || out.ReusedFromPass != 1 {
		t.Errorf("reused = %v from pass %d, want AC-1 and AC-2 from pass 1", out.Reused, out.ReusedFromPass)
	}
}

func TestS02Judge_AC4_anOkRowOfThePreviousPassIsReusedWithoutAStore(t *testing.T) {
	acs := []common.AcceptanceCriterion{
		ac(1, common.AcKindHappy, "Given 3 runs, when the list opens, then 3 rows are shown."),
		ac(2, common.AcKindNegative, "Given no token, when the list is requested, then 401 is returned."),
		ac(3, common.AcKindEdge, "Given 0 runs, when the list opens, then the empty state is shown."),
	}
	row := previousPass(t, scenario{ticket: newTicket(acs...), desc: description(acs...)})
	m2 := newMock()
	e := run(t, scenario{ticket: newTicket(acs...), models: m2, desc: description(acs...), pass: 2, noStore: true, prepare: seedPreviousPass(row)})
	if m2.Calls() != 0 {
		t.Errorf("pass 2 made %d calls, want 0", m2.Calls())
	}
	status, out, _ := e.output(t)
	if status != common.StageStatusOk || out.ReusedFromPass != 1 || !out.Passed {
		t.Errorf("status %s reusedFromPass %d passed %v, want ok, 1, true", status, out.ReusedFromPass, out.Passed)
	}
	if _, ok := e.Row(common.StageS03); !ok {
		t.Error("the run did not continue to S03")
	}
}

func TestS02Judge_AC5_modelFailuresFailTheStage(t *testing.T) {
	acs := []common.AcceptanceCriterion{ac(1, common.AcKindHappy, "Given a, when b, then c.")}
	for name, raw := range map[string]string{
		"not json":       `nope`,
		"missing item":   `{"items":[]}`,
		"score over 5":   `{"items":[{"acId":"AC-1","scores":{"unambiguous":9,"observable":4,"bounded":4,"coverage":4,"measurable":4},"verdict":"ok"}]}`,
		"duplicate item": `{"items":[{"acId":"AC-1","scores":{"unambiguous":4,"observable":4,"bounded":4,"coverage":4,"measurable":4},"verdict":"ok"},{"acId":"AC-1","scores":{"unambiguous":4,"observable":4,"bounded":4,"coverage":4,"measurable":4},"verdict":"ok"}]}`,
	} {
		t.Run(name, func(t *testing.T) {
			m := newMock()
			m.raw = raw
			e := run(t, scenario{ticket: newTicket(acs...), models: m, desc: description(acs...)})
			row, ok := e.Row(common.StageS02)
			if !ok || row.Status != common.StageStatusFail {
				t.Fatalf("S02 row = %+v (found %v), want a failed stage", row, ok)
			}
			if strings.Contains(string(row.Output), "Given a, when b") {
				t.Error("the failure document carries the AC text")
			}
		})
	}
}

func TestS02Judge_AC5_noCountableACsIsKickedBack(t *testing.T) {
	acs := []common.AcceptanceCriterion{ac(1, common.AcKindHappy, "Given a, when b, then c.", "proposed"), ac(2, common.AcKindHappy, "Given d, when e, then f.", "declined")}
	e := run(t, scenario{ticket: newTicket(acs...), desc: description(acs...)})
	status, out, _ := e.output(t)
	if status != common.StageStatusKickedBack || !has(out.SetIssues, s02judge.IssueNoCountableACs) {
		t.Fatalf("status %s setIssues %v, want kicked_back no_countable_acs", status, out.SetIssues)
	}
	if e.models.Calls() != 0 {
		t.Errorf("model calls = %d, want 0", e.models.Calls())
	}
}

func TestS02Judge_AC5_customThresholdsChangeTheOutcome(t *testing.T) {
	acs := []common.AcceptanceCriterion{
		ac(1, common.AcKindHappy, "Given 3 runs, when the list opens, then 3 rows are shown."),
		ac(2, common.AcKindNegative, "Given no token, when the list is requested, then 401 is returned."),
		ac(3, common.AcKindEdge, "Given 0 runs, when the list opens, then the empty state is shown."),
	}
	strict := func(context.Context, string) (common.ACSufficiencyThresholds, error) {
		return common.ACSufficiencyThresholds{Min: 5, Mean: 4.9}, nil
	}
	e := run(t, scenario{ticket: newTicket(acs...), desc: description(acs...), opts: s02judge.Options{Thresholds: strict}})
	status, out, _ := e.output(t)
	if status != common.StageStatusKickedBack || out.Passed {
		t.Errorf("status %s passed %v, want kicked_back under min 5", status, out.Passed)
	}
	body := mustComment(t, e)
	if !strings.Contains(body, "at least 5") || !strings.Contains(body, "at least 4.9") {
		t.Errorf("comment does not show the configured marks:\n%s", body)
	}
	if e2 := run(t, scenario{ticket: newTicket(acs...), desc: description(acs...)}); !outPassed(t, e2) {
		t.Error("the default thresholds 3 and 3.8 must pass a set of 4s")
	}
}

func outPassed(t *testing.T, e *env) bool {
	t.Helper()
	status, out, _ := e.output(t)
	return status == common.StageStatusOk && out.Passed
}

func mustComment(t *testing.T, e *env) string {
	t.Helper()
	comments, err := e.tracker.ListComments(context.Background(), ticketKey, zeroTime)
	if err != nil || len(comments) != 1 {
		t.Fatalf("comments = %v err %v", comments, err)
	}
	return comments[0].Body
}

func TestS02Judge_AC5_meanBelowTheMarkKicksBackEvenWhenEveryDimensionIsAtLeastMin(t *testing.T) {
	acs := []common.AcceptanceCriterion{
		ac(1, common.AcKindHappy, "Given 3 runs, when the list opens, then 3 rows are shown."),
		ac(2, common.AcKindNegative, "Given no token, when the list is requested, then 401 is returned."),
		ac(3, common.AcKindEdge, "Given 0 runs, when the list opens, then the empty state is shown."),
	}
	m := newMock()
	for _, a := range acs {
		m.byText[a.Text] = fixture{Scores: common.AcScores{Unambiguous: 3, Observable: 3, Bounded: 3, Coverage: 3, Measurable: 4}, Verdict: "ok"}
	}
	e := run(t, scenario{ticket: newTicket(acs...), models: m, desc: description(acs...)})
	status, out, _ := e.output(t)
	if status != common.StageStatusKickedBack || !has(out.SetIssues, s02judge.IssueMeanBelowMark) {
		t.Fatalf("status %s setIssues %v, want kicked_back mean_below_threshold", status, out.SetIssues)
	}
	for _, it := range out.PerAC {
		if it.Verdict != common.AcVerdictOK {
			t.Errorf("%s verdict = %s, want ok", it.ACID, it.Verdict)
		}
	}
}

func TestS02Judge_AC5_anInvalidRewriteIsDroppedAndSaidSo(t *testing.T) {
	acs := []common.AcceptanceCriterion{
		ac(1, common.AcKindHappy, "It works."),
		ac(2, common.AcKindNegative, "Given no token, when the list is requested, then 401 is returned."),
		ac(3, common.AcKindEdge, "Given 0 runs, when the list opens, then the empty state is shown."),
	}
	m := newMock()
	bad := good()
	bad.Scores.Observable, bad.Verdict, bad.Rewrite = 1, "rewrite", "Make it work better."
	m.byText[acs[0].Text] = bad
	e := run(t, scenario{ticket: newTicket(acs...), models: m, desc: description(acs...)})
	_, out, _ := e.output(t)
	if out.PerAC[0].Rewrite != "" {
		t.Errorf("rewrite = %q, want it dropped because it is not Given, when, then", out.PerAC[0].Rewrite)
	}
	body := mustComment(t, e)
	if !strings.Contains(body, "| AC-1 |") || !strings.Contains(body, "no valid proposal") {
		t.Errorf("comment must list AC-1 without a proposal:\n%s", body)
	}
}

func TestS02Judge_AC5_proposalKindsAreNormalizedAndDeduplicated(t *testing.T) {
	acs := []common.AcceptanceCriterion{
		ac(1, common.AcKindHappy, "Given 3 runs, when the list opens, then 3 rows are shown."),
		ac(2, common.AcKindNegative, "Given no token, when the list is requested, then 401 is returned."),
		ac(7, common.AcKindEdge, "Given a duplicate, when it is posted, then 409 is returned.", "declined"),
		ac(8, common.AcKindEdge, "Given 0 runs, when the list opens, then the empty state is shown."),
	}
	m := newMock()
	m.proposed = []s02judge.Proposal{
		{Kind: "security", Text: "Given a token of another tenant, when the list is requested, then 404 is returned."},
		{Kind: "a11y", Text: "AC-9 (proposed): Given a keyboard user, when they tab through the list, then every row takes focus once."},
		{Kind: "negative", Text: "Given a token of another tenant, when the list is requested, then 404 is returned."},
		{Kind: "edge", Text: "Given a duplicate, when it is posted, then 409 is returned."},
		{Kind: "unknown", Text: "Given x, when y, then z."},
	}
	e := run(t, scenario{ticket: newTicket(acs...), models: m, desc: description(acs...)})
	_, out, _ := e.output(t)
	if len(out.ProposedNewACs) != 2 {
		t.Fatalf("proposed = %+v, want 2 (security, a11y; duplicates and unknown kinds dropped)", out.ProposedNewACs)
	}
	p0, p1 := out.ProposedNewACs[0], out.ProposedNewACs[1]
	if p0.Kind != common.AcKindNegative || !strings.HasPrefix(p0.Text, "AC-9: (proposed) Given a token") {
		t.Errorf("first proposal = %+v, want a negative numbered AC-9 (declined AC-7 and AC-8 exist)", p0)
	}
	if p1.Kind != common.AcKindNfr || !strings.HasPrefix(p1.Text, "AC-10: (proposed) Given a keyboard user") {
		t.Errorf("second proposal = %+v, want an nfr numbered AC-10 without a doubled tag", p1)
	}
}

func TestS02Judge_AC5_setIssuesFromTheRules(t *testing.T) {
	cases := map[string]struct {
		acs  []common.AcceptanceCriterion
		nfrs []common.NFR
		want []string
	}{
		"happy only": {
			acs:  []common.AcceptanceCriterion{ac(1, common.AcKindHappy, "Given 3 runs, when the list opens, then 3 rows are shown.")},
			want: []string{"missing_negative", "missing_edge"},
		},
		"negative by text": {
			acs: []common.AcceptanceCriterion{
				ac(1, common.AcKindHappy, "Given 3 runs, when the list opens, then 3 rows are shown."),
				ac(2, common.AcKindHappy, "Given an expired token, when the list opens, then 401 is returned."),
				ac(3, common.AcKindHappy, "Given 0 runs, when the list opens, then the empty state is shown."),
			},
		},
		"negative by tag": {
			acs: []common.AcceptanceCriterion{
				ac(1, common.AcKindHappy, "Given 3 runs, when the list opens, then 3 rows are shown."),
				ac(2, common.AcKindHappy, "Given a stranger, when the list opens, then nothing is shown.", "negative"),
				ac(3, common.AcKindEdge, "Given a stranger, when the list opens, then nothing is shown."),
			},
		},
		"nfr without a number": {
			acs: []common.AcceptanceCriterion{
				ac(1, common.AcKindNegative, "Given no token, when the list opens, then 401 is returned."),
				ac(2, common.AcKindEdge, "Given 0 runs, when the list opens, then the empty state is shown."),
				ac(3, common.AcKindNfr, "The list opens fast."),
			},
			want: []string{"nfr_not_measurable"},
		},
		"nfr duration without a percentile": {
			acs: []common.AcceptanceCriterion{
				ac(1, common.AcKindNegative, "Given no token, when the list opens, then 401 is returned."),
				ac(2, common.AcKindEdge, "Given 0 runs, when the list opens, then the empty state is shown."),
			},
			nfrs: []common.NFR{{ID: "NFR-1", Text: "The list opens in under 300 ms."}},
			want: []string{"nfr_not_measurable"},
		},
		"nfr measurable": {
			acs: []common.AcceptanceCriterion{
				ac(1, common.AcKindNegative, "Given no token, when the list opens, then 401 is returned."),
				ac(2, common.AcKindEdge, "Given 0 runs, when the list opens, then the empty state is shown."),
				ac(3, common.AcKindNfr, "Given 100 users, when the list opens, then p95 is under 300 ms."),
			},
			nfrs: []common.NFR{{ID: "NFR-1", Text: "Error rate stays under 1% over 1000 requests."}},
		},
		"vague phrase": {
			acs: []common.AcceptanceCriterion{
				ac(1, common.AcKindNegative, "Given no token, when the list opens, then 401 is returned."),
				ac(2, common.AcKindEdge, "Given 0 runs, when the list opens, then it works correctly."),
			},
			want: []string{"vague_phrase"},
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			tk := newTicket(c.acs...)
			tk.NFRs = c.nfrs
			e := run(t, scenario{ticket: tk, desc: description(c.acs...)})
			_, out, _ := e.output(t)
			if strings.Join(out.SetIssues, ",") != strings.Join(c.want, ",") {
				t.Errorf("setIssues = %v, want %v", out.SetIssues, c.want)
			}
			if len(c.want) == 0 && !out.Passed {
				t.Error("a set without issues of 4s must pass")
			}
		})
	}
}

func TestS02Judge_AC5_theCostOfTheJudgeIsOnTheStageRow(t *testing.T) {
	acs := []common.AcceptanceCriterion{
		ac(1, common.AcKindHappy, "Given 3 runs, when the list opens, then 3 rows are shown."),
		ac(2, common.AcKindNegative, "Given no token, when the list opens, then 401 is returned."),
		ac(3, common.AcKindEdge, "Given 0 runs, when the list opens, then the empty state is shown."),
	}
	e := run(t, scenario{ticket: newTicket(acs...), desc: description(acs...)})
	row, _ := e.Row(common.StageS02)
	if row.CostUsdMicros != 100 {
		t.Errorf("cost = %d, want 100 (one call)", row.CostUsdMicros)
	}
}

func TestS02Judge_AC5_theEmbeddedPromptCarriesTheRubric(t *testing.T) {
	m := newMock()
	acs := []common.AcceptanceCriterion{ac(1, common.AcKindHappy, "Given a, when b, then c.")}
	e := run(t, scenario{ticket: newTicket(acs...), models: m, desc: description(acs...)})
	_ = e
	req := m.Requests()[0]
	for _, want := range []string{"unambiguous", "observable", "bounded", "coverage", "measurable", "proposedNewAcs", "rewrite"} {
		if !strings.Contains(req.System, want) {
			t.Errorf("system prompt lacks %q", want)
		}
	}
	if !strings.HasPrefix(req.System, "---\nname: S02-ac-sufficiency") {
		t.Errorf("system prompt does not start with the S02 front-matter: %.40q", req.System)
	}
}

func TestS02Judge_AC5_newRequiresNothingAndHasTheS02ID(t *testing.T) {
	s, err := s02judge.New(s02judge.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if s.ID() != common.StageS02 {
		t.Errorf("ID = %s", s.ID())
	}
	var _ pipeline.Stage = s
}
