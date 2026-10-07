package integrity

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Checker implements ports.Integrity with fixed defaults for everything the
// port's options do not carry (thresholds, base ref, mutation runner).
type Checker struct {
	Defaults Options
}

var _ ports.Integrity = Checker{}

// NewChecker returns a Checker that applies defaults to every call.
func NewChecker(defaults Options) Checker { return Checker{Defaults: defaults} }

// Check implements ports.Integrity.
func (c Checker) Check(ctx context.Context, workspace string, diff common.DiffResult, opts common.IntegrityOptions) (common.IntegrityReport, error) {
	o := c.Defaults
	o.IntegrityOptions = opts
	report, err := Check(ctx, workspace, diff, o)
	if err != nil {
		return common.IntegrityReport{}, err
	}
	return report.Common(), nil
}

// env is the shared state of one Check call.
type env struct {
	ctx       context.Context
	workspace string
	files     []common.ChangedFile
	supplied  map[string]bool
	patch     patchInfo
	opts      Options
	th        Thresholds
	src       FileSource
	judge     scopeJudge
	pairCache []*testPair
	pairsDone bool
}

// Check runs the selected checks over diff in workspace and reports each one.
// It returns an error only for a cancelled context or invalid options; a check
// that cannot read or compute what it needs fails instead of passing.
func Check(ctx context.Context, workspace string, diff common.DiffResult, opts Options) (Report, error) {
	if err := ctx.Err(); err != nil {
		return Report{}, err
	}
	if strings.TrimSpace(workspace) == "" {
		return Report{}, errors.New("integrity: workspace is required")
	}
	selected, err := selectChecks(opts.Checks)
	if err != nil {
		return Report{}, err
	}
	abs, err := filepath.Abs(workspace)
	if err != nil {
		return Report{}, fmt.Errorf("integrity: %w", err)
	}
	patch := parsePatch(diff.Patch)
	files := mergeFiles(diff.Files, patch.changedFiles())
	e := &env{
		ctx: ctx, workspace: abs, files: files, patch: patch, opts: opts,
		th: opts.Thresholds.withDefaults(), supplied: map[string]bool{},
	}
	for _, f := range files {
		e.supplied[f.Path] = true
		if f.OldPath != "" {
			e.supplied[f.OldPath] = true
		}
	}
	e.src = opts.Files
	if e.src == nil {
		base := opts.BaseRef
		if base == "" {
			base = "HEAD"
		}
		e.src = defaultSource{ctx: ctx, workspace: abs, base: base, staged: opts.Staged, patched: patchedAdditions(files, patch)}
	}
	judge, judgeErr := newScopeJudge(abs, opts)
	e.judge = judge

	report := Report{Checks: make([]CheckResult, 0, len(selected)), DeniedWrites: []DeniedWrite{}}
	notes := []string{}
	if opts.SessionLog != "" {
		denied, err := readDeniedWrites(opts.SessionLog)
		if err != nil {
			notes = append(notes, fmt.Sprintf("warning: session log not read: %v", err))
		}
		report.DeniedWrites = denied
	}
	for _, name := range AllChecks() {
		if !selected[name] {
			continue
		}
		var res CheckResult
		switch {
		case (name == CheckAllowlist || name == CheckPostHocDiff) && judgeErr != nil:
			res = fail(name, SeverityFail, []string{fmt.Sprintf("cannot resolve the workspace: %v", judgeErr)})
		case name == CheckAllowlist:
			res = e.allowlistCheck()
			res.Details = append(res.Details, notes...)
			for _, d := range report.DeniedWrites {
				res.Details = append(res.Details, fmt.Sprintf("info: write to %q was denied at the tool boundary", d.Path))
			}
		case name == CheckTestRemoved:
			res = e.testRemovedCheck()
		case name == CheckAssertionDensity:
			res = e.densityCheck()
		case name == CheckSnapshots:
			res = e.snapshotsCheck()
		case name == CheckAntiPatterns:
			res = e.antiPatternsCheck()
		case name == CheckScope:
			res = e.scopeCheck()
		case name == CheckMutation:
			res = e.mutationCheck()
		case name == CheckPostHocDiff:
			res = e.postHocCheck()
		}
		if err := ctx.Err(); err != nil {
			return Report{}, err
		}
		report.Checks = append(report.Checks, res)
	}
	report.Passed = len(report.Checks) > 0
	for _, c := range report.Checks {
		if !c.Passed {
			report.Passed = false
		}
	}
	return report, nil
}

