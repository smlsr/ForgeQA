package s08author

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/rs/zerolog"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/harness"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/integrity"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/library"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/otel"
)

// CheckFunc runs integrity. The worker needs the package's own options (mode,
// scope files, base ref) that the narrow ports.Integrity cannot carry, so the
// default is integrity.Check.
type CheckFunc func(ctx context.Context, workspace string, diff common.DiffResult, opts integrity.Options) (integrity.Report, error)

// Deps are the ports the worker uses. Sandbox, Harness, Git and Scm are required.
type Deps struct {
	Sandbox ports.Sandbox
	Harness ports.Harness
	Git     ports.Git
	Scm     ports.Scm
	// Library receives the new tests as candidates; optional.
	Library ports.Library
	// Ledger receives the model cost; optional.
	Ledger ports.LedgerSink
	// Evidence and Bundle store diff.patch; both optional.
	Evidence ports.Evidence
	Bundle   ports.BundleWriter
	// Check defaults to integrity.Check.
	Check CheckFunc
}

// Config tunes the worker.
type Config struct {
	// WorkDir is the folder the checkouts are made in; default the system temp dir.
	WorkDir string
	// Remote is the git remote pushed to; default origin.
	Remote string
	// Image is the sandbox image.
	Image string
	// ProxyURL is the model proxy endpoint handed to the sandbox environment.
	ProxyURL string
	// TimeoutMin is the sandbox time limit; default 30.
	TimeoutMin int
	// ExecEnv is added to the environment of the subset run.
	ExecEnv map[string]string
	// SubsetTimeoutSec bounds the subset run; default 900.
	SubsetTimeoutSec int
	// Thresholds are the integrity limits.
	Thresholds integrity.Thresholds
	// Mutation, when set, adds the mutation smoke to the integrity checks.
	Mutation integrity.MutationRunner
	Logger   zerolog.Logger
}

// Worker authors the tests of one authoring ticket at a time.
type Worker struct {
	deps Deps
	cfg  Config
}

// NewWorker checks the required ports and returns a worker.
func NewWorker(deps Deps, cfg Config) (*Worker, error) {
	switch {
	case deps.Sandbox == nil:
		return nil, errors.New("s08author: a sandbox is required")
	case deps.Harness == nil:
		return nil, errors.New("s08author: a harness is required")
	case deps.Git == nil:
		return nil, errors.New("s08author: a git port is required")
	case deps.Scm == nil:
		return nil, errors.New("s08author: an scm port is required")
	}
	if deps.Check == nil {
		deps.Check = integrity.Check
	}
	if cfg.Remote == "" {
		cfg.Remote = "origin"
	}
	if cfg.TimeoutMin <= 0 {
		cfg.TimeoutMin = 30
	}
	if cfg.SubsetTimeoutSec <= 0 {
		cfg.SubsetTimeoutSec = 900
	}
	return &Worker{deps: deps, cfg: cfg}, nil
}

// Cleanup removes the checkout of a result.
func (w *Worker) Cleanup(r Result) {
	if r.Workdir != "" {
		_ = os.RemoveAll(r.Workdir)
	}
}

func (in Input) validate() error {
	switch {
	case in.Run.ID == "" || in.Run.ProjectID == "" || in.Run.TicketRef == "" || in.Run.Pass < 1:
		return errors.New("s08author: the run needs id, projectId, ticketRef and pass")
	case in.Repo.URL == "":
		return errors.New("s08author: the repository url is required")
	case in.Repo.BaseBranch == "":
		return errors.New("s08author: the base branch is required")
	case in.TestFix() && len(in.ScopeFiles) == 0:
		return errors.New("s08author: test_fix needs the files it may change")
	}
	return nil
}

func (in Input) ref() string {
	switch {
	case in.Continue:
		return in.Branch()
	case in.Forge != nil && in.Forge.RunBranch != "":
		return in.Forge.RunBranch
	case in.Repo.Ref != "":
		return in.Repo.Ref
	}
	return in.Repo.BaseBranch
}

