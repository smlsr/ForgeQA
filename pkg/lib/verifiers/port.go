package verifiers

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Port adapts a Runner to ports.Verifiers. Load returns the registered form of
// the manifest and remembers the full one; Run looks it up by name.
//
// ports.Verifiers returns a SuiteResult, which cannot say RISK. An unapproved
// verifier therefore comes back with status error and the reason
// unapproved_verifier in the attempt error, so no caller can read it as a pass.
// Callers that need the Outcome call Runner.Run.
type Port struct {
	runner *Runner

	mu     sync.Mutex
	loaded map[string]Manifest
}

var _ ports.Verifiers = (*Port)(nil)

// NewPort returns the ports.Verifiers implementation for r.
func NewPort(r *Runner) *Port { return &Port{runner: r, loaded: map[string]Manifest{}} }

// Load implements ports.Verifiers. path is a verifier.json file or its folder.
func (p *Port) Load(ctx context.Context, path string) (common.VerifierManifest, error) {
	if err := ctx.Err(); err != nil {
		return common.VerifierManifest{}, err
	}
	m, err := Load(path)
	if err != nil {
		return common.VerifierManifest{}, err
	}
	p.mu.Lock()
	p.loaded[m.Name] = m
	p.mu.Unlock()
	cm := m.Common()
	if p.runner.opts.Registry != nil {
		if rec, err := p.runner.Register(ctx, m); err == nil {
			cm.Approved = rec.Approved
		}
	}
	return cm, nil
}

// Run implements ports.Verifiers. A manifest without a name is ErrInvalid; one
// that Load did not return is an error result with reason tool_missing, because
// the registered form cannot say how to run the tool.
func (p *Port) Run(ctx context.Context, session ports.Session, manifest common.VerifierManifest, inputs map[string]string) (common.SuiteResult, error) {
	if strings.TrimSpace(manifest.Name) == "" {
		return common.SuiteResult{}, fmt.Errorf("%w: verifier manifest has no name", ports.ErrInvalid)
	}
	p.mu.Lock()
	m, ok := p.loaded[manifest.Name]
	p.mu.Unlock()
	if !ok {
		return common.SuiteResult{
			SkillKey: SkillKey,
			Status:   common.TestStatusError,
			Tests: []common.TestResult{newResult(manifest.Name+"/"+string(ReasonToolMissing), manifest.Name, common.TestStatusError, 0,
				string(ReasonToolMissing)+": verifier "+manifest.Name+" was not loaded; call Load first")},
		}, nil
	}
	res, err := p.runner.Run(ctx, session, m, inputs)
	if err != nil {
		return common.SuiteResult{}, err
	}
	suite := res.Suite
	if res.Outcome == OutcomeRisk {
		suite.Status = common.TestStatusError
		tests := make([]common.TestResult, len(suite.Tests))
		for i, t := range suite.Tests {
			t.Status = common.TestStatusError
			t.Attempts = append([]common.Attempt(nil), t.Attempts...)
			t.Attempts = append(t.Attempts, common.Attempt{N: len(t.Attempts) + 1, Status: common.TestStatusError, Error: string(res.Reason)})
			tests[i] = t
		}
		suite.Tests = tests
	}
	return suite, nil
}