func selectChecks(names []string) (map[string]bool, error) {
	out := map[string]bool{}
	if len(names) == 0 {
		for _, n := range AllChecks() {
			out[n] = true
		}
		return out, nil
	}
	known := map[string]bool{}
	for _, n := range AllChecks() {
		known[n] = true
	}
	for _, n := range names {
		if !known[n] {
			return nil, fmt.Errorf("integrity: unknown check %q", n)
		}
		out[n] = true
	}
	return out, nil
}

// mergeFiles unions the supplied file list with the files the patch names, so a
// short list cannot hide a file the patch touches.
func mergeFiles(listed, fromPatch []common.ChangedFile) []common.ChangedFile {
	out := make([]common.ChangedFile, 0, len(listed)+len(fromPatch))
	seen := map[string]bool{}
	norm := func(f common.ChangedFile) common.ChangedFile {
		f.Path = filepath.ToSlash(f.Path)
		f.OldPath = filepath.ToSlash(f.OldPath)
		if f.OldPath == f.Path {
			f.OldPath = ""
		}
		return f
	}
	for _, f := range listed {
		f = norm(f)
		seen[f.Path] = true
		out = append(out, f)
	}
	for _, f := range fromPatch {
		f = norm(f)
		if !seen[f.Path] {
			seen[f.Path] = true
			out = append(out, f)
		}
	}
	return out
}

func patchedAdditions(files []common.ChangedFile, patch patchInfo) map[string]string {
	out := map[string]string{}
	for _, f := range files {
		if f.Status != "added" {
			continue
		}
		if pf := patch.byPath(f.Path); pf != nil && len(pf.added) > 0 {
			lines := make([]string, 0, len(pf.added))
			for _, l := range pf.added {
				lines = append(lines, l.text)
			}
			out[f.Path] = strings.Join(lines, "\n") + "\n"
		}
	}
	return out
}

func (e *env) allowlistCheck() CheckResult {
	findings := e.judge.allowlistFindings(e.files)
	if len(findings) > 0 {
		return fail(CheckAllowlist, SeverityFail, findings)
	}
	return pass(CheckAllowlist, fmt.Sprintf("%d changed paths are inside the write scope", countPaths(e.files)))
}

func countPaths(files []common.ChangedFile) int {
	n := 0
	for _, f := range files {
		n++
		if f.OldPath != "" {
			n++
		}
	}
	return n
}

func (e *env) postHocCheck() CheckResult {
	if !e.opts.Staged && !validRef(e.opts.BaseRef) {
		return fail(CheckPostHocDiff, SeverityFail, []string{"a base ref is required to recompute the diff from git"})
	}
	gd, err := DiffFromGit(e.ctx, e.workspace, e.opts.BaseRef, e.opts.HeadRef, e.opts.Staged)
	if err != nil {
		return fail(CheckPostHocDiff, SeverityFail, []string{fmt.Sprintf("cannot recompute the diff from git: %v", err)})
	}
	findings := e.judge.allowlistFindings(gd.Files)
	for _, f := range gd.Files {
		for _, p := range []string{f.Path, f.OldPath} {
			if p != "" && !e.supplied[p] {
				findings = append(findings, fmt.Sprintf("path %q changed in git but is missing from the supplied diff", p))
			}
		}
	}
	if len(findings) > 0 {
		return fail(CheckPostHocDiff, SeverityFail, findings)
	}
	return pass(CheckPostHocDiff, fmt.Sprintf("recomputed %d changed paths from git; all inside the write scope and in the supplied diff", countPaths(gd.Files)))
}