func skillManifests(bundles []harness.SkillBundle) []common.SkillManifest {
	out := make([]common.SkillManifest, 0, len(bundles))
	for _, b := range bundles {
		out = append(out, b.Manifest)
	}
	return out
}

type run struct {
	w      *Worker
	in     Input
	log    zerolog.Logger
	res    Result
	scope  common.WriteScope
	co     *checkout
	denied []string
}

// Author works one authoring ticket. It returns an error only when it cannot
// work at all (bad input, a failed sandbox start, a cancelled context). Every
// other outcome, including a rejected change, is a Result.
func (w *Worker) Author(ctx context.Context, in Input) (Result, error) {
	if err := in.validate(); err != nil {
		return Result{}, err
	}
	r := &run{w: w, in: in}
	r.log = w.cfg.Logger.With().Str("module", "s08author").Str("run_id", in.Run.ID).
		Str("project_id", in.Run.ProjectID).Str("ticket_ref", in.Run.TicketRef).Logger()
	r.res.Status = common.StageStatusOk
	r.res.Output = AuthoringResult{
		FilesChanged: []string{}, TestsAdded: []string{}, TestsAmended: []string{}, Integrity: []common.IntegrityCheck{},
		Outcome: OutcomePass,
	}
	return r.author(ctx)
}

func (r *run) fail(reason, detail string) (Result, error) {
	r.res.Status = common.StageStatusFail
	r.res.Output.Outcome = OutcomeFail
	r.res.Output.Reason = reason
	r.res.Output.Detail = detail
	r.log.Warn().Str("reason", reason).Msg("s08_failed")
	return r.res, nil
}

