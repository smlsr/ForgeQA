package assert

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

func errResult(a common.VoiceAgentAssertion, cause common.Classification, format string, args ...any) AssertionResult {
	return AssertionResult{
		Kind: a.Kind, Target: a.Target, Status: StatusError, Threshold: a.Threshold, Cause: cause,
		Evidence: []string{fmt.Sprintf(format, args...)},
	}
}

func compare(r *AssertionResult, observed, threshold float64, atMost bool) {
	r.Observed, r.Threshold = observed, threshold
	pass := observed >= threshold
	r.Op = ">="
	if atMost {
		pass = observed <= threshold
		r.Op = "<="
	}
	r.Status = StatusFail
	if pass {
		r.Status = StatusPass
	}
}

func summary(r AssertionResult, what string) string {
	return fmt.Sprintf("%s: observed %s %s threshold %s", what, num(r.Observed), r.Op, num(r.Threshold))
}

func num(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

func rounded(v float64) string { return strconv.FormatFloat(v, 'f', 4, 64) }

func evalWER(a common.VoiceAgentAssertion, rep WERReport, cfg Config) AssertionResult {
	if rep.RefTokens == 0 {
		return errResult(a, common.ClassTestDefect, "wer: the scenario has no scripted text")
	}
	var observed float64
	switch target := strings.TrimSpace(a.Target); {
	case target == "" || target == targetOverall:
		observed = rep.Overall
	case target == targetTurns:
		for _, t := range rep.Turns {
			observed = math.Max(observed, t.WER)
		}
	case target == string(PartyCaller) || target == string(PartyAgent):
		v, ok := rep.ByParty[Party(target)]
		if !ok {
			return errResult(a, common.ClassTestDefect, "wer: the scenario has no scripted %s turns", target)
		}
		observed = v
	case strings.HasPrefix(target, targetTurnPref):
		i, err := strconv.Atoi(strings.TrimPrefix(target, targetTurnPref))
		if err != nil || i < 0 || i >= len(rep.Turns) {
			return errResult(a, common.ClassTestDefect, "wer: %q names no scripted turn group", target)
		}
		observed = rep.Turns[i].WER
	default:
		return errResult(a, common.ClassTestDefect, "wer: unknown target %q (overall, turns, caller, agent, turn:<n>)", target)
	}
	threshold := a.Threshold
	if threshold <= 0 {
		threshold = cfg.WERMax
	}
	res := AssertionResult{Kind: a.Kind, Target: a.Target}
	compare(&res, observed, threshold, true)
	res.Evidence = append(res.Evidence, summary(res, "wer "+orOverall(a.Target)))
	for _, t := range rep.Turns {
		line := fmt.Sprintf("turn %d %s: wer %s (%d/%d)", t.Index, t.Party, rounded(t.WER), t.Edits, t.RefTokens)
		if t.Missing {
			line += ", not heard"
		}
		res.Evidence = append(res.Evidence, line)
	}
	return res
}

func orOverall(target string) string {
	if strings.TrimSpace(target) == "" {
		return targetOverall
	}
	return target
}

func checkTranslationTarget(a common.VoiceAgentAssertion) (AssertionResult, bool) {
	if t := strings.TrimSpace(a.Target); t != "" && t != targetTranslate {
		return errResult(a, common.ClassTestDefect, "%s: unknown target %q (translation)", a.Kind, t), false
	}
	return AssertionResult{}, true
}

func evalChrF(a common.VoiceAgentAssertion, obs []Observation, expected map[int]string, cfg Config) AssertionResult {
	if res, ok := checkTranslationTarget(a); !ok {
		return res
	}
	if len(expected) == 0 {
		return errResult(a, common.ClassTestDefect, "chrf: no expected translations were given")
	}
	byIndex := map[int]Observation{}
	for _, o := range obs {
		byIndex[o.Index] = o
	}
	idx := make([]int, 0, len(expected))
	for i := range expected {
		idx = append(idx, i)
	}
	sort.Ints(idx)
	var sum float64
	var lines []string
	for _, i := range idx {
		score := 0.0
		o, found := byIndex[i]
		if found {
			score = ChrF(expected[i], o.Translated)
		}
		sum += score
		line := fmt.Sprintf("element %d: chrf %s", i, rounded(score))
		if !found {
			line += ", not in the transcript"
		}
		lines = append(lines, line)
	}
	threshold := a.Threshold
	if threshold <= 0 {
		threshold = cfg.ChrFMin
	}
	res := AssertionResult{Kind: a.Kind, Target: a.Target}
	compare(&res, sum/float64(len(idx)), threshold, false)
	res.Evidence = append([]string{summary(res, "chrf translation")}, lines...)
	return res
}

type judgePair struct {
	Source      string `json:"source"`
	Translation string `json:"translation"`
	From        string `json:"from,omitempty"`
	To          string `json:"to,omitempty"`
}

const judgeSchema = `{"type":"object","required":["score","reasoning"],"properties":{"score":{"type":"integer","minimum":1,"maximum":5},"reasoning":{"type":"string"}}}`

const judgeRubric = `You grade machine translation in a phone call. Each pair has the words a speaker said (source) and what the system produced (translation). Score 1 to 5 for adequacy and preservation of the speaker's intent: 5 fully adequate, 4 minor wording issues, 3 partly adequate, 2 meaning is wrong or lost in places, 1 unrelated or missing. Answer only with JSON {"score": <1-5>, "reasoning": "<one or two sentences>"}.`

func judgeRequest(pairs []judgePair, in Input, cfg Config) common.ModelRequest {
	body, _ := json.Marshal(pairs)
	schema := judgeSchema
	return common.ModelRequest{
		Logical:    cfg.JudgeModel,
		System:     judgeRubric,
		Messages:   []common.ModelMessage{{Role: "user", Content: string(body)}},
		JSONSchema: &schema,
		MaxTokens:  cfg.JudgeMaxTokens,
		RunID:      in.RunID,
		Stage:      in.Stage,
	}
}

func (e *Evaluator) evalJudge(ctx context.Context, a common.VoiceAgentAssertion, obs []Observation, in Input, cfg Config) AssertionResult {
	if res, ok := checkTranslationTarget(a); !ok {
		return res
	}
	var pairs []judgePair
	for _, o := range obs {
		if strings.TrimSpace(o.Text) == "" || strings.TrimSpace(o.Translated) == "" {
			continue
		}
		if len(pairs) == cfg.JudgeMaxPairs {
			break
		}
		pairs = append(pairs, judgePair{Source: o.Text, Translation: o.Translated, From: o.Source, To: o.Target})
	}
	if len(pairs) == 0 {
		return errResult(a, common.ClassEnvironment, "judge: the transcript has no translated pairs (is translation scoring on for the route?)")
	}
	if e.Models == nil {
		return errResult(a, common.ClassInfra, "judge: no model router is configured")
	}
	resp, err := e.Models.Complete(ctx, judgeRequest(pairs, in, cfg))
	if err != nil {
		return errResult(a, common.ClassInfra, "judge: model call failed: %v", err)
	}
	var verdict struct {
		Score     float64 `json:"score"`
		Reasoning string  `json:"reasoning"`
	}
	raw := []byte(resp.JSON)
	if len(raw) == 0 {
		raw = []byte(resp.Text)
	}
	if err := json.Unmarshal(raw, &verdict); err != nil || verdict.Score < 1 || verdict.Score > 5 {
		return errResult(a, common.ClassInfra, "judge: the answer has no score between 1 and 5")
	}
	threshold := a.Threshold
	if threshold <= 0 {
		threshold = cfg.JudgeMin
	}
	res := AssertionResult{Kind: a.Kind, Target: a.Target, Reasoning: verdict.Reasoning}
	compare(&res, verdict.Score, threshold, false)
	res.Evidence = []string{
		summary(res, "judge translation"),
		fmt.Sprintf("rubric reasoning: %s", verdict.Reasoning),
		fmt.Sprintf("%d pairs judged, %d tokens in, %d tokens out, cost %d micro-USD", len(pairs), resp.TokensIn, resp.TokensOut, resp.CostUsdMicros),
	}
	return res
}

func evalTiming(a common.VoiceAgentAssertion, obs Observations) AssertionResult {
	metric := strings.TrimSpace(a.Target)
	if metric == "" {
		return errResult(a, common.ClassTestDefect, "timing: the target must name a STATS or QA field such as %s", MetricTTSTTFA)
	}
	if a.Threshold <= 0 {
		return errResult(a, common.ClassTestDefect, "timing: %s needs a threshold above 0", metric)
	}
	observed, ok := obs.Max(metric)
	if !ok {
		return errResult(a, common.ClassEnvironment, "timing: %s is not in the STATS or QA artifact", metric)
	}
	res := AssertionResult{Kind: a.Kind, Target: a.Target}
	compare(&res, observed, a.Threshold, true)
	res.Evidence = []string{summary(res, metric)}
	return res
}
