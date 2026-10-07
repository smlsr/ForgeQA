package strategies

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// doNotBudget is large enough that no active do_not entry is ever dropped:
// a veto that does not fit a prompt budget is still a veto.
const doNotBudget = 1 << 20

const approvalRequester = "pkg/lib/strategies"

// Why-not texts recorded on alternatives.
const (
	whyLowerSignal = "lower signal match"
	whyLowerScore  = "lower score"
	whyWeightZero  = "strategy weight 0"
	whyScoreLow    = "score <= 0"
	whyDeprecated  = "deprecated"
)

// ReasonNeedsApproval starts the reason of a selection that waits for a costly_skill approval.
const ReasonNeedsApproval = "needsApproval"

// Result is a selection plus the side effects Select had.
type Result struct {
	Selection common.StrategySelection
	// NeedsApproval is true when the chosen skill costs more than the ceiling
	// and no --allow-costly was given; a costly_skill approval was requested.
	NeedsApproval bool
	// ApprovalID is the id of that approval.
	ApprovalID string
}

type candidate struct {
	skill  common.SkillManifest
	score  float64
	signal float64
	// reasons explain a positive score; whyNot is set when the candidate is out.
	reasons []string
	whyNot  string
	veto    string
}

// Select implements ports.Selector. It is Evaluate without the side-effect report.
func (e *Engine) Select(ctx context.Context, c common.TestCase, facts common.SelectionFacts) (common.StrategySelection, error) {
	r, err := e.Evaluate(ctx, c, facts)
	return r.Selection, err
}

// Evaluate picks the skill for c.
//
// Candidates are the project's skills that prove c.Kind, plus the skills the
// matching strategy pins for that kind. Each candidate is scored from its
// signals, maturity and history, then the first matching strategy, the MEMORY
// do_not vetoes, the environment and the cost ceiling are applied. The highest
// score wins, ties go to the lower skill key. A case no candidate survives is a
// gap: the learner receives a gap proposal and each criterion gets a RISK note.
func (e *Engine) Evaluate(ctx context.Context, c common.TestCase, facts common.SelectionFacts) (Result, error) {
	return e.evaluate(ctx, e.opts.RunID, c, facts)
}

func (e *Engine) evaluate(ctx context.Context, runID string, c common.TestCase, facts common.SelectionFacts) (Result, error) {
	if facts.ProjectID == "" || c.ID == "" {
		return Result{}, fmt.Errorf("%w: select needs a project id and a case id", ports.ErrInvalid)
	}
	skills, err := e.deps.Skills.ForProject(ctx, facts.ProjectID)
	if err != nil {
		return Result{}, fmt.Errorf("strategies: load skills: %w", err)
	}
	in, err := e.deps.Source.Case(ctx, facts.ProjectID, c)
	if err != nil {
		return Result{}, fmt.Errorf("strategies: load case inputs: %w", err)
	}
	cfg, _, err := e.deps.Config.Effective(ctx, facts.ProjectID)
	if err != nil {
		return Result{}, fmt.Errorf("strategies: load config: %w", err)
	}
	all, err := e.deps.Store.ActiveStrategies(ctx, facts.ProjectID)
	if err != nil {
		return Result{}, fmt.Errorf("strategies: load strategies: %w", err)
	}
	entries, err := e.deps.Memory.View(ctx, facts.ProjectID, []common.MemorySection{common.MemorySectionDoNot}, doNotBudget)
	if err != nil {
		return Result{}, fmt.Errorf("strategies: load memory: %w", err)
	}
	doNot := make([]string, 0, len(entries))
	for _, m := range entries {
		doNot = append(doNot, strings.ToLower(m.Body))
	}

	st := firstMatching(all, in)
	ceiling := e.opts.DefaultCostCeiling
	var configured common.CostClass
	if cfg.Skills != nil {
		configured = cfg.Skills.CostCeiling
	}
	if st != nil {
		configured = lowerCeiling(configured, st.CostCeiling)
	}
	if configured != "" {
		ceiling = configured
	}

	set := newSignalSet(c, in, doNot)
	cands, err := e.score(ctx, c, facts, in, set, st, skills)
	if err != nil {
		return Result{}, err
	}
	return e.decide(ctx, runID, c, facts.ProjectID, st, ceiling, cands)
}