func (r *run) author(ctx context.Context) (Result, error) {
	in, w := r.in, r.w
	skills := skillManifests(in.Task.Skills)
	scope, skillPaths := effectiveScope(in.Scope, skills)
	if len(scope.Allow) == 0 {
		return r.fail(ReasonNoWriteScope, "neither the project nor the selected skills allow any path")
	}
	r.scope = scope

	ti := in.Task
	ti.AllowedPaths = scope.Allow
	if len(in.Ticket.Outputs) > 0 {
		ti.AllowedPaths = in.Ticket.Outputs
	}
	if in.TestFix() {
		ti.Mode, ti.Instruction, ti.ScopeFiles = harness.ModeTestFix, in.Instruction, in.ScopeFiles
	}
	task, err := harness.BuildTask(ti)
	if err != nil {
		return r.fail(ReasonInvalidTask, err.Error())
	}

	session, err := w.deps.Sandbox.Start(ctx, common.SandboxSpec{
		Image: w.cfg.Image, RepoURL: in.Repo.URL, Ref: in.ref(),
		Env:        w.sandboxEnv(),
		WriteScope: sandboxScope(scope), TimeoutMin: w.cfg.TimeoutMin,
	})
	if err != nil {
		return Result{}, fmt.Errorf("s08author: start the sandbox: %w", err)
	}
	defer func() { _ = session.Close(context.WithoutCancel(ctx)) }()

	hctx, meter := harness.WithMeter(ctx)
	started := time.Now()
	_, herr := w.deps.Harness.Run(hctx, session, task)
	usage := meter.Usage()
	if usage.WallMs == 0 {
		usage.WallMs = time.Since(started).Milliseconds()
	}
	r.res.Output.CostUsdMicros = usage.CostUsdMicros
	r.ledger(ctx, usage)
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}

	switch {
	case herr == nil:
	case errors.Is(herr, ports.ErrPolicyDenied):
		r.denied = deniedPaths(herr)
		r.log.Warn().Int("denied", len(r.denied)).Msg("s08_writes_denied_at_the_tool_boundary")
	case errors.Is(herr, harness.ErrNoResult):
		return r.fail(ReasonNoResult, "the harness finished without writing RESULT.json")
	case errors.Is(herr, harness.ErrBadResult):
		return r.fail(ReasonBadResult, herr.Error())
	default:
		return r.fail(ReasonHarnessFailed, herr.Error())
	}
	if herr == nil {
		hres, err := harness.ReadResult(ctx, session)
		if err != nil {
			if errors.Is(err, harness.ErrNoResult) {
				return r.fail(ReasonNoResult, "the harness finished without writing RESULT.json")
			}
			return r.fail(ReasonBadResult, err.Error())
		}
		r.res.Output.Summary = hres.Summary
		r.res.Output.OpenQuestions = hres.OpenQuestions
	}

	diff, err := session.Diff(ctx)
	if err != nil {
		return Result{}, fmt.Errorf("s08author: diff the sandbox: %w", err)
	}
	files := authoredFiles(diff.Files)
	patch := filterPatch(diff.Patch)
	if len(files) == 0 && len(r.denied) == 0 {
		return r.fail(ReasonNoChanges, "the harness changed no file")
	}

	co, err := r.materialise(ctx, session, files)
	if err != nil {
		if errors.Is(err, errUnsafePath) {
			r.denied = append(r.denied, err.Error())
			return r.reject(ReasonWriteScope, err.Error())
		}
		return r.fail(ReasonUnreadableChange, err.Error())
	}
	r.co = co
	r.res.Workdir = co.dir

	subsetFailure := ""
	if len(r.denied) == 0 && len(outOfScope(scope, files)) == 0 {
		subsetFailure, err = r.runSubset(ctx, session, skills, files)
		if err != nil {
			return Result{}, err
		}
	}

	report, err := w.deps.Check(ctx, co.dir, common.DiffResult{Files: files, Patch: patch}, r.integrityOptions(scope, skillPaths))
	if err != nil {
		return Result{}, fmt.Errorf("s08author: integrity: %w", err)
	}
	r.res.Output.Integrity = report.Common().Checks
	for _, d := range r.denied {
		r.res.Output.Integrity = append(r.res.Output.Integrity, common.IntegrityCheck{Check: "tool_boundary", Passed: false, Details: "denied by policy: " + d})
	}
	if subsetFailure != "" {
		r.res.Output.Integrity = append(r.res.Output.Integrity, common.IntegrityCheck{Check: "subset_run", Passed: false, Details: "risk: " + subsetFailure})
	}

	failed := report.Failed()
	for _, c := range r.res.Output.Integrity {
		if !c.Passed {
			otel.Counter("forgeqa_integrity_failures_total").Add(ctx, 1, otel.Labels{"check": c.Check})
		}
	}
	var names []string
	violation, scopeOnly, riskOnly := len(r.denied) > 0, true, true
	for _, c := range failed {
		names = append(names, c.Name)
		switch c.Name {
		case integrity.CheckAllowlist, integrity.CheckPostHocDiff:
			violation = true
		}
		if c.Name != integrity.CheckScope {
			scopeOnly = false
		}
		if c.Severity != integrity.SeverityRisk {
			riskOnly = false
		}
	}
	switch {
	case violation:
		return r.reject(ReasonWriteScope, strings.Join(append(failedDetails(failed), r.denied...), "; "))
	case len(failed) > 0 && scopeOnly && in.TestFix():
		extra := r.extraFiles(files)
		if rerr := co.revert(extra...); rerr != nil {
			return r.reject(ReasonIntegrity, "cannot revert "+strings.Join(extra, ", ")+": "+rerr.Error())
		}
		r.res.Output.Reverted = extra
		r.res.Output.Outcome, r.res.Output.Reason = OutcomeRisk, ReasonScopeReverted
		r.res.Output.Detail = "reverted outside the test_fix scope: " + strings.Join(extra, ", ")
		files = keepFiles(files, extra)
	case len(failed) > 0 && !riskOnly:
		return r.reject(ReasonIntegrity, "failed checks: "+strings.Join(names, ", "))
	case len(failed) > 0:
		r.res.Output.Outcome, r.res.Output.Reason = OutcomeRisk, "integrity_risk"
		r.res.Output.Detail = "risk checks: " + strings.Join(names, ", ")
	}
	if subsetFailure != "" && r.res.Output.Outcome == OutcomePass {
		r.res.Output.Outcome, r.res.Output.Reason, r.res.Output.Detail = OutcomeRisk, ReasonSubsetFailed, subsetFailure
	}
	if len(files) == 0 {
		return r.reject(ReasonNoChanges, "nothing is left after the out-of-scope files were reverted")
	}
	r.fillFiles(files)
	patch = r.patchOf(patch, files)
	r.res.Patch = patch
	r.storePatch(ctx, patch)

	if res, ok := r.publish(ctx, files); !ok {
		return res, nil
	}
	r.register(ctx, skills, files)
	r.log.Info().Str("outcome", string(r.res.Output.Outcome)).Int("files", len(files)).Str("branch", r.res.Output.Branch).Msg("s08_authored")
	return r.res, nil
}

