package learn

import (
	"context"
	"fmt"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// OnRunFinished is the S11 hook. For the run's project it proposes the gaps the
// run hit, looks for recurring classified failures and promotes or demotes
// experimental skills. It does not call a model, so a run finishes quickly;
// the verifier and template detectors run in the nightly job. Every step runs
// even when an earlier one fails; the errors come back joined with what was done.
func (e *Engine) OnRunFinished(ctx context.Context, run common.Run) (Report, error) {
	if run.ID == "" || run.ProjectID == "" {
		return Report{}, invalid("a finished run needs an id and a project id")
	}
	var rep Report
	var errs []error

	gaps, err := e.deps.Source.RunGaps(ctx, run)
	if err != nil {
		errs = append(errs, fmt.Errorf("learn: read gaps of run %s: %w", run.ID, err))
	}
	for _, g := range gaps {
		g.ProjectID = run.ProjectID
		r, err := e.proposeGap(ctx, run.ID, g)
		rep.add(r)
		if err != nil {
			errs = append(errs, err)
		}
	}
	r, err := e.detectFailurePatterns(ctx, run.ProjectID)
	rep.add(r)
	if err != nil {
		errs = append(errs, err)
	}
	promos, err := e.PromoteSkills(ctx, run.ProjectID)
	rep.Promotions = append(rep.Promotions, promos...)
	if err != nil {
		errs = append(errs, err)
	}
	return rep, joinErrors(errs)
}

// Nightly runs every detector for every project the Source lists: the same
// steps as OnRunFinished plus repeated verifiers and template patterns, which
// need the model. A failing project does not stop the others.
func (e *Engine) Nightly(ctx context.Context) (Report, error) {
	projects, err := e.deps.Source.Projects(ctx)
	if err != nil {
		return Report{}, fmt.Errorf("learn: list projects: %w", err)
	}
	var rep Report
	var errs []error
	for _, p := range projects {
		r, err := e.NightlyProject(ctx, p)
		rep.add(r)
		if err != nil {
			errs = append(errs, err)
		}
	}
	return rep, joinErrors(errs)
}

// NightlyProject runs the nightly detectors for one project.
func (e *Engine) NightlyProject(ctx context.Context, projectID string) (Report, error) {
	if projectID == "" {
		return Report{}, invalid("nightly learning needs a project id")
	}
	var rep Report
	var errs []error
	for _, step := range []func(context.Context, string) (Report, error){
		e.detectRepeatedVerifiers, e.detectPatterns, e.detectFailurePatterns,
	} {
		r, err := step(ctx, projectID)
		rep.add(r)
		if err != nil {
			errs = append(errs, err)
		}
	}
	promos, err := e.PromoteSkills(ctx, projectID)
	rep.Promotions = append(rep.Promotions, promos...)
	if err != nil {
		errs = append(errs, err)
	}
	return rep, joinErrors(errs)
}
