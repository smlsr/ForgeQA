package s06plan

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/pipeline"
)

// finish turns the planner's answer into the plan: priorities and
// environments are defaulted, the S05 decisions are copied onto the cases, the
// selector picks every skill, and the traceability matrix, exit criteria and
// estimates are computed.
func (s *Stage) finish(ctx context.Context, rc *pipeline.RunContext, g *gathered, gen generated) (Output, error) {
	selector := s.selector(rc)
	if selector == nil {
		return Output{}, fmt.Errorf("s06plan: the selector port is required")
	}
	p := gen.plan
	byAC := map[string]common.CoverageEntry{}
	for _, e := range g.inventory.Coverage.Entries {
		byAC[e.ACID] = e
	}
	defaultEnv := ""
	if len(g.envNames) > 0 {
		defaultEnv = g.envNames[0]
	}
	if te := rc.Ticket.Environment; te != nil && te.Name != "" {
		defaultEnv = te.Name
	}

	out := Output{Thresholds: g.thresh}
	cases := make([]common.TestCase, 0, len(p.Cases))
	for _, c := range p.Cases {
		c.SkillKey = ""
		if !c.Priority.Valid() {
			c.Priority = common.CasePriorityP2
		}
		if c.Environment == "" {
			c.Environment = defaultEnv
		}
		applyCoverage(&c, byAC)
		cases = append(cases, c)
	}

	for i := range cases {
		c := &cases[i]
		sel, err := selector.Select(ctx, *c, common.SelectionFacts{ProjectID: rc.Run.ProjectID})
		if err != nil {
			return Output{}, fmt.Errorf("s06plan: select skill for case %s: %w", c.ID, err)
		}
		if sel.CaseID == "" {
			sel.CaseID = c.ID
		}
		if sel.Gap || sel.SkillKey == "" {
			sel.Gap = true
			for _, ac := range c.ACIDs {
				out.Risks = append(out.Risks, fmt.Sprintf("RISK: no skill fits case %s of %s (selection gap); it is not executed until a strategy is accepted", c.ID, ac))
			}
		} else {
			c.SkillKey = sel.SkillKey
		}
		out.Selections = append(out.Selections, sel)
	}

	out.Plan = common.TestPlan{
		Cases:        cases,
		Regression:   slices.Clone(g.inventory.Regression.Tests),
		Environments: planEnvironments(p, cases, g.envNames),
		Data:         planData(p, cases),
		RTM:          buildRTM(g.in.ids(), cases),
	}
	out.Plan.ExitCriteria = exitCriteria(p.ExitCriteria, g)
	for _, e := range out.Plan.RTM {
		if len(e.CaseIDs) == 0 {
			out.RTMIncomplete = append(out.RTMIncomplete, e.ACID)
			out.Risks = append(out.Risks, fmt.Sprintf("RISK: %s has no case in the plan after regeneration (rtmIncomplete); nothing proves it", e.ACID))
		}
	}
	out.Risks = append(out.Risks, p.Risks...)
	for _, d := range g.in.Applicability {
		if !d.Applicable {
			out.NotApplicable = append(out.NotApplicable, fmt.Sprintf("%s: not applicable — %s", d.Kind, reasonOf(d)))
		}
	}
	est, authoring, err := s.estimate(ctx, rc.Run.ProjectID, cases)
	if err != nil {
		return Output{}, err
	}
	out.Plan.Estimates, out.AuthoringMinutes = est, authoring
	return out, nil
}

// applyCoverage copies the S05 decision of the case's criteria onto the case.
// Amend beats new beats reuse: a case that mixes them still has work to do.
func applyCoverage(c *common.TestCase, byAC map[string]common.CoverageEntry) {
	var entries []common.CoverageEntry
	for _, id := range c.ACIDs {
		if e, ok := byAC[id]; ok && (e.Decision == common.DecisionReuse || e.Decision == common.DecisionAmend || e.Decision == common.DecisionNew) {
			entries = append(entries, e)
		}
	}
	c.ReuseOf, c.Path = "", ""
	if len(entries) == 0 {
		if !c.Decision.Valid() || c.Decision == common.DecisionSkip {
			c.Decision = common.DecisionNew
		}
		return
	}
	decision := common.DecisionReuse
	for _, want := range []common.SkillDecision{common.DecisionAmend, common.DecisionNew} {
		if slices.ContainsFunc(entries, func(e common.CoverageEntry) bool { return e.Decision == want }) {
			decision = want
			break
		}
	}
	c.Decision = decision
	if decision == common.DecisionNew {
		return
	}
	for _, e := range entries {
		if e.Decision == decision && (e.AssetID != "" || e.Path != "") {
			c.ReuseOf, c.Path = e.AssetID, e.Path
			return
		}
	}
}