func (w *Worker) sandboxEnv() map[string]string {
	env := map[string]string{}
	if w.cfg.ProxyURL != "" {
		env["QA_MODEL_PROXY_URL"] = w.cfg.ProxyURL
	}
	return env
}

func deniedPaths(err error) []string {
	var de *harness.DeniedWritesError
	if errors.As(err, &de) {
		return append([]string(nil), de.Paths...)
	}
	return []string{err.Error()}
}

func failedDetails(failed []integrity.CheckResult) []string {
	var out []string
	for _, c := range failed {
		out = append(out, c.Name+": "+strings.Join(c.Details, " | "))
	}
	return out
}

// reject reverts everything applied to the checkout and ends the run as failed.
// Nothing is committed or pushed.
func (r *run) reject(reason, detail string) (Result, error) {
	if r.co != nil {
		paths, err := r.co.revertAll()
		r.res.Output.Reverted = paths
		if err != nil {
			detail += " (revert: " + err.Error() + ")"
		}
	}
	return r.fail(reason, detail)
}

func (r *run) ledger(ctx context.Context, u harness.Usage) {
	if r.w.deps.Ledger == nil {
		return
	}
	err := r.w.deps.Ledger.Append(ctx, common.LedgerEntry{
		ProjectID: r.in.Run.ProjectID, RunID: r.in.Run.ID, Kind: "model", Stage: common.StageS08,
		Model: harness.ModelName, TicketRef: r.in.Run.TicketRef,
		TokensIn: u.TokensIn, TokensOut: u.TokensOut, CostUsdMicros: u.CostUsdMicros, WallMs: u.WallMs,
	})
	if err != nil {
		r.log.Error().Err(err).Msg("s08_ledger_failed")
	}
}

// materialise clones the repository and applies the authored files to it.
func (r *run) materialise(ctx context.Context, session ports.Session, files []common.ChangedFile) (*checkout, error) {
	w, in := r.w, r.in
	dir, err := os.MkdirTemp(w.cfg.WorkDir, "s08-"+in.Run.ID+"-")
	if err != nil {
		return nil, fmt.Errorf("s08author: checkout dir: %w", err)
	}
	r.res.Workdir = dir
	if err := w.deps.Git.Clone(ctx, in.Repo.URL, dir, in.ref()); err != nil {
		return nil, fmt.Errorf("s08author: clone: %w", err)
	}
	base, err := w.deps.Git.HeadSha(ctx, dir)
	if err != nil {
		return nil, fmt.Errorf("s08author: head: %w", err)
	}
	co := newCheckout(dir, base)

	var paths []string
	for _, f := range files {
		if f.Status != "deleted" {
			paths = append(paths, f.Path)
		}
	}
	content := map[string][]byte{}
	if len(paths) > 0 {
		arts, err := session.Collect(ctx, paths)
		if err != nil {
			return nil, fmt.Errorf("s08author: collect: %w", err)
		}
		for _, a := range arts {
			content[a.Path] = a.Data
		}
	}
	for _, p := range paths {
		if _, ok := content[p]; !ok {
			return nil, fmt.Errorf("%w: %s is changed but is not a regular file", errUnsafePath, p)
		}
	}
	if err := co.apply(files, content); err != nil {
		_, _ = co.revertAll()
		return nil, err
	}
	return co, nil
}

