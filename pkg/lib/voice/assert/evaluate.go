package assert

import (
	"context"
	"fmt"
	"sort"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Input is one call to evaluate.
//
// ACMap maps a native test name, or an agent assertion key ("<kind>:<target>"),
// to the criterion it proves; anything unmapped counts for every criterion in
// Scenario.ACIDs. ExpectedTranslations maps a transcript element index to the
// translation chrf expects for it. History lists prior passes of the scenario,
// oldest first.
type Input struct {
	Scenario             common.VoiceScenario
	Run                  common.TwowayRunResult
	Artifacts            Artifacts
	ACMap                map[string]string
	ExpectedTranslations map[int]string
	History              []PassSummary
	RunID                string
	Stage                common.StageID
}

// Evaluator evaluates agent assertions. Models is only needed for judge
// assertions; without it a judge assertion is an error result, not a panic.
type Evaluator struct {
	Models ports.Models
	Config Config
}

// Evaluate runs every agent assertion of the scenario and merges the outcome
// with the native results. Problems with the call's artifacts never return an
// error: they become error results and an environment classification.
func (e *Evaluator) Evaluate(ctx context.Context, in Input) (VoiceRunResult, error) {
	cfg := e.Config.withDefaults()
	obs, nerr := Normalize(in.Artifacts)
	transcriptOK := nerr == nil
	var rep WERReport
	if transcriptOK {
		rep = ComputeWER(in.Scenario.Turns, obs.Turns)
	}

	artifactProblem := nerr != nil || len(in.Run.Missing) > 0 ||
		in.Run.ClassificationHint == string(common.ClassEnvironment)

	res := VoiceRunResult{
		ScenarioID: in.Scenario.ID,
		Route:      in.Scenario.Route,
		IDs:        RunIDs{TransactionID: in.Run.TransactionID, ServerCID: in.Run.ServerCID, ClientCID: in.Run.ClientCID},
		WER:        rep.Overall,
		Native:     in.Run.NativeResults,
	}
	for _, a := range in.Scenario.AgentAssertions {
		if err := ctx.Err(); err != nil {
			return VoiceRunResult{}, err
		}
		r := e.one(ctx, a, in, obs, rep, transcriptOK, nerr, cfg)
		r.ACIDs = assertionACs(r, in)
		res.Agent = append(res.Agent, r)
	}
	res.Gates = gates(res.Agent, rep, cfg)
	res.PerAC = perAC(in, res)
	res.Classification = classify(res, artifactProblem)
	res.Passed = res.Classification == ""
	return res, nil
}

func (e *Evaluator) one(ctx context.Context, a common.VoiceAgentAssertion, in Input, obs Observations, rep WERReport, transcriptOK bool, nerr error, cfg Config) AssertionResult {
	needsTranscript := a.Kind == KindWER || a.Kind == KindChrF || a.Kind == KindJudge || a.Kind == KindTrend
	if needsTranscript && !transcriptOK {
		return errResult(a, common.ClassEnvironment, "%s: the %s artifact is unusable: %v", a.Kind, SourceTranscript, nerr)
	}
	switch a.Kind {
	case KindWER:
		return evalWER(a, rep, cfg)
	case KindChrF:
		return evalChrF(a, obs.Turns, in.ExpectedTranslations, cfg)
	case KindJudge:
		return e.evalJudge(ctx, a, obs.Turns, in, cfg)
	case KindTiming:
		return evalTiming(a, obs)
	case KindTrend:
		return EvalTrend(a, in.History, Summarize(rep.Overall, obs), cfg)
	}
	return errResult(a, common.ClassTestDefect, "unknown assertion kind %q", a.Kind)
}

func assertionACs(r AssertionResult, in Input) []string {
	if ac, ok := in.ACMap[r.Key()]; ok && ac != "" {
		return []string{ac}
	}
	return append([]string(nil), in.Scenario.ACIDs...)
}

// gates reports voice.werMax and voice.judgeMin against the project limits,
// whatever threshold each assertion used. A gate appears only when an
// assertion of its kind produced a value.
func gates(results []AssertionResult, rep WERReport, cfg Config) []Gate {
	var out []Gate
	for _, r := range results {
		if r.Kind == KindWER && r.Status != StatusError {
			out = append(out, Gate{Name: "voice.werMax", Limit: cfg.WERMax, Observed: rep.Overall, Op: "<=", Passed: rep.Overall <= cfg.WERMax})
			break
		}
	}
	lowest, seen := 0.0, false
	for _, r := range results {
		if r.Kind == KindJudge && r.Status != StatusError && (!seen || r.Observed < lowest) {
			lowest, seen = r.Observed, true
		}
	}
	if seen {
		out = append(out, Gate{Name: "voice.judgeMin", Limit: cfg.JudgeMin, Observed: lowest, Op: ">=", Passed: lowest >= cfg.JudgeMin})
	}
	return out
}

type acAcc struct {
	fail, risk, any bool
	evidence        []string
}

func (a *acAcc) add(status string, line string) {
	a.any = true
	switch status {
	case string(StatusFail):
		a.fail = true
	case string(StatusRisk), string(StatusError):
		a.risk = true
	}
	a.evidence = append(a.evidence, line)
}

func perAC(in Input, res VoiceRunResult) []ACResult {
	acc := map[string]*acAcc{}
	order := append([]string(nil), in.Scenario.ACIDs...)
	touch := func(id string) *acAcc {
		if _, ok := acc[id]; !ok {
			acc[id] = &acAcc{}
			if !contains(order, id) {
				order = append(order, id)
			}
		}
		return acc[id]
	}
	for _, id := range in.Scenario.ACIDs {
		touch(id)
	}
	for _, n := range res.Native {
		if n.Status == common.TestStatusSkipped {
			continue
		}
		line := fmt.Sprintf("native %s: %s", n.Name, n.Status)
		for _, id := range nativeACs(n.Name, in) {
			touch(id).add(string(n.Status), line)
		}
	}
	for _, r := range res.Agent {
		line := fmt.Sprintf("agent %s: %s", r.Key(), r.Status)
		if len(r.Evidence) > 0 {
			line += " - " + r.Evidence[0]
		}
		for _, id := range r.ACIDs {
			touch(id).add(string(r.Status), line)
		}
	}
	extra := order[len(in.Scenario.ACIDs):]
	sort.Strings(extra)
	out := make([]ACResult, 0, len(order))
	for _, id := range order {
		a := acc[id]
		status := common.AcStatusUntested
		switch {
		case a.fail:
			status = common.AcStatusFail
		case a.risk:
			status = common.AcStatusRisk
		case a.any:
			status = common.AcStatusPass
		}
		out = append(out, ACResult{ACID: id, Status: status, Evidence: a.evidence})
	}
	return out
}

func nativeACs(name string, in Input) []string {
	if ac, ok := in.ACMap[name]; ok && ac != "" {
		return []string{ac}
	}
	return in.Scenario.ACIDs
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// classify says why the call did not pass. Missing artifacts make everything
// else untrustworthy, so they win; then any failed assertion, native test or
// gate is a product failure; then the cause of an assertion that could not run.
// A pass, or a trend note alone, has no classification.
func classify(res VoiceRunResult, artifactProblem bool) common.Classification {
	if artifactProblem {
		return common.ClassEnvironment
	}
	for _, r := range res.Agent {
		if r.Status == StatusFail {
			return common.ClassProduct
		}
	}
	for _, n := range res.Native {
		if n.Status == common.TestStatusFail {
			return common.ClassProduct
		}
	}
	for _, g := range res.Gates {
		if !g.Passed {
			return common.ClassProduct
		}
	}
	var causes []common.Classification
	for _, r := range res.Agent {
		if r.Status == StatusError {
			causes = append(causes, r.Cause)
		}
	}
	for _, n := range res.Native {
		if n.Status == common.TestStatusError {
			causes = append(causes, common.ClassEnvironment)
		}
	}
	for _, want := range []common.Classification{common.ClassEnvironment, common.ClassInfra, common.ClassTestDefect} {
		for _, c := range causes {
			if c == want {
				return want
			}
		}
	}
	if len(causes) > 0 {
		return common.ClassEnvironment
	}
	return ""
}