func (e *Engine) score(ctx context.Context, c common.TestCase, facts common.SelectionFacts, in CaseInputs, set signalSet, st *common.StrategyBody, skills []common.SkillManifest) ([]candidate, error) {
	ordered := append([]common.SkillManifest(nil), skills...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].Key < ordered[j].Key })

	pinned := map[string]bool{}
	var forbidden, notApplicable bool
	if st != nil {
		for _, p := range st.Pins {
			if p.Kind == c.Kind {
				pinned[p.SkillKey] = true
			}
		}
		for _, k := range st.ForbidKinds {
			forbidden = forbidden || k == c.Kind
		}
	}
	if len(in.ApplicableKinds) > 0 {
		notApplicable = true
		for _, k := range in.ApplicableKinds {
			if k == c.Kind {
				notApplicable = false
			}
		}
	}

	var out []candidate
	for _, m := range ordered {
		if !provesKind(m, c.Kind) && !pinned[m.Key] {
			continue
		}
		cd := candidate{skill: m}
		if pinned[m.Key] {
			cd.reasons = append(cd.reasons, "strategy pin: "+st.Key)
		}
		for _, hit := range set.match(m.Applicability.Signals) {
			w := signalWeight(hit.key)
			cd.score += w
			cd.signal += w
			for _, v := range hit.values {
				cd.reasons = append(cd.reasons, hit.key+": "+v)
			}
		}
		if s := facts.Signals[m.Key]; s > 0 {
			cd.score += s
			cd.signal += s
			cd.reasons = append(cd.reasons, fmt.Sprintf("facts.signal: %s (%+.2f)", m.Key, s))
		}
		if bonus, why := maturityBonus(m.Maturity); why != "" {
			cd.score += bonus
			cd.reasons = append(cd.reasons, fmt.Sprintf("%s (%+.2f)", why, bonus))
		}
		stats, err := e.deps.History.Stats(ctx, facts.ProjectID, m.Key)
		if err != nil {
			return nil, fmt.Errorf("strategies: history of %s: %w", m.Key, err)
		}
		if v, why := historyTerm(stats); why != "" {
			cd.score += v
			cd.reasons = append(cd.reasons, why)
		}
		if p := costPenalty(m.Applicability.CostClass); p > 0 {
			cd.score -= p
			cd.reasons = append(cd.reasons, fmt.Sprintf("cost class %s (%+.2f)", m.Applicability.CostClass, -p))
		}
		weight, weighted := 1.0, false
		if st != nil {
			if w, ok := st.Weights[m.Key]; ok {
				weight, weighted = w, true
			}
		}
		if weighted && weight != 1 {
			cd.score *= weight
			cd.reasons = append(cd.reasons, fmt.Sprintf("strategy %s: weight x%g", st.Key, weight))
		}
		cd.score = round4(cd.score)

		switch {
		case notApplicable:
			cd.whyNot = "kind not applicable: " + string(c.Kind)
		case forbidden:
			cd.whyNot = "strategy forbids kind " + string(c.Kind)
		case m.Maturity == common.MaturityDeprecated:
			cd.whyNot = whyDeprecated
		}
		if cd.whyNot == "" {
			if key, val := vetoes(m, set); key != "" {
				cd.whyNot = key
				cd.veto = fmt.Sprintf("veto %s: %s", key, val)
			}
		}
		if cd.whyNot == "" {
			why, err := e.unmet(ctx, m, in)
			if err != nil {
				return nil, err
			}
			cd.whyNot = why
		}
		if cd.whyNot == "" && weighted && weight == 0 {
			cd.whyNot = whyWeightZero
		}
		if cd.whyNot == "" && cd.score <= 0 {
			cd.whyNot = whyScoreLow
		}
		out = append(out, cd)
	}
	return out, nil
}