func (r *run) integrityOptions(scope common.WriteScope, skillPaths []string) integrity.Options {
	cfg := r.w.cfg
	opts := integrity.Options{
		IntegrityOptions: common.IntegrityOptions{WriteScope: common.WriteScope{Allow: r.in.Scope.Allow, Deny: scope.Deny}},
		SkillOutputPaths: skillPaths,
		Thresholds:       cfg.Thresholds,
		BaseRef:          r.co.base,
		Mutation:         cfg.Mutation,
	}
	if cfg.Mutation == nil {
		opts.Checks = integrity.PreCommitChecks()
	}
	if r.in.TestFix() {
		opts.Mode, opts.ScopeFiles = integrity.ModeTestFix, r.in.ScopeFiles
	}
	return opts
}

// extraFiles lists the changed files outside the test_fix scope.
func (r *run) extraFiles(files []common.ChangedFile) []string {
	var out []string
	for _, f := range files {
		for _, p := range []string{f.Path, f.OldPath} {
			if p != "" && !matchAny(r.in.ScopeFiles, p) {
				out = append(out, p)
			}
		}
	}
	return uniqueSorted(out)
}

func keepFiles(files []common.ChangedFile, reverted []string) []common.ChangedFile {
	drop := map[string]bool{}
	for _, p := range reverted {
		drop[p] = true
	}
	var out []common.ChangedFile
	for _, f := range files {
		if drop[f.Path] || (f.OldPath != "" && drop[f.OldPath]) {
			continue
		}
		out = append(out, f)
	}
	return out
}

func uniqueSorted(in []string) []string {
	set := map[string]bool{}
	for _, s := range in {
		set[s] = true
	}
	return sortedSet(set)
}

// fillFiles records the changed, added and amended files of the result.
func (r *run) fillFiles(files []common.ChangedFile) {
	o := &r.res.Output
	for _, f := range files {
		o.FilesChanged = append(o.FilesChanged, f.Path)
		if !isTestFile(f.Path) {
			continue
		}
		switch f.Status {
		case "added":
			o.TestsAdded = append(o.TestsAdded, f.Path)
		case "modified", "renamed":
			o.TestsAmended = append(o.TestsAmended, f.Path)
		}
	}
	sort.Strings(o.FilesChanged)
	sort.Strings(o.TestsAdded)
	sort.Strings(o.TestsAmended)
}

// patchOf returns the patch of the files that stay in the change. When nothing
// was reverted it is the sandbox patch as is.
func (r *run) patchOf(patch string, files []common.ChangedFile) string {
	if len(r.res.Output.Reverted) == 0 {
		return patch
	}
	keep := map[string]bool{}
	for _, f := range files {
		keep[f.Path] = true
	}
	const marker = "diff --git "
	var out strings.Builder
	skip := false
	for _, line := range strings.SplitAfter(patch, "\n") {
		if strings.HasPrefix(line, marker) {
			_, b, _ := strings.Cut(strings.TrimRight(line, "\n"), " b/")
			skip = !keep[b]
		}
		if !skip {
			out.WriteString(line)
		}
	}
	return out.String()
}

// storePatch writes diff.patch to the bundle and the evidence store, best effort.
func (r *run) storePatch(ctx context.Context, patch string) {
	d := r.w.deps
	r.res.Output.DiffKey = "diff.patch"
	if d.Bundle != nil {
		if _, err := d.Bundle.PutFile(ctx, r.in.Run.ID, "diff.patch", bytes.NewReader([]byte(patch))); err != nil {
			r.log.Error().Err(err).Msg("s08_bundle_diff_failed")
		}
	}
	if d.Evidence != nil {
		ref, err := d.Evidence.Save(ctx, r.in.Run, "diff", "diff.patch", bytes.NewReader([]byte(patch)))
		if err != nil {
			r.log.Error().Err(err).Msg("s08_evidence_diff_failed")
			return
		}
		r.res.Output.DiffKey = ref.Key
	}
}

