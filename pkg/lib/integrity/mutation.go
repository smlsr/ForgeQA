package integrity

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"
)

// MutationRequest asks a runner for one mutation smoke run.
type MutationRequest struct {
	Workspace string
	// Language is go, js or python.
	Language string
	// Tool is gremlins, stryker or mutmut.
	Tool string
	// Files are the production files the new tests target, workspace-relative.
	Files []string
	// MaxMutants bounds the sample.
	MaxMutants int
	// Cap bounds the run; the context carries the same deadline.
	Cap time.Duration
}

// MutationResult is what a smoke run measured.
type MutationResult struct {
	Killed int `json:"killed"`
	Total  int `json:"total"`
}

// MutationRunner runs a mutation tool over production files. The tools live in
// the skill images, so the worker reaches them through this seam.
type MutationRunner interface {
	Run(ctx context.Context, req MutationRequest) (MutationResult, error)
}

var mutationTools = map[lang]string{langGo: "gremlins", langJS: "stryker", langPython: "mutmut"}

// ExecRunner runs a configured command per tool in the workspace. The command
// reads FORGE_QA_MUTATION_FILES (one path per line), FORGE_QA_MUTATION_MAX and
// FORGE_QA_MUTATION_TOOL, and prints a last line `{"killed":N,"total":M}`.
type ExecRunner struct {
	// Commands maps a tool name to its argv.
	Commands map[string][]string
}

// Run implements MutationRunner.
func (r ExecRunner) Run(ctx context.Context, req MutationRequest) (MutationResult, error) {
	argv := r.Commands[req.Tool]
	if len(argv) == 0 {
		return MutationResult{}, fmt.Errorf("no command configured for %s", req.Tool)
	}
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...) //nolint:gosec // argv is operator configuration
	cmd.Dir = req.Workspace
	cmd.Env = []string{
		"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME"), "LANG=C.UTF-8",
		"FORGE_QA_MUTATION_FILES=" + strings.Join(req.Files, "\n"),
		"FORGE_QA_MUTATION_MAX=" + strconv.Itoa(req.MaxMutants),
		"FORGE_QA_MUTATION_TOOL=" + req.Tool,
	}
	killTree(cmd)
	cmd.WaitDelay = 5 * time.Second
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return MutationResult{}, ctx.Err()
		}
		return MutationResult{}, fmt.Errorf("%s exited: %w", req.Tool, err)
	}
	var last string
	sc := bufio.NewScanner(&stdout)
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for sc.Scan() {
		if t := strings.TrimSpace(sc.Text()); t != "" {
			last = t
		}
	}
	var res MutationResult
	if err := json.Unmarshal([]byte(last), &res); err != nil {
		return MutationResult{}, fmt.Errorf("%s printed no summary line", req.Tool)
	}
	return res, nil
}

func (e *env) mutationCheck() CheckResult {
	changed := map[lang][]string{}
	for _, p := range e.pairs() {
		if p.deleted() || !p.newTest {
			continue
		}
		l := detectLang(p.file.Path)
		changed[l] = append(changed[l], p.file.Path)
	}
	if len(changed) == 0 {
		return pass(CheckMutation, "no test file changed")
	}
	langs := make([]lang, 0, len(changed))
	for l := range changed {
		langs = append(langs, l)
	}
	sort.Slice(langs, func(i, j int) bool { return langs[i] < langs[j] })

	var details []string
	failed := false
	for _, l := range langs {
		tool, ok := mutationTools[l]
		if !ok {
			details = append(details, fmt.Sprintf("%s: no mutation tool for this language; not applicable", l))
			continue
		}
		targets, missing := e.mutationTargets(l, changed[l])
		for _, m := range missing {
			details = append(details, fmt.Sprintf("%s: no production file found for %s; set MutationTargets", l, m))
			failed = true
		}
		if len(missing) > 0 || len(targets) == 0 {
			continue
		}
		if e.opts.Mutation == nil {
			details = append(details, fmt.Sprintf("%s: no mutation runner configured, so the new tests cannot be judged", l))
			failed = true
			continue
		}
		line, ok := e.runMutation(l, tool, targets)
		details = append(details, line)
		failed = failed || !ok
	}
	if failed {
		return fail(CheckMutation, SeverityRisk, details)
	}
	return pass(CheckMutation, details...)
}