func planEnvironments(p planned, cases []common.TestCase, known []string) []string {
	var out []string
	add := func(name string) {
		if name != "" && !slices.Contains(out, name) && (len(known) == 0 || slices.Contains(known, name)) {
			out = append(out, name)
		}
	}
	for _, e := range p.Environments {
		add(e)
	}
	for _, c := range cases {
		add(c.Environment)
	}
	return out
}

func planData(p planned, cases []common.TestCase) []string {
	var out []string
	add := func(d string) {
		if d = strings.TrimSpace(d); d != "" && !slices.Contains(out, d) {
			out = append(out, d)
		}
	}
	for _, d := range p.Data {
		add(d)
	}
	for _, c := range cases {
		add(c.Data)
	}
	return out
}

// buildRTM maps every criterion and NFR to the cases that prove it, in case order.
func buildRTM(ids []string, cases []common.TestCase) []common.RTMEntry {
	out := make([]common.RTMEntry, 0, len(ids))
	for _, id := range ids {
		entry := common.RTMEntry{ACID: id, CaseIDs: []string{}}
		for _, c := range cases {
			if slices.Contains(c.ACIDs, id) {
				entry.CaseIDs = append(entry.CaseIDs, c.ID)
			}
		}
		out = append(out, entry)
	}
	return out
}

// exitCriteria are the planner's conditions plus the ones the thresholds and
// the parsed NFR limits dictate.
func exitCriteria(given []string, g *gathered) []string {
	var out []string
	add := func(c string) {
		c = strings.TrimSpace(c)
		if c != "" && !slices.ContainsFunc(out, func(o string) bool { return strings.EqualFold(o, c) }) {
			out = append(out, c)
		}
	}
	for _, c := range given {
		add(c)
	}
	th := g.in.Thresholds
	add("Every acceptance criterion passes")
	add(fmt.Sprintf("Coverage of changed lines >= %s%%", trimFloat(th.CoverageChangedPct)))
	add(fmt.Sprintf("Mutation score >= %s%%", trimFloat(th.MutationScore)))
	applicable := func(k common.TestKind) bool {
		return slices.ContainsFunc(g.in.Applicability, func(d common.ApplicabilityDecision) bool { return d.Kind == k && d.Applicable })
	}
	if applicable(common.TestKindA11y) {
		add(fmt.Sprintf("Serious accessibility violations <= %d", th.A11ySerious))
	}
	if applicable(common.TestKindApi) {
		add(fmt.Sprintf("OpenAPI lint errors <= %d", th.SpectralErrors))
	}
	if applicable(common.TestKindSecurity) {
		add(fmt.Sprintf("High-severity security findings <= %d", th.SecurityHigh))
	}
	if applicable(common.TestKindVoice) {
		add(fmt.Sprintf("Word error rate <= %s", trimFloat(th.Voice.WERMax)))
	}
	for _, t := range g.thresh {
		add(t.Criterion())
	}
	return out
}

// defaultMinutes is the execution time of a case of a kind without history.
var defaultMinutes = map[common.TestKind]int{
	common.TestKindUnit: 1, common.TestKindIntegration: 3, common.TestKindApi: 2, common.TestKindContract: 2,
	common.TestKindUi: 5, common.TestKindVisual: 5, common.TestKindA11y: 3, common.TestKindPerf: 10,
	common.TestKindSecurity: 8, common.TestKindVoice: 10, common.TestKindObservability: 2,
}

// estimate sizes the plan from the history of each case's skill; a skill
// without history costs the default of its kind and nothing in dollars.
func (s *Stage) estimate(ctx context.Context, projectID string, cases []common.TestCase) (est common.PlanEstimates, authoring int, err error) {
	est.Cases = len(cases)
	cache := map[string]Estimate{}
	for _, c := range cases {
		e, seen := cache[c.SkillKey]
		if !seen {
			run := max(defaultMinutes[c.Kind], 1)
			e = Estimate{ExecutionMinutes: run, AuthoringMinutes: 2 * run}
			if s.opts.History != nil && c.SkillKey != "" {
				got, ok, err := s.opts.History(ctx, projectID, c.SkillKey)
				if err != nil {
					return est, 0, fmt.Errorf("s06plan: history of skill %s: %w", c.SkillKey, err)
				}
				if ok {
					e = got
				}
			}
			cache[c.SkillKey] = e
		}
		est.Minutes += e.ExecutionMinutes
		est.CostUsdMicros += e.CostUsdMicros
		authoring += e.AuthoringMinutes
	}
	return est, authoring, nil
}
