package s02judge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"text/template"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline"
	acrewrites "bitbucket.org/ttec-digital-ip/hos-forgeqa/templates/comments/ac-rewrites"
)

// Tracker labels S02 writes. qa:needs-clarification is written by pipeline.KickBack.
const (
	LabelACRewritten = "qa:ac-rewritten"
	// MinTrustLevel is the project trust level from which rewrites are applied.
	MinTrustLevel = 3
	// KickBackReason is the reason of a kicked-back S02 run.
	KickBackReason = "ac_sufficiency"
)

// AutoApply says whether S02 may edit the ticket description itself.
type AutoApply struct {
	// Rewrites is acSufficiency.autoApplyRewrites.
	Rewrites bool
	// TrustLevel is the project trust level, 0 to 5.
	TrustLevel int
}

// Options wire the stage. All are optional.
type Options struct {
	// Judge scores the ACs. Nil builds a ModelJudge over the run's Models port.
	Judge Judge
	// Thresholds returns thresholds.acSufficiency of a project. Nil, or a zero
	// result, uses the defaults 3 and 3.8.
	Thresholds func(ctx context.Context, projectID string) (common.ACSufficiencyThresholds, error)
	// AutoApply returns the auto-apply switch and trust level of a project. Nil
	// never applies.
	AutoApply func(ctx context.Context, projectID string) (AutoApply, error)
	// Store reads the previous pass, kicked-back rows included, so a ticket that
	// was kicked back reuses its assessments. Nil reads only ok rows through the
	// RunContext.
	Store pipeline.Store
	// ACRegex is the shape of a written AC line. Nil uses DefaultACRegex.
	ACRegex *regexp.Regexp
}

// Stage is stage S02. It implements pipeline.Stage.
type Stage struct {
	opts Options
	tmpl *template.Template
}

var _ pipeline.Stage = (*Stage)(nil)

// New returns the S02 stage.
func New(opts Options) (*Stage, error) {
	if opts.ACRegex == nil {
		opts.ACRegex = DefaultACRegex
	}
	tmpl, err := template.New("ac-rewrites").Parse(acrewrites.Template)
	if err != nil {
		return nil, fmt.Errorf("s02judge: comment template: %w", err)
	}
	return &Stage{opts: opts, tmpl: tmpl}, nil
}

// ID implements pipeline.Stage.
func (*Stage) ID() common.StageID { return common.StageS02 }

// Cached is the stored assessment of one AC text, keyed by textHash in Output.Assessments.
// Rewrite is the body without the AC-n prefix, so it survives a renumbering.
type Cached struct {
	Scores  common.AcScores `json:"scores"`
	Verdict string          `json:"verdict"`
	Rewrite string          `json:"rewrite,omitempty"`
	Reasons []string        `json:"reasons,omitempty"`
}

// Output is the S02 stage document: common.AcAssessment plus what pass N+1 needs.
type Output struct {
	Passed         bool                      `json:"passed"`
	Mean           float64                   `json:"mean,omitempty"`
	PerAC          []common.AcAssessmentItem `json:"perAc,omitempty"`
	ProposedNewACs []common.ProposedAC       `json:"proposedNewAcs,omitempty"`
	SetIssues      []string                  `json:"setIssues,omitempty"`
	// ReusedFromPass is the pass whose assessments were reused, 0 when every AC was scored.
	ReusedFromPass int `json:"reusedFromPass,omitempty"`
	// Reused lists the ACs whose assessment was reused.
	Reused []string `json:"reused,omitempty"`
	// RewritesApplied lists the ACs whose line was rewritten in the description.
	RewritesApplied []string `json:"rewritesApplied,omitempty"`
	// Assessments is the stored assessment of every countable AC by textHash.
	Assessments map[string]Cached `json:"assessments,omitempty"`
}