func (e *env) runMutation(l lang, tool string, targets []string) (string, bool) {
	limit := time.Duration(e.th.MutationMinutesCap) * time.Minute
	ctx, cancel := context.WithTimeout(e.ctx, limit)
	defer cancel()
	res, err := e.opts.Mutation.Run(ctx, MutationRequest{
		Workspace: e.workspace, Language: l.String(), Tool: tool, Files: targets,
		MaxMutants: e.th.MutationSample, Cap: limit,
	})
	switch {
	case errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded):
		return fmt.Sprintf("%s: %s exceeded the %d minute cap", l, tool, e.th.MutationMinutesCap), false
	case err != nil:
		return fmt.Sprintf("%s: %s failed: %v", l, tool, err), false
	case res.Total <= 0:
		return fmt.Sprintf("%s: %s produced no mutants for %s", l, tool, strings.Join(targets, ", ")), false
	}
	score := float64(res.Killed) * 100 / float64(res.Total)
	if score+1e-9 >= e.th.MutationScore {
		return fmt.Sprintf("%s: %d/%d mutants killed (%s%%) >= %s (%s)", l, res.Killed, res.Total, trimFloat(score), trimFloat(e.th.MutationScore), tool), true
	}
	return fmt.Sprintf("%s: %d/%d mutants killed (%s%%) < %s (%s)", l, res.Killed, res.Total, trimFloat(score), trimFloat(e.th.MutationScore), tool), false
}

func trimFloat(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// mutationTargets returns the production files for the changed tests of one
// language and the tests for which none was found.
func (e *env) mutationTargets(l lang, tests []string) (targets, missing []string) {
	explicit := map[string]bool{}
	for _, t := range e.opts.MutationTargets {
		if c, ok := cleanRel(t); ok && detectLang(c) == l {
			explicit[c] = true
		}
	}
	if len(explicit) > 0 {
		for t := range explicit {
			targets = append(targets, t)
		}
		sort.Strings(targets)
		return targets, nil
	}
	seen := map[string]bool{}
	for _, t := range tests {
		found := ""
		for _, cand := range siblingCandidates(t) {
			if _, ok := e.src.After(cand); ok {
				found = cand
				break
			}
		}
		if found == "" {
			missing = append(missing, t)
			continue
		}
		if !seen[found] {
			seen[found] = true
			targets = append(targets, found)
		}
	}
	return targets, missing
}

// siblingCandidates names the production files that usually sit next to a test file.
func siblingCandidates(testPath string) []string {
	dir, base := path.Split(testPath)
	ext := path.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	var out []string
	switch detectLang(testPath) {
	case langGo:
		out = append(out, dir+strings.TrimSuffix(stem, "_test")+".go")
	case langJS:
		for _, marker := range []string{".test", ".spec"} {
			if strings.HasSuffix(stem, marker) {
				core := strings.TrimSuffix(stem, marker)
				out = append(out, dir+core+ext)
				for _, alt := range []string{".ts", ".tsx", ".js", ".jsx"} {
					if alt != ext {
						out = append(out, dir+core+alt)
					}
				}
			}
		}
	case langPython:
		switch {
		case strings.HasPrefix(stem, "test_"):
			out = append(out, dir+strings.TrimPrefix(stem, "test_")+".py")
		case strings.HasSuffix(stem, "_test"):
			out = append(out, dir+strings.TrimSuffix(stem, "_test")+".py")
		}
	}
	return out
}