func provesKind(m common.SkillManifest, k common.TestKind) bool {
	for _, p := range m.Proves {
		if p == k {
			return true
		}
	}
	return false
}

// unmet returns why the environment cannot run skill m, or "". Secret values
// are resolved only to prove they exist and are dropped at once.
func (e *Engine) unmet(ctx context.Context, m common.SkillManifest, in CaseInputs) (string, error) {
	if missing := missingFrom(m.Requires.Env, in.Capabilities); len(missing) > 0 {
		return "missing capability: " + strings.Join(missing, ", "), nil
	}
	var secrets []string
	for _, ref := range m.Requires.Secrets {
		if _, err := e.deps.Secrets.Resolve(ctx, ref); err != nil {
			if !errors.Is(err, ports.ErrNotFound) {
				return "", fmt.Errorf("strategies: resolve secret %q of %s: %w", ref, m.Key, err)
			}
			secrets = append(secrets, ref)
		}
	}
	if len(secrets) > 0 {
		return "unresolved secret: " + strings.Join(secrets, ", "), nil
	}
	if len(m.Requires.Tools) > 0 {
		have, err := e.deps.Source.ImageTools(ctx, m.Execution.Image)
		if err != nil {
			return "", fmt.Errorf("strategies: tools of image %q: %w", m.Execution.Image, err)
		}
		if missing := missingFrom(m.Requires.Tools, have); len(missing) > 0 {
			return "missing tool: " + strings.Join(missing, ", "), nil
		}
	}
	return "", nil
}

func missingFrom(need, have []string) []string {
	set := make(map[string]bool, len(have))
	for _, h := range have {
		set[h] = true
	}
	var out []string
	for _, n := range need {
		if !set[n] {
			out = append(out, n)
		}
	}
	return out
}

func (e *Engine) decide(ctx context.Context, runID string, c common.TestCase, projectID string, st *common.StrategyBody, ceiling common.CostClass, cands []candidate) (Result, error) {
	var viable []candidate
	var out []candidate
	for _, cd := range cands {
		if cd.whyNot == "" {
			viable = append(viable, cd)
		} else {
			out = append(out, cd)
		}
	}
	sort.SliceStable(viable, func(i, j int) bool {
		if viable[i].score != viable[j].score {
			return viable[i].score > viable[j].score
		}
		return viable[i].skill.Key < viable[j].skill.Key
	})

	sel := common.StrategySelection{CaseID: c.ID}
	if st != nil {
		sel.StrategyKey = st.Key
	}
	if len(viable) == 0 {
		return e.gap(ctx, c, projectID, st, sel, out)
	}

	win := viable[0]
	sel.SkillKey = win.skill.Key
	sel.Score = win.score
	sel.Reasons = append([]string(nil), win.reasons...)
	for _, cd := range viable[1:] {
		why := whyLowerScore
		if cd.signal < win.signal {
			why = whyLowerSignal
		}
		sel.Alternatives = append(sel.Alternatives, common.StrategyAlternative{SkillKey: cd.skill.Key, Score: cd.score, WhyNot: why})
	}
	for _, cd := range out {
		sel.Alternatives = append(sel.Alternatives, common.StrategyAlternative{SkillKey: cd.skill.Key, Score: cd.score, WhyNot: cd.whyNot})
	}

	res := Result{Selection: sel}
	cost := win.skill.Applicability.CostClass
	if costRank(cost) > costRank(ceiling) && !e.opts.AllowCostly {
		payload, err := json.Marshal(map[string]string{"caseId": c.ID, "skillKey": win.skill.Key, "costClass": string(cost), "ceiling": string(ceiling)})
		if err != nil {
			return Result{}, fmt.Errorf("strategies: encode approval payload: %w", err)
		}
		ap, err := e.deps.Approvals.Request(ctx, common.ApprovalRequest{
			ProjectID: projectID, RunID: runID, Kind: common.ApprovalKindCostlySkill,
			Subject: win.skill.Key, Payload: payload, RequestedBy: approvalRequester,
		})
		if err != nil {
			return Result{}, fmt.Errorf("strategies: request costly_skill approval for %s: %w", win.skill.Key, err)
		}
		res.NeedsApproval = true
		res.ApprovalID = ap.ID
		res.Selection.Reasons = append(res.Selection.Reasons, fmt.Sprintf("%s: costly_skill %s (cost %s above ceiling %s)", ReasonNeedsApproval, win.skill.Key, cost, ceiling))
	}
	return res, nil
}