// Run implements pipeline.Stage. A set that does not pass is kicked back with
// the rewrite table, or, when auto-apply is on and the rewrites alone repair
// the set, edited in place and the run continues.
func (s *Stage) Run(ctx context.Context, rc *pipeline.RunContext) (pipeline.StageOutput, error) {
	run := rc.Run
	if rc.Ticket == nil {
		return pipeline.StageOutput{}, fmt.Errorf("s02judge: run %s has no normalized ticket", run.ID)
	}
	th, err := s.thresholds(ctx, run.ProjectID)
	if err != nil {
		return pipeline.StageOutput{}, err
	}
	acs := countableACs(rc.Ticket.AcceptanceCriteria)
	if len(acs) == 0 {
		out := Output{SetIssues: []string{IssueNoCountableACs}}
		return s.kickBack(ctx, rc, out, Thresholds{}, 0)
	}

	prior, priorPass, err := s.prior(ctx, rc)
	if err != nil {
		return pipeline.StageOutput{}, err
	}
	fresh, reusedIDs := splitFresh(acs, prior)

	var cost int64
	var proposals []Proposal
	scored := map[string]common.AcAssessmentItem{}
	if len(fresh) > 0 {
		answers, c, err := s.judge(ctx, rc, acs, fresh)
		cost = c
		if err != nil {
			return pipeline.StageOutput{}, err
		}
		for _, a := range answers {
			for _, it := range a.Items {
				scored[it.ACID] = it
			}
			proposals = append(proposals, a.Proposed...)
		}
	} else {
		proposals = priorProposals(prior)
	}

	items, assessments := s.assemble(acs, scored, prior, rc.Ticket, th)
	sc := checkSet(acs, rc.Ticket.NFRs)
	items, issues := s.applySet(items, sc, th)

	out := Output{PerAC: items, Mean: meanOf(items), SetIssues: issues, Assessments: assessments}
	out.Passed = len(issues) == 0 && Passes(items, th)
	if len(reusedIDs) > 0 {
		out.ReusedFromPass, out.Reused = priorPass, reusedIDs
	}
	if !out.Passed && len(issues) == 0 && failingItems(items) == nil {
		out.SetIssues = append(out.SetIssues, IssueMeanBelowMark)
	}
	out.ProposedNewACs = s.propose(rc.Ticket, proposals, sc)

	if out.Passed {
		return pipeline.StageOutput{Output: out, CostUSDMicros: cost}, nil
	}
	if applied, err := s.autoApply(ctx, rc, &out); err != nil {
		return pipeline.StageOutput{}, err
	} else if applied {
		return pipeline.StageOutput{Output: out, CostUSDMicros: cost}, nil
	}
	return s.kickBack(ctx, rc, out, th, cost)
}

func (s *Stage) thresholds(ctx context.Context, projectID string) (Thresholds, error) {
	if s.opts.Thresholds == nil {
		return Thresholds{}.orDefault(), nil
	}
	th, err := s.opts.Thresholds(ctx, projectID)
	if err != nil {
		return Thresholds{}, fmt.Errorf("s02judge: thresholds: %w", err)
	}
	return Thresholds(th).orDefault(), nil
}

func countableACs(all []common.AcceptanceCriterion) []common.AcceptanceCriterion {
	var out []common.AcceptanceCriterion
	for _, ac := range all {
		if countable(ac) {
			out = append(out, ac)
		}
	}
	return out
}

// prior returns the assessments stored by the previous pass and its number. A
// run re-entering S02 reads its own row first, like RunContext.Output.
func (s *Stage) prior(ctx context.Context, rc *pipeline.RunContext) (*Output, int, error) {
	pass := rc.Run.Pass
	if rc.Prev != nil {
		pass = rc.Prev.Pass
	}
	if rc.Prev != nil && s.opts.Store != nil {
		rows, err := s.opts.Store.StageResults(ctx, rc.Run.ProjectID, rc.Prev.ID)
		if err != nil {
			return nil, 0, fmt.Errorf("s02judge: previous pass: %w", err)
		}
		for _, row := range rows {
			if row.Stage != common.StageS02 || (row.Status != common.StageStatusOk && row.Status != common.StageStatusKickedBack) {
				continue
			}
			return decodePrior(row.Output, pass)
		}
		return nil, pass, nil
	}
	raw, ok := rc.Output(common.StageS02)
	if !ok {
		return nil, pass, nil
	}
	return decodePrior(raw, pass)
}

func decodePrior(raw json.RawMessage, pass int) (*Output, int, error) {
	var o Output
	if err := json.Unmarshal(raw, &o); err != nil {
		return nil, 0, fmt.Errorf("s02judge: decode previous assessment: %w", err)
	}
	return &o, pass, nil
}

// splitFresh separates the ACs that need a model call from those whose text has a stored assessment.
func splitFresh(acs []common.AcceptanceCriterion, prior *Output) (fresh []common.AcceptanceCriterion, reused []string) {
	for _, ac := range acs {
		if prior != nil {
			if _, ok := prior.Assessments[textHash(ac.Text)]; ok {
				reused = append(reused, ac.ID)
				continue
			}
		}
		fresh = append(fresh, ac)
	}
	return fresh, reused
}

func priorProposals(prior *Output) []Proposal {
	if prior == nil {
		return nil
	}
	var out []Proposal
	for _, p := range prior.ProposedNewACs {
		out = append(out, Proposal{Kind: string(p.Kind), Text: bodyOf(proposedPrefix.ReplaceAllString(bodyOf(p.Text), ""))})
	}
	return out
}

