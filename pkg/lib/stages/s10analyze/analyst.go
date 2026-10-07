package s10analyze

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/verdict"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
	s10prompt "bitbucket.org/ttec-digital-ip/hos-forgeqa/skills/roles/qa/s10"
)

// ModelLogical is the logical model the analyst runs on.
const ModelLogical = "qa-analyst"

// maxLogBytes caps the log of one failure in the prompt.
const maxLogBytes = 4000

// maxReasonRunes caps the reasoning kept in a Classified.
const maxReasonRunes = 400

// replySchema is the JSON Schema the analyst reply must satisfy. It is the
// contract of skills/roles/qa/s10/S10-analyze.md.
const replySchema = `{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "title": "S10 analyst reply",
  "type": "object",
  "required": ["classifications"],
  "additionalProperties": false,
  "properties": {
    "classifications": {
      "type": "array",
      "items": {
        "type": "object",
        "required": ["testId", "acId", "class", "assertion", "reasoning"],
        "additionalProperties": false,
        "properties": {
          "testId": {"type": "string"},
          "acId": {"type": "string"},
          "class": {"type": "string", "enum": ["product", "test_defect"]},
          "assertion": {"type": "string"},
          "reasoning": {"type": "string"}
        }
      }
    },
    "notes": {
      "type": "array",
      "items": {
        "type": "object",
        "required": ["acId", "note"],
        "additionalProperties": false,
        "properties": {"acId": {"type": "string"}, "note": {"type": "string"}}
      }
    }
  }
}`

// Ambiguous is a failure the rules could not place.
type Ambiguous struct {
	// Failure is what the rules saw.
	Failure verdict.Failure
	// CaseID is the plan case the test proves.
	CaseID string
	// ACIDs are the criteria the case proves.
	ACIDs []string
}

// ACText is a criterion as the analyst sees it.
type ACText struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

// Analysis is what the analyst returned, already validated.
type Analysis struct {
	// Classes holds one entry per ambiguous failure, by test id.
	Classes map[string]verdict.Classified
	// Notes are the per-criterion notes; the verdict package validates them.
	Notes map[string]string
	// CostUsdMicros is what the call cost.
	CostUsdMicros int64
}

// Analyst asks qa-analyst whether an ambiguous failure is a product failure or
// a test defect, and for per-criterion notes.
type Analyst struct {
	// Models is the model router.
	Models ports.Models
	// Prompt overrides the embedded prompt.
	Prompt string
	// RunID labels the request for the ledger.
	RunID string
}

type promptFailure struct {
	TestID   string          `json:"testId"`
	Name     string          `json:"name"`
	CaseID   string          `json:"caseId,omitempty"`
	ACIDs    []string        `json:"acIds"`
	Skill    string          `json:"skill,omitempty"`
	Attempts []promptAttempt `json:"attempts,omitempty"`
	Log      string          `json:"log,omitempty"`
}

type promptAttempt struct {
	N      int    `json:"n"`
	Status string `json:"status"`
	Error  string `json:"error,omitempty"`
}

// Request builds the model request. It is exported so tests can script the
// reply by prompt hash.
func (a Analyst) Request(acs []ACText, failures []Ambiguous, evidence []string) (common.ModelRequest, error) {
	pf := make([]promptFailure, 0, len(failures))
	for _, f := range failures {
		p := promptFailure{
			TestID: f.Failure.Test.ID, Name: f.Failure.Test.Name, CaseID: f.CaseID, ACIDs: f.ACIDs,
			Skill: f.Failure.SkillKey, Log: trimLog(redact.String(f.Failure.Log)),
		}
		for _, at := range f.Failure.Test.Attempts {
			p.Attempts = append(p.Attempts, promptAttempt{N: at.N, Status: string(at.Status), Error: trimLog(redact.String(at.Error))})
		}
		pf = append(pf, p)
	}
	slices.SortFunc(pf, func(x, y promptFailure) int { return strings.Compare(x.TestID, y.TestID) })
	msg, err := json.Marshal(map[string]any{"acs": acs, "failures": pf, "evidence": evidence})
	if err != nil {
		return common.ModelRequest{}, fmt.Errorf("s10analyze: marshal prompt input: %w", err)
	}
	prompt := a.Prompt
	if prompt == "" {
		prompt = s10prompt.Prompt
	}
	schema := replySchema
	return common.ModelRequest{
		Logical: ModelLogical, System: prompt, Messages: []common.ModelMessage{{Role: "user", Content: string(msg)}},
		JSONSchema: &schema, RunID: a.RunID, Stage: common.StageS10,
	}, nil
}

