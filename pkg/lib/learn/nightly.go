package learn

import (
	"context"
	"errors"
	"fmt"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Nightly is the nightly job for one project: it runs the repeated-verifier,
// authoring-pattern and failure-signature detectors over everything recorded
// and re-evaluates experimental skills. It returns the proposals it created. A
// detector that fails does not stop the others; the errors are joined.
func (e *Engine) Nightly(ctx context.Context, projectID string) ([]Proposal, error) {
	if projectID == "" {
		return nil, fmt.Errorf("%w: learn: a project id is required", ports.ErrInvalid)
	}
	var created []Proposal
	var errs []error
	for _, run := range []func(context.Context, string) ([]Proposal, error){e.detectVerifiers, e.detectPatterns, e.detectFailures} {
		ps, err := run(ctx, projectID)
		created = append(created, ps...)
		if err != nil {
			errs = append(errs, err)
		}
	}
	if e.d.Registry != nil {
		if _, err := e.Promote(ctx, projectID); err != nil {
			errs = append(errs, err)
		}
	}
	return created, errors.Join(errs...)
}
