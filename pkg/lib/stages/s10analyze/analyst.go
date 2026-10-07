package s10analyze

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	s10prompt "bitbucket.org/ttec-digital-ip/hos-forgeqa/skills/roles/qa/s10"
)

// ModelLogical is the logical model of the analyst.
const ModelLogical = "qa-analyst"

// ErrInvalidAnswer means the analyst answered with something the stage cannot use.
var ErrInvalidAnswer = errors.New("s10analyze: invalid analyst answer")

// AnalystRequest is one ambiguous failure.
type AnalystRequest struct {
	RunID string
	Facts Facts
}

// AnalystAnswer is the analyst's decision for one failure.
type AnalystAnswer struct {
	Class     common.Classification `json:"class"`
	Reasoning string                `json:"reasoning"`
	Assertion string                `json:"assertion"`
	Note      string                `json:"note,omitempty"`
}

// Analyst decides product versus test_defect for the failures no rule explains.
type Analyst interface {
	// Analyze returns the decision and what the call cost in micros of a US dollar.
	Analyze(ctx context.Context, req AnalystRequest) (AnalystAnswer, int64, error)
}

const answerSchema = `{"type":"object","required":["class","reasoning","assertion"],"properties":{` +
	`"class":{"type":"string","enum":["product","test_defect"]},` +
	`"reasoning":{"type":"string","minLength":1},` +
	`"assertion":{"type":"string","minLength":1},` +
	`"note":{"type":"string"}}}`

const (
	maxErrorChars = 1500
	maxAttempts   = 5
	maxTokens     = 800
)

// ModelAnalyst asks the qa-analyst model through ports.Models.
type ModelAnalyst struct {
	Models ports.Models
	// Logical overrides ModelLogical.
	Logical string
	// Prompt overrides the embedded S10-analyze prompt.
	Prompt string
}

type analystAttempt struct {
	N      int    `json:"n"`
	Status string `json:"status"`
	Error  string `json:"error,omitempty"`
}

type analystMessage struct {
	Test struct {
		ID       string `json:"id"`
		Name     string `json:"name"`
		SkillKey string `json:"skillKey,omitempty"`
	} `json:"test"`
	AcceptanceCriteria []ACText         `json:"acceptanceCriteria"`
	Attempts           []analystAttempt `json:"attempts"`
	Evidence           []string         `json:"evidence"`
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

func buildMessage(f Facts) (string, error) {
	var m analystMessage
	m.Test.ID, m.Test.Name, m.Test.SkillKey = f.Test.ID, f.Test.Name, f.SkillKey
	m.AcceptanceCriteria, m.Evidence = f.ACs, f.Evidence
	for i, a := range f.Test.Attempts {
		if i == maxAttempts {
			break
		}
		m.Attempts = append(m.Attempts, analystAttempt{N: a.N, Status: string(a.Status), Error: truncate(a.Error, maxErrorChars)})
	}
	raw, err := json.Marshal(m)
	return string(raw), err
}

// Analyze implements Analyst. The answer must be a product or test_defect
// class with a reasoning that names an acceptance criterion of the test and a
// non-empty assertion; anything else is ErrInvalidAnswer. The note is checked
// later by verdict.Compute, which replaces an invalid one.
func (a ModelAnalyst) Analyze(ctx context.Context, req AnalystRequest) (AnalystAnswer, int64, error) {
	if a.Models == nil {
		return AnalystAnswer{}, 0, fmt.Errorf("%w: no model router", ports.ErrInvalid)
	}
	body, err := buildMessage(req.Facts)
	if err != nil {
		return AnalystAnswer{}, 0, err
	}
	logical, prompt, schema := a.Logical, a.Prompt, answerSchema
	if logical == "" {
		logical = ModelLogical
	}
	if prompt == "" {
		prompt = s10prompt.Prompt
	}
	resp, err := a.Models.Complete(ctx, common.ModelRequest{
		Logical: logical, System: prompt, Messages: []common.ModelMessage{{Role: "user", Content: body}},
		JSONSchema: &schema, MaxTokens: maxTokens, RunID: req.RunID, Stage: common.StageS10,
	})
	if err != nil {
		return AnalystAnswer{}, 0, err
	}
	raw := []byte(resp.JSON)
	if len(raw) == 0 {
		raw = []byte(resp.Text)
	}
	var ans AnalystAnswer
	if err := json.Unmarshal(raw, &ans); err != nil {
		return AnalystAnswer{}, resp.CostUsdMicros, fmt.Errorf("%w: not JSON: %v", ErrInvalidAnswer, err)
	}
	if err := checkAnswer(ans, req.Facts); err != nil {
		return AnalystAnswer{}, resp.CostUsdMicros, err
	}
	return ans, resp.CostUsdMicros, nil
}

func checkAnswer(ans AnalystAnswer, f Facts) error {
	if ans.Class != common.ClassProduct && ans.Class != common.ClassTestDefect {
		return fmt.Errorf("%w: class %q is neither product nor test_defect", ErrInvalidAnswer, ans.Class)
	}
	if strings.TrimSpace(ans.Assertion) == "" {
		return fmt.Errorf("%w: no assertion", ErrInvalidAnswer)
	}
	if strings.TrimSpace(ans.Reasoning) == "" {
		return fmt.Errorf("%w: no reasoning", ErrInvalidAnswer)
	}
	if len(f.ACs) == 0 {
		return nil
	}
	for _, ac := range f.ACs {
		if citesID(ans.Reasoning, ac.ID) {
			return nil
		}
	}
	return fmt.Errorf("%w: the reasoning cites none of the criteria of the test", ErrInvalidAnswer)
}

// citesID reports whether text names the criterion id as a whole token: the
// character before it is not part of an identifier and neither is the one
// after it, so AC-1 is not found inside AC-10, AC-1-2 or XAC-1.
func citesID(text, id string) bool {
	if id == "" {
		return false
	}
	for from := 0; from < len(text); {
		i := strings.Index(text[from:], id)
		if i < 0 {
			return false
		}
		start := from + i
		end := start + len(id)
		if boundaryBefore(text[:start]) && boundaryAfter(text[end:]) {
			return true
		}
		from = start + 1
	}
	return false
}

func isIDRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r)
}

func boundaryBefore(prefix string) bool {
	r, _ := utf8.DecodeLastRuneInString(prefix)
	if prefix == "" {
		return true
	}
	return !isIDRune(r) && r != '-'
}

func boundaryAfter(suffix string) bool {
	r, size := utf8.DecodeRuneInString(suffix)
	if suffix == "" {
		return true
	}
	if isIDRune(r) {
		return false
	}
	if r == '-' {
		next, _ := utf8.DecodeRuneInString(suffix[size:])
		return !isIDRune(next)
	}
	return true
}