func trimLog(s string) string {
	if len(s) <= maxLogBytes {
		return s
	}
	cut := maxLogBytes
	for cut > 0 && s[cut]&0xC0 == 0x80 {
		cut--
	}
	return s[:cut] + "\n[truncated]"
}

type reply struct {
	Classifications []struct {
		TestID    string `json:"testId"`
		ACID      string `json:"acId"`
		Class     string `json:"class"`
		Assertion string `json:"assertion"`
		Reasoning string `json:"reasoning"`
	} `json:"classifications"`
	Notes []struct {
		ACID string `json:"acId"`
		Note string `json:"note"`
	} `json:"notes"`
}

// Analyze makes one model call for every ambiguous failure and validates the
// reply. A failure the reply does not cover, or covers with an invalid or
// unsupported claim, is product with source fallback: a red test is never
// downgraded on a guess.
func (a Analyst) Analyze(ctx context.Context, acs []ACText, failures []Ambiguous, evidence []string) (Analysis, error) {
	req, err := a.Request(acs, failures, evidence)
	if err != nil {
		return Analysis{}, err
	}
	resp, err := a.Models.Complete(ctx, req)
	if err != nil {
		return Analysis{}, fmt.Errorf("s10analyze: analyst call: %w", err)
	}
	body := resp.JSON
	if len(body) == 0 {
		body = json.RawMessage(resp.Text)
	}
	var r reply
	if err := json.Unmarshal(body, &r); err != nil {
		return Analysis{CostUsdMicros: resp.CostUsdMicros}, fmt.Errorf("s10analyze: %w: %v", ports.ErrInvalidJSON, err)
	}
	out := Analysis{Classes: map[string]verdict.Classified{}, Notes: map[string]string{}, CostUsdMicros: resp.CostUsdMicros}
	byID := map[string]int{}
	for i, c := range r.Classifications {
		if _, dup := byID[c.TestID]; !dup {
			byID[c.TestID] = i
		}
	}
	known := map[string]bool{}
	for _, ac := range acs {
		known[ac.ID] = true
	}
	for _, f := range failures {
		id := f.Failure.Test.ID
		i, ok := byID[id]
		if !ok {
			out.Classes[id] = fallback(id, "analyst_missing: no classification for the test")
			continue
		}
		c := r.Classifications[i]
		out.Classes[id] = judge(id, f.ACIDs, c.Class, c.Assertion, c.Reasoning)
	}
	for _, n := range r.Notes {
		if known[n.ACID] && strings.TrimSpace(n.Note) != "" {
			out.Notes[n.ACID] = strings.TrimSpace(n.Note)
		}
	}
	return out, nil
}

func fallback(testID, reason string) verdict.Classified {
	return verdict.Classified{TestID: testID, Class: common.ClassProduct, Reason: reason, Source: verdict.SourceFallback}
}

// judge turns one analyst claim into a Classified. test_defect is the claim
// that lets a red test off, so it needs the criterion id and the assertion.
func judge(testID string, acIDs []string, class, assertion, reasoning string) verdict.Classified {
	reasoning = strings.TrimSpace(redact.String(reasoning))
	if r := []rune(reasoning); len(r) > maxReasonRunes {
		reasoning = string(r[:maxReasonRunes])
	}
	switch common.Classification(class) {
	case common.ClassProduct:
		if reasoning == "" {
			reasoning = "analyst: product failure"
		}
		return verdict.Classified{TestID: testID, Class: common.ClassProduct, Reason: reasoning, Source: verdict.SourceAnalyst}
	case common.ClassTestDefect:
		if strings.TrimSpace(assertion) == "" || !citesAny(reasoning, acIDs) {
			return fallback(testID, "test_defect_rejected: reasoning must cite the acceptance criterion and the assertion")
		}
		return verdict.Classified{TestID: testID, Class: common.ClassTestDefect, Reason: reasoning, Source: verdict.SourceAnalyst}
	}
	return fallback(testID, "analyst_invalid_class: "+class)
}

func citesAny(reasoning string, acIDs []string) bool {
	for _, id := range acIDs {
		if regexp.MustCompile(`(?i)(^|[^A-Za-z0-9-])` + regexp.QuoteMeta(id) + `($|[^A-Za-z0-9])`).MatchString(reasoning) {
			return true
		}
	}
	return false
}
