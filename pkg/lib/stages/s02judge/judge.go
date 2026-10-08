package s02judge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	s02prompt "bitbucket.org/ttec-digital-ip/hos-forgeqa/skills/roles/qa/s02"
)

// ModelLogical is the logical model of the judge.
const ModelLogical = "qa-judge"

// BatchSize is the most ACs one model call scores. A larger set is chunked.
const BatchSize = 12

const maxTokens = 4000

// ErrInvalidAnswer means the judge answered with something the stage cannot use.
var ErrInvalidAnswer = errors.New("s02judge: invalid judge answer")

// Candidate is one AC to score.
type Candidate struct {
	ID   string
	Kind common.AcKind
	Text string
}

// JudgeRequest is one model call: score the Score ACs, reading the whole set.
type JudgeRequest struct {
	RunID   string
	Summary string
	Layer   string
	NFRs    []common.NFR
	Set     []Candidate
	Score   []string
}

// Proposal is a criterion the judge suggests adding, before normalisation.
type Proposal struct {
	Kind string `json:"kind"`
	Text string `json:"text"`
}

// JudgeAnswer is the judge's scores and proposals for one request.
type JudgeAnswer struct {
	Items    []common.AcAssessmentItem `json:"items"`
	Proposed []Proposal                `json:"proposedNewAcs,omitempty"`
}

// Judge scores acceptance criteria.
type Judge interface {
	// Judge returns one item per id in req.Score, in that order, and what the
	// call cost in micros of a US dollar.
	Judge(ctx context.Context, req JudgeRequest) (JudgeAnswer, int64, error)
}

// answerSchema is AcAssessmentItem as an array, plus the optional proposals.
const answerSchema = `{"type":"object","required":["items"],"properties":{` +
	`"items":{"type":"array","items":{"type":"object","required":["acId","scores","verdict"],"properties":{` +
	`"acId":{"type":"string"},` +
	`"scores":{"type":"object","required":["unambiguous","observable","bounded","coverage","measurable"],"properties":{` +
	`"unambiguous":{"type":"integer","minimum":0,"maximum":5},"observable":{"type":"integer","minimum":0,"maximum":5},` +
	`"bounded":{"type":"integer","minimum":0,"maximum":5},"coverage":{"type":"integer","minimum":0,"maximum":5},` +
	`"measurable":{"type":"integer","minimum":0,"maximum":5}}},` +
	`"verdict":{"type":"string","enum":["ok","rewrite","split"]},` +
	`"rewrite":{"type":"string"},"reasons":{"type":"array","items":{"type":"string"}}}}},` +
	`"proposedNewAcs":{"type":"array","items":{"type":"object","required":["kind","text"],"properties":{` +
	`"kind":{"type":"string","enum":["negative","edge","nfr","security","a11y"]},"text":{"type":"string","minLength":1}}}}}}`

// ModelJudge asks the qa-judge model through ports.Models at temperature 0.
type ModelJudge struct {
	Models ports.Models
	// Logical overrides ModelLogical.
	Logical string
	// Prompt overrides the embedded S02 prompt.
	Prompt string
}

type judgeMessage struct {
	Ticket struct {
		Summary string       `json:"summary"`
		Layer   string       `json:"layer,omitempty"`
		NFRs    []common.NFR `json:"nfrs,omitempty"`
	} `json:"ticket"`
	AcceptanceCriteria []judgeAC `json:"acceptanceCriteria"`
	Score              []string  `json:"score"`
}

type judgeAC struct {
	ID   string        `json:"id"`
	Kind common.AcKind `json:"kind"`
	Text string        `json:"text"`
}

// Judge implements Judge. Every id in req.Score must come back exactly once with
// scores from 0 to 5; anything else is ErrInvalidAnswer. Prompt and answer
// bodies are never logged.
func (j ModelJudge) Judge(ctx context.Context, req JudgeRequest) (JudgeAnswer, int64, error) {
	if j.Models == nil {
		return JudgeAnswer{}, 0, fmt.Errorf("%w: no model router", ports.ErrInvalid)
	}
	var m judgeMessage
	m.Ticket.Summary, m.Ticket.Layer, m.Ticket.NFRs = req.Summary, req.Layer, req.NFRs
	for _, c := range req.Set {
		m.AcceptanceCriteria = append(m.AcceptanceCriteria, judgeAC{ID: c.ID, Kind: c.Kind, Text: c.Text})
	}
	m.Score = req.Score
	body, err := json.Marshal(m)
	if err != nil {
		return JudgeAnswer{}, 0, fmt.Errorf("s02judge: marshal request: %w", err)
	}
	logical, prompt, schema := j.Logical, j.Prompt, answerSchema
	if logical == "" {
		logical = ModelLogical
	}
	if prompt == "" {
		prompt = s02prompt.Prompt
	}
	resp, err := j.Models.Complete(ctx, common.ModelRequest{
		Logical: logical, System: prompt, Messages: []common.ModelMessage{{Role: "user", Content: string(body)}},
		JSONSchema: &schema, MaxTokens: maxTokens, Temperature: 0, RunID: req.RunID, Stage: common.StageS02,
	})
	if err != nil {
		return JudgeAnswer{}, 0, fmt.Errorf("s02judge: judge call: %w", err)
	}
	raw := resp.JSON
	if len(raw) == 0 {
		raw = json.RawMessage(resp.Text)
	}
	var ans JudgeAnswer
	if err := json.Unmarshal(raw, &ans); err != nil {
		return JudgeAnswer{}, resp.CostUsdMicros, fmt.Errorf("%w: %v", ErrInvalidAnswer, err)
	}
	if err := checkAnswer(req.Score, &ans); err != nil {
		return JudgeAnswer{}, resp.CostUsdMicros, err
	}
	return ans, resp.CostUsdMicros, nil
}

// checkAnswer puts the items in the order of want and checks ids and scores.
func checkAnswer(want []string, ans *JudgeAnswer) error {
	byID := make(map[string]common.AcAssessmentItem, len(ans.Items))
	for _, it := range ans.Items {
		id := strings.ToUpper(strings.TrimSpace(it.ACID))
		if _, dup := byID[id]; dup {
			return fmt.Errorf("%w: %s scored twice", ErrInvalidAnswer, it.ACID)
		}
		for _, d := range dims(it.Scores) {
			if d.score < 0 || d.score > 5 {
				return fmt.Errorf("%w: %s %s score %d outside 0-5", ErrInvalidAnswer, it.ACID, d.name, d.score)
			}
		}
		byID[id] = it
	}
	ordered := make([]common.AcAssessmentItem, 0, len(want))
	for _, id := range want {
		it, ok := byID[strings.ToUpper(id)]
		if !ok {
			return fmt.Errorf("%w: %s was not scored", ErrInvalidAnswer, id)
		}
		it.ACID = id
		ordered = append(ordered, it)
	}
	ans.Items = ordered
	return nil
}