// judge scores the fresh ACs in batches of BatchSize, each call reading the whole set.
func (s *Stage) judge(ctx context.Context, rc *pipeline.RunContext, set, fresh []common.AcceptanceCriterion) ([]JudgeAnswer, int64, error) {
	j := s.opts.Judge
	if j == nil {
		j = ModelJudge{Models: rc.Adapters.Models}
	}
	cands := make([]Candidate, len(set))
	for i, ac := range set {
		cands[i] = Candidate{ID: ac.ID, Kind: kindOf(ac), Text: ac.Text}
	}
	var (
		answers []JudgeAnswer
		cost    int64
	)
	for start := 0; start < len(fresh); start += BatchSize {
		end := min(start+BatchSize, len(fresh))
		ids := make([]string, 0, end-start)
		for _, ac := range fresh[start:end] {
			ids = append(ids, ac.ID)
		}
		ans, c, err := j.Judge(ctx, JudgeRequest{
			RunID: rc.Run.ID, Summary: rc.Ticket.Summary, Layer: string(rc.Ticket.Layer), NFRs: rc.Ticket.NFRs, Set: cands, Score: ids,
		})
		cost += c
		if err != nil {
			return nil, cost, err
		}
		answers = append(answers, ans)
	}
	return answers, cost, nil
}

// assemble builds one item per AC from the fresh answers and the stored assessments,
// and the assessments to store for the next pass. The set-level coverage score
// is the lowest the judge gave in this pass (or the stored ones when nothing was scored).
func (s *Stage) assemble(acs []common.AcceptanceCriterion, scored map[string]common.AcAssessmentItem, prior *Output, t *common.Ticket, th Thresholds) ([]common.AcAssessmentItem, map[string]Cached) {
	coverage := 5
	if len(scored) > 0 {
		for _, it := range scored {
			coverage = min(coverage, it.Scores.Coverage)
		}
	} else if prior != nil {
		for _, ac := range acs {
			if c, ok := prior.Assessments[textHash(ac.Text)]; ok {
				coverage = min(coverage, c.Scores.Coverage)
			}
		}
	}
	items := make([]common.AcAssessmentItem, 0, len(acs))
	store := make(map[string]Cached, len(acs))
	for _, ac := range acs {
		var c Cached
		if it, ok := scored[ac.ID]; ok {
			c = Cached{Scores: clampScores(it.Scores), Verdict: it.Verdict, Rewrite: bodyOf(it.Rewrite), Reasons: it.Reasons}
		} else {
			c = prior.Assessments[textHash(ac.Text)]
		}
		store[textHash(ac.Text)] = c

		it := common.AcAssessmentItem{ACID: ac.ID, Scores: c.Scores, Reasons: append([]string(nil), c.Reasons...)}
		it.Scores.Coverage = coverage
		if vaguePhrase.MatchString(ac.Text) && it.Scores.Unambiguous > vagueCap {
			it.Scores.Unambiguous = vagueCap
			it.Reasons = append(it.Reasons, "unambiguous: the text says \""+vaguePhrase.FindString(ac.Text)+"\"; state the observable result")
		}
		it.Verdict = verdictOf(it.Scores, c.Verdict, th)
		if it.Verdict != common.AcVerdictOK {
			it.Rewrite = s.validRewrite(ac.ID, c.Rewrite)
			if it.Rewrite == "" {
				it.Reasons = append(it.Reasons, "no valid rewrite was proposed; rewrite it by hand as Given, when, then")
			}
		}
		items = append(items, it)
	}
	return items, store
}

func clampScores(s common.AcScores) common.AcScores {
	return common.AcScores{
		Unambiguous: clamp(s.Unambiguous), Observable: clamp(s.Observable), Bounded: clamp(s.Bounded),
		Coverage: clamp(s.Coverage), Measurable: clamp(s.Measurable),
	}
}

// itemFailing names the dimensions of an AC's own scores below min. Coverage is
// a property of the set and is judged in applySet.
func itemFailing(s common.AcScores, min float64) []string {
	var out []string
	for _, d := range failing(s, min) {
		if d != "coverage" {
			out = append(out, d)
		}
	}
	return out
}

// verdictOf is ok when every AC-level dimension reaches the minimum, split when
// the judge said split and the AC is not bounded, else rewrite.
func verdictOf(s common.AcScores, judged string, th Thresholds) string {
	f := itemFailing(s, th.Min)
	switch {
	case len(f) == 0:
		return common.AcVerdictOK
	case judged == common.AcVerdictSplit && float64(s.Bounded) < th.Min:
		return common.AcVerdictSplit
	}
	return common.AcVerdictRewrite
}