func (e *Engine) gap(ctx context.Context, c common.TestCase, projectID string, st *common.StrategyBody, sel common.StrategySelection, out []candidate) (Result, error) {
	sel.Gap = true
	sel.Reasons = []string{fmt.Sprintf("gap: no skill fits %s case %s", c.Kind, c.ID)}
	for _, cd := range out {
		if cd.veto != "" {
			sel.Reasons = append(sel.Reasons, cd.veto)
		}
		sel.Alternatives = append(sel.Alternatives, common.StrategyAlternative{SkillKey: cd.skill.Key, Score: cd.score, WhyNot: cd.whyNot})
	}
	if st != nil {
		for _, k := range st.RequireKinds {
			if k == c.Kind {
				sel.Reasons = append(sel.Reasons, fmt.Sprintf("strategy %s requires kind %s", st.Key, k))
			}
		}
	}
	err := e.deps.Learner.ProposeGap(ctx, Gap{
		ProjectID: projectID, CaseID: c.ID, ACIDs: append([]string(nil), c.ACIDs...), Kind: c.Kind,
		Reasons: append([]string(nil), sel.Reasons...), Alternatives: append([]common.StrategyAlternative(nil), sel.Alternatives...),
	})
	if err != nil {
		return Result{}, fmt.Errorf("strategies: propose gap for case %s: %w", c.ID, err)
	}
	note := fmt.Sprintf("RISK: no skill fits %s case %s", c.Kind, c.ID)
	for _, ac := range c.ACIDs {
		if err := e.deps.Risks.NoteRisk(ctx, projectID, ac, note); err != nil {
			return Result{}, fmt.Errorf("strategies: risk note on %s: %w", ac, err)
		}
	}
	return Result{Selection: sel}, nil
}

// Plan selects a skill for every case, in order, saves the selections of the
// run to qa_strategy_selections and writes the bundle file 06-strategy-selection.json.
func (e *Engine) Plan(ctx context.Context, runID, projectID string, cases []common.TestCase) ([]Result, error) {
	if runID == "" || projectID == "" {
		return nil, fmt.Errorf("%w: plan needs a run id and a project id", ports.ErrInvalid)
	}
	if e.deps.Bundle == nil {
		return nil, fmt.Errorf("%w: strategies.Deps.Bundle is required by Plan", ports.ErrInvalid)
	}
	results := make([]Result, 0, len(cases))
	selections := make([]common.StrategySelection, 0, len(cases))
	for _, c := range cases {
		r, err := e.evaluate(ctx, runID, c, common.SelectionFacts{ProjectID: projectID})
		if err != nil {
			return nil, err
		}
		results = append(results, r)
		selections = append(selections, r.Selection)
	}
	if err := e.deps.Store.SaveSelections(ctx, projectID, runID, selections); err != nil {
		return nil, fmt.Errorf("strategies: save selections: %w", err)
	}
	body, err := json.Marshal(selections)
	if err != nil {
		return nil, fmt.Errorf("strategies: encode selections: %w", err)
	}
	if _, err := e.deps.Bundle.PutStage(ctx, runID, BundleStageName, body); err != nil {
		return nil, fmt.Errorf("strategies: write %s: %w", BundleStageName, err)
	}
	return results, nil
}
