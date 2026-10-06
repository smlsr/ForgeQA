package assert

import (
	"context"
	"errors"
	"fmt"
	"io"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// HistorySource returns the summaries of the prior passes of a scenario,
// oldest first.
type HistorySource func(ctx context.Context, scenarioID string) ([]PassSummary, error)

// Asserter is the ports.VoiceAsserter backed by Evaluate: it reads the
// artifacts a call stored through Store, evaluates the scenario's agent
// assertions and reports the outcome in the port's shape. Run returns the full
// merged VoiceRunResult.
type Asserter struct {
	Store   ports.ObjectStore
	Models  ports.Models
	Config  Config
	History HistorySource
	// ACMap and ExpectedTranslations are passed through to every Input.
	ACMap                map[string]string
	ExpectedTranslations map[int]string
}

var _ ports.VoiceAsserter = (*Asserter)(nil)

// Assert implements ports.VoiceAsserter. A call without a transaction id is
// ErrInvalid. An artifact the store does not have is a missing artifact, not an
// error: the result fails with an environment classification.
func (a *Asserter) Assert(ctx context.Context, result common.TwowayRunResult, scenario common.VoiceScenario) (common.VoiceAssertions, error) {
	run, err := a.Run(ctx, result, scenario)
	if err != nil {
		return common.VoiceAssertions{}, err
	}
	out := common.VoiceAssertions{WER: run.WER, Passed: run.Passed}
	for i, r := range run.Agent {
		tr := common.TestResult{
			ID:       fmt.Sprintf("%s-%d", r.Kind, i),
			Name:     r.Key(),
			Status:   common.TestStatusPass,
			Evidence: r.Evidence,
		}
		switch r.Status {
		case StatusFail:
			tr.Status = common.TestStatusFail
		case StatusError:
			tr.Status = common.TestStatusError
		}
		out.Results = append(out.Results, tr)
	}
	return out, nil
}

// Run loads the artifacts and evaluates the call.
func (a *Asserter) Run(ctx context.Context, result common.TwowayRunResult, scenario common.VoiceScenario) (VoiceRunResult, error) {
	if result.TransactionID == "" {
		return VoiceRunResult{}, fmt.Errorf("%w: the call has no transaction id", ports.ErrInvalid)
	}
	in := Input{
		Scenario: scenario, Run: result, ACMap: a.ACMap, ExpectedTranslations: a.ExpectedTranslations,
	}
	var err error
	if in.Artifacts.Transcript, err = a.load(ctx, result, SourceTranscript); err != nil {
		return VoiceRunResult{}, err
	}
	if in.Artifacts.Stats, err = a.load(ctx, result, SourceStats); err != nil {
		return VoiceRunResult{}, err
	}
	if in.Artifacts.QA, err = a.load(ctx, result, SourceQA); err != nil {
		return VoiceRunResult{}, err
	}
	if a.History != nil && scenario.ID != "" {
		if in.History, err = a.History(ctx, scenario.ID); err != nil {
			return VoiceRunResult{}, fmt.Errorf("assert: history of scenario %s: %w", scenario.ID, err)
		}
	}
	return (&Evaluator{Models: a.Models, Config: a.Config}).Evaluate(ctx, in)
}

func (a *Asserter) load(ctx context.Context, result common.TwowayRunResult, source string) ([]byte, error) {
	key := result.Artifacts[source]
	if key == "" || a.Store == nil {
		return nil, nil
	}
	rc, _, err := a.Store.Get(ctx, key)
	if errors.Is(err, ports.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("assert: read %s artifact: %w", source, err)
	}
	defer rc.Close()
	b, err := io.ReadAll(rc)
	if err != nil {
		return nil, fmt.Errorf("assert: read %s artifact: %w", source, err)
	}
	return b, nil
}