// validRewrite returns the paste-ready line of a rewrite body, or "" when it
// does not match the AC regex.
func (s *Stage) validRewrite(id, body string) string {
	if strings.TrimSpace(body) == "" {
		return ""
	}
	line := rewriteLine(id, body)
	if !s.opts.ACRegex.MatchString(line) {
		return ""
	}
	return line
}

func failingItems(items []common.AcAssessmentItem) []common.AcAssessmentItem {
	var out []common.AcAssessmentItem
	for _, it := range items {
		if it.Verdict != common.AcVerdictOK {
			out = append(out, it)
		}
	}
	return out
}

// applySet adds the set-level issues (a vague phrase only when its AC has no valid rewrite) and caps the coverage score of a set that
// misses a negative or edge case, so the pass rule fails for the same reason.
func (s *Stage) applySet(items []common.AcAssessmentItem, sc setCheck, th Thresholds) ([]common.AcAssessmentItem, []string) {
	issues := append([]string(nil), sc.issues...)
	vagueUnfixed := false
	for i := range items {
		if sc.needNeg || sc.needEdge {
			items[i].Scores.Coverage = min(items[i].Scores.Coverage, missingCoverageCeiling)
		}
		if sc.vagueACs[items[i].ACID] && items[i].Rewrite == "" {
			vagueUnfixed = true
		}
	}
	if vagueUnfixed {
		issues = append(issues, IssueVaguePhrase)
	}
	if len(items) > 0 && float64(items[0].Scores.Coverage) < th.Min && !sc.needNeg && !sc.needEdge {
		issues = append(issues, "coverage_below_threshold")
	}
	return items, issues
}

// propose turns the judge's proposals into numbered "(proposed)" criteria. The
// numbers continue from the highest AC of the ticket, proposed and declined
// included. A set missing a negative or edge case gets a template criterion
// when the judge proposed none of that kind. A proposal that repeats an AC of the
// ticket is dropped.
func (s *Stage) propose(t *common.Ticket, proposals []Proposal, sc setCheck) []common.ProposedAC {
	existing := map[string]bool{}
	for _, ac := range t.AcceptanceCriteria {
		existing[normalize(ac.Text)] = true
	}
	type entry struct {
		kind common.AcKind
		body string
	}
	var list []entry
	have := map[common.AcKind]bool{}
	add := func(kind common.AcKind, body string) {
		body = strings.TrimSpace(proposedPrefix.ReplaceAllString(bodyOf(body), ""))
		key := normalize(body)
		if body == "" || existing[key] || len(list) >= maxProposedNewACs {
			return
		}
		existing[key] = true
		have[kind] = true
		list = append(list, entry{kind, body})
	}
	for _, p := range proposals {
		if kind, ok := normalizeKind(p.Kind); ok {
			add(kind, p.Text)
		}
	}
	if sc.needNeg && !have[common.AcKindNegative] {
		add(common.AcKindNegative, fmt.Sprintf("Given the input for %q is invalid or missing, when it is submitted, then the request is rejected with a specific error message and nothing is changed.", t.Summary))
	}
	if sc.needEdge && !have[common.AcKindEdge] {
		add(common.AcKindEdge, fmt.Sprintf("Given the input for %q is empty or at its documented minimum or maximum size, when it is submitted, then the documented limit behaviour is returned and no data is lost.", t.Summary))
	}
	next := nextACNumber(t.AcceptanceCriteria)
	out := make([]common.ProposedAC, 0, len(list))
	for i, e := range list {
		out = append(out, common.ProposedAC{Kind: e.kind, Text: proposedLine(next+i, e.body)})
	}
	return out
}

func normalize(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }

