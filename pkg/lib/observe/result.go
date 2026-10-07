package observe

import (
	"context"
	"fmt"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
)

// TestResult maps an observation to the junit-style result S10 reads. A match
// passes. A source that cannot answer (unreachable, unauthorized, not
// configured) is an error; everything else unmatched, including a missing
// observation, fails, and the hint leads the attempt's error text.
func TestResult(o Observation) common.TestResult {
	status := common.TestStatusPass
	attempt := common.Attempt{N: max(o.Attempts, 1), DurationMs: o.DurationMs}
	if !o.Matched {
		status = common.TestStatusFail
		switch o.Hint {
		case HintUnreachable, HintUnauthorized, HintUnconfigured:
			status = common.TestStatusError
		}
		attempt.Error = redact.String(fmt.Sprintf("%s: %s", o.Hint, o.Detail))
	}
	attempt.Status = status
	name := fmt.Sprintf("observe %s %s: %s", o.Kind, o.Source, redact.String(o.Query))
	if o.ACID != "" {
		name = o.ACID + " " + name
	}
	r := common.TestResult{
		ID:         o.ID,
		CaseID:     o.CaseID,
		Name:       name,
		Status:     status,
		Attempts:   []common.Attempt{attempt},
		DurationMs: o.DurationMs,
	}
	if o.ExcerptKey != "" {
		r.Evidence = []string{o.ExcerptKey}
	}
	return r
}

// TestResults maps every observation with TestResult.
func TestResults(obs []Observation) []common.TestResult {
	out := make([]common.TestResult, 0, len(obs))
	for _, o := range obs {
		out = append(out, TestResult(o))
	}
	return out
}

// ClassificationFor tells S10 who is at fault for an unmatched observation. It
// returns false for a matched one.
func ClassificationFor(o Observation) (common.Classification, bool) {
	if o.Matched {
		return "", false
	}
	switch o.Hint {
	case HintUnreachable, HintUnauthorized, HintUnconfigured:
		return common.ClassEnvironment, true
	case HintRejected, HintInvalid:
		return common.ClassTestDefect, true
	default:
		return common.ClassProduct, true
	}
}

// Port returns the Verifier as a ports.Observe. Each port assertion expects at
// least one match; the run comes from WithRun on the context.
func (v *Verifier) Port() ports.Observe { return portAdapter{v} }

type portAdapter struct{ v *Verifier }

func (p portAdapter) Verify(ctx context.Context, assertions []common.ObserveAssertion) ([]common.Observation, error) {
	in := make([]Assertion, len(assertions))
	for i, a := range assertions {
		in[i] = Assertion{
			Kind: Kind(a.Kind), Source: Source(a.Source), Query: a.Query, CaseID: a.CaseID,
			Expect: Expect{Present: true},
		}
	}
	obs, err := p.v.Verify(ctx, in)
	out := make([]common.Observation, len(obs))
	for i, o := range obs {
		out[i] = o.Observation
	}
	return out, err
}