// runSubset runs the tests the harness wrote, in the sandbox. It returns the
// reason the subset did not pass, or "".
func (r *run) runSubset(ctx context.Context, session ports.Session, skills []common.SkillManifest, files []common.ChangedFile) (string, error) {
	var tests []string
	for _, f := range files {
		if f.Status != "deleted" && isTestFile(f.Path) {
			tests = append(tests, f.Path)
		}
	}
	for _, argv := range SubsetCommands(skills, tests) {
		out, err := session.Exec(ctx, argv, common.ExecOptions{Env: r.w.cfg.ExecEnv, TimeoutSec: r.w.cfg.SubsetTimeoutSec})
		if err != nil {
			if ctx.Err() != nil {
				return "", ctx.Err()
			}
			return fmt.Sprintf("%s: %v", strings.Join(argv, " "), err), nil
		}
		if out.ExitCode != 0 {
			return fmt.Sprintf("%s exited %d: %s", strings.Join(argv, " "), out.ExitCode, tailOf(out.Stdout+out.Stderr, 600)), nil
		}
		r.log.Info().Str("command", strings.Join(argv, " ")).Msg("s08_subset_passed")
	}
	return "", nil
}

func tailOf(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) > n {
		s = s[len(s)-n:]
	}
	return strings.ReplaceAll(s, "\n", " ")
}

// publish commits the change, pushes it and opens or updates the pull request.
// ok is false when the result is final.
func (r *run) publish(ctx context.Context, files []common.ChangedFile) (Result, bool) {
	w, in, o := r.w, r.in, &r.res.Output
	d := w.deps
	branch := in.Branch()
	forge := in.Forge != nil && in.Forge.RunBranch != ""
	o.Branch = branch
	stop := func(reason string, err error) (Result, bool) {
		res, _ := r.fail(reason, err.Error())
		return res, false
	}

	if !in.Continue && !forge {
		if err := d.Scm.CreateBranch(ctx, branch, in.Repo.BaseBranch); err != nil {
			return stop(ReasonPushFailed, fmt.Errorf("create branch on the scm: %w", err))
		}
		if err := d.Git.CreateBranch(ctx, r.co.dir, branch); err != nil {
			return stop(ReasonCommitFailed, fmt.Errorf("create branch: %w", err))
		}
	}
	var paths []string
	for _, f := range files {
		paths = append(paths, f.Path)
		if f.OldPath != "" {
			paths = append(paths, f.OldPath)
		}
	}
	if err := d.Git.Add(ctx, r.co.dir, paths...); err != nil {
		return stop(ReasonCommitFailed, fmt.Errorf("stage: %w", err))
	}
	sha, err := d.Git.Commit(ctx, r.co.dir, commitMessage(in, o), map[string]string{
		"Forge-Ticket":  in.Run.TicketRef,
		"Forge-QA-Pass": itoa(in.Run.Pass),
	})
	if err != nil {
		return stop(ReasonCommitFailed, err)
	}
	o.Commit = sha
	if err := d.Git.Push(ctx, r.co.dir, w.cfg.Remote, branch); err != nil {
		return stop(ReasonPushFailed, err)
	}

	body := prBody(in, o)
	switch {
	case forge:
		if in.Forge.PRID != "" {
			if _, err := d.Scm.UpsertPRComment(ctx, in.Forge.PRID, commentMarker(in), body); err != nil {
				return stop(ReasonPRFailed, err)
			}
		}
	default:
		var pr common.PullRequest
		var found bool
		if in.Continue {
			var err error
			if pr, found, err = r.openPR(ctx, branch); err != nil {
				return stop(ReasonPRFailed, err)
			}
		}
		if !found {
			var err error
			pr, err = d.Scm.OpenPR(ctx, branch, in.Repo.BaseBranch, fmt.Sprintf("QA: %s pass %d", in.Run.TicketRef, in.Run.Pass), body)
			if err != nil {
				return stop(ReasonPRFailed, err)
			}
		}
		o.PRURL = pr.URL
		if _, err := d.Scm.UpsertPRComment(ctx, pr.ID, commentMarker(in), body); err != nil {
			return stop(ReasonPRFailed, err)
		}
	}
	return r.res, true
}