// autoApply rewrites the failing AC lines in the description when the project
// allows it and the rewrites alone repair the set. It reports whether it did.
func (s *Stage) autoApply(ctx context.Context, rc *pipeline.RunContext, out *Output) (bool, error) {
	if s.opts.AutoApply == nil || rc.Adapters.Tracker == nil {
		return false, nil
	}
	pol, err := s.opts.AutoApply(ctx, rc.Run.ProjectID)
	if err != nil {
		return false, fmt.Errorf("s02judge: auto-apply policy: %w", err)
	}
	if !pol.Rewrites || pol.TrustLevel < MinTrustLevel || len(out.SetIssues) > 0 {
		return false, nil
	}
	bad := failingItems(out.PerAC)
	if len(bad) == 0 {
		return false, nil
	}
	rewrites := map[int]string{}
	for _, it := range bad {
		if it.Rewrite == "" || it.Verdict == common.AcVerdictSplit {
			return false, nil
		}
		rewrites[acNumberOfID(it.ACID)] = bodyOf(it.Rewrite)
	}
	tr := rc.Adapters.Tracker
	issue, err := tr.GetIssue(ctx, rc.Run.TicketRef)
	if err != nil {
		return false, fmt.Errorf("s02judge: read description: %w", err)
	}
	desc, replaced := replaceACLines(issue.Description, rewrites)
	if len(replaced) != len(rewrites) {
		rc.Logger.Warn().Int("failing", len(rewrites)).Int("found", len(replaced)).Msg("s02 auto-apply skipped: AC lines not found in the description")
		return false, nil
	}
	if err := tr.UpdateDescription(ctx, rc.Run.TicketRef, desc); err != nil {
		return false, fmt.Errorf("s02judge: update description: %w", err)
	}
	if err := tr.SetLabels(ctx, rc.Run.TicketRef, []string{LabelACRewritten}, nil); err != nil {
		return false, fmt.Errorf("s02judge: label %s: %w", LabelACRewritten, err)
	}
	for _, it := range bad {
		out.RewritesApplied = append(out.RewritesApplied, it.ACID)
	}
	for i, ac := range rc.Ticket.AcceptanceCriteria {
		if body, ok := rewrites[acNumber(ac)]; ok && countable(ac) {
			rc.Ticket.AcceptanceCriteria[i].Text = body
			rc.Ticket.AcceptanceCriteria[i].Raw = ""
		}
	}
	rc.Logger.Info().Strs("acs", out.RewritesApplied).Msg("s02 rewrites applied to the description")
	return true, nil
}

func acNumberOfID(id string) int {
	return acNumber(common.AcceptanceCriterion{ID: id})
}

var acDescriptionLine = regexp.MustCompile(`^(\s*(?:[-*+]\s+)?AC-(\d+)\b(?:\s*\([^)]*\))*(?:\s*\[[^\]]*\])?\s*[:.]?\s*)(.*)$`)

// replaceACLines swaps the body of the lines of the given AC numbers and keeps
// the prefix (bullet, number, tags, colon) so no AC is renumbered. A line of
// proposed or declined AC is never touched. It returns the new text and the
// numbers it replaced.
func replaceACLines(desc string, bodies map[int]string) (string, []int) {
	lines := strings.Split(desc, "\n")
	var done []int
	seen := map[int]bool{}
	for i, line := range lines {
		m := acDescriptionLine.FindStringSubmatch(line)
		if m == nil || strings.Contains(strings.ToLower(m[1]), "("+proposedTag+")") || strings.Contains(strings.ToLower(m[1]), "("+declinedTag+")") {
			continue
		}
		var n int
		if _, err := fmt.Sscanf(m[2], "%d", &n); err != nil {
			continue
		}
		body, ok := bodies[n]
		if !ok || seen[n] {
			continue
		}
		seen[n] = true
		prefix := m[1]
		if !strings.ContainsAny(prefix, ":.") {
			prefix = strings.TrimRight(prefix, " ") + ": "
		}
		lines[i] = prefix + body
		done = append(done, n)
	}
	return strings.Join(lines, "\n"), done
}

// kickBack renders the comment and hands the run back to its author.
func (s *Stage) kickBack(ctx context.Context, rc *pipeline.RunContext, out Output, th Thresholds, cost int64) (pipeline.StageOutput, error) {
	th = th.orDefault()
	body, err := s.renderComment(out, th)
	if err != nil {
		return pipeline.StageOutput{}, err
	}
	var missing []string
	for _, it := range failingItems(out.PerAC) {
		missing = append(missing, it.ACID)
	}
	missing = append(missing, out.SetIssues...)
	res, err := pipeline.KickBack(ctx, rc, KickBackReason, body, missing...)
	if err != nil {
		return pipeline.StageOutput{}, err
	}
	res.CostUSDMicros = cost
	res.Output, err = withReason(out, KickBackReason, missing)
	return res, err
}

// withReason is the stage document of a kicked-back run: the assessment, so the
// next pass can reuse it, plus the reason and missing keys KickBack writes.
func withReason(out Output, reason string, missing []string) (map[string]any, error) {
	raw, err := json.Marshal(out)
	if err != nil {
		return nil, fmt.Errorf("s02judge: encode output: %w", err)
	}
	doc := map[string]any{}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, errors.Join(errors.New("s02judge: re-decode output"), err)
	}
	if missing == nil {
		missing = []string{}
	}
	doc["reason"], doc["missing"] = reason, missing
	return doc, nil
}