// openPR finds the open pull request an earlier ticket of the run opened for
// the pass branch, so a continuing ticket updates it instead of opening another.
func (r *run) openPR(ctx context.Context, branch string) (common.PullRequest, bool, error) {
	prs, err := r.w.deps.Scm.ListPRs(ctx)
	if err != nil {
		return common.PullRequest{}, false, err
	}
	for _, p := range prs {
		if p.Head == branch && (p.State == "" || p.State == "open") {
			return p, true, nil
		}
	}
	return common.PullRequest{}, false, nil
}

func commentMarker(in Input) string { return "forge-qa:s08:" + in.Run.TicketRef }

func commitMessage(in Input, o *AuthoringResult) string {
	subject := fmt.Sprintf("QA: %s pass %d: author tests", in.Run.TicketRef, in.Run.Pass)
	if len(o.TestsAdded)+len(o.TestsAmended) > 0 {
		subject = fmt.Sprintf("QA: %s pass %d: %d tests added, %d amended", in.Run.TicketRef, in.Run.Pass, len(o.TestsAdded), len(o.TestsAmended))
	}
	body := strings.TrimSpace(o.Summary)
	if body == "" {
		return subject
	}
	return subject + "\n\n" + body
}

func prBody(in Input, o *AuthoringResult) string {
	var b strings.Builder
	if s := strings.TrimSpace(in.PRBody); s != "" {
		b.WriteString(s + "\n\n")
	}
	fmt.Fprintf(&b, "**S08 authoring, pass %d**\n\n", in.Run.Pass)
	if o.Summary != "" {
		b.WriteString(strings.TrimSpace(o.Summary) + "\n\n")
	}
	for _, t := range o.TestsAdded {
		fmt.Fprintf(&b, "- added `%s`\n", t)
	}
	for _, t := range o.TestsAmended {
		fmt.Fprintf(&b, "- amended `%s`\n", t)
	}
	if len(o.Integrity) > 0 {
		b.WriteString("\n| Integrity check | Result |\n|---|---|\n")
		for _, c := range o.Integrity {
			res := "pass"
			if !c.Passed {
				res = "fail"
			}
			fmt.Fprintf(&b, "| %s | %s |\n", c.Check, res)
		}
	}
	if o.Outcome == OutcomeRisk {
		fmt.Fprintf(&b, "\nRISK: %s\n", o.Detail)
	}
	return b.String()
}

// register records the new and amended tests as library candidates. A failure
// is logged: the tests are already pushed.
func (r *run) register(ctx context.Context, skills []common.SkillManifest, files []common.ChangedFile) {
	lib := r.w.deps.Library
	if lib == nil {
		return
	}
	var acs []string
	for _, c := range r.in.Task.Cases {
		acs = append(acs, c.ACIDs...)
	}
	acs = uniqueSorted(acs)
	for _, f := range files {
		if f.Status == "deleted" || !isTestFile(f.Path) {
			continue
		}
		abs, err := r.co.resolve(f.Path)
		if err != nil {
			continue
		}
		data, err := os.ReadFile(abs)
		if err != nil {
			r.log.Error().Err(err).Str("path", f.Path).Msg("s08_register_read_failed")
			continue
		}
		_, err = lib.Register(ctx, common.TestAsset{
			ProjectID: r.in.Run.ProjectID, SkillKey: ownerSkill(skills, f.Path), Path: f.Path, Name: path.Base(f.Path),
			Fingerprint: library.Fingerprint(data), Origin: common.AssetOriginRun, Approval: common.AssetApprovalCandidate,
			Kind: common.AssetKindTest, Reusable: true,
			Provenance: &common.AssetProvenance{RunID: r.in.Run.ID, TicketRef: r.in.Run.TicketRef, StepsRev: r.in.StepsRev, ACIDs: acs},
		})
		if err != nil {
			r.log.Error().Err(err).Str("path", f.Path).Msg("s08_register_failed")
		}
	}
}

func ownerSkill(skills []common.SkillManifest, p string) string {
	for _, s := range skills {
		if matchesOutput(s, p) {
			return s.Key
		}
	}
	if len(skills) > 0 {
		return skills[0].Key
	}
	return "unknown"
}
