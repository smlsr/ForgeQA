package skills

import (
	"context"
	"errors"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Params understood by Execute.
const (
	// ParamTargets substitutes {{targets}}: test targets, comma or space separated.
	ParamTargets = "targets"
	// ParamEnvURL substitutes {{envUrl}}: the base URL of the environment under test.
	ParamEnvURL = "envUrl"
	// ParamOutDir substitutes {{outDir}}: where the command writes evidence,
	// relative to the workspace. The default is .qa-out/<skillKey>.
	ParamOutDir = "outDir"
	// ParamCwd is the working directory of the command, relative to the workspace.
	ParamCwd = "cwd"
	// ParamProjectID and ParamKinds carry the run scope when the context has none.
	ParamProjectID = "projectId"
	ParamKinds     = "kinds"
)

// Report is the full outcome of one Execute: the suite result plus what the
// SuiteResult has no room for.
type Report struct {
	Suite common.SuiteResult
	// Warnings are optional evidence that is missing and similar soft findings.
	Warnings []string
	// Files are the evidence files with their content, for the evidence upload.
	Files []common.SandboxArtifact
	// ExitCode is the command's exit code.
	ExitCode int
	// Stdout and Stderr are the last 16 KiB of each.
	Stdout, Stderr string
}

const outputTail = 16 << 10

var placeholder = regexp.MustCompile(`\{\{\s*(targets|envUrl|outDir)\s*\}\}`)

var safeShell = regexp.MustCompile(`^[A-Za-z0-9_@%+=:,./~-]+$`)

func shellQuote(s string) string {
	if s == "" {
		return "''"
	}
	if safeShell.MatchString(s) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func checkValue(name, v string) error {
	if strings.ContainsAny(v, "\x00\r\n") {
		return invalid("param %s contains a control character", name)
	}
	return nil
}

func checkRelPath(name, v string) (string, error) {
	if err := checkValue(name, v); err != nil {
		return "", err
	}
	c := path.Clean(v)
	if path.IsAbs(c) || c == ".." || strings.HasPrefix(c, "../") {
		return "", invalid("param %s must be a path inside the workspace", name)
	}
	return c, nil
}

// substitute fills {{targets}}, {{envUrl}} and {{outDir}} in command. Values
// are shell-quoted unless they are plain words, paths or URLs without shell
// metacharacters, so a parameter can never add a command.
func substitute(command string, targets []string, envURL, outDir string) string {
	return placeholder.ReplaceAllStringFunc(command, func(tok string) string {
		switch placeholder.FindStringSubmatch(tok)[1] {
		case "targets":
			q := make([]string, len(targets))
			for i, t := range targets {
				q[i] = shellQuote(t)
			}
			return strings.Join(q, " ")
		case "envUrl":
			return shellQuote(envURL)
		}
		return shellQuote(outDir)
	})
}

func scopeWithParams(ctx context.Context, params map[string]string) (RunScope, error) {
	s := ScopeFrom(ctx)
	if s.ProjectID == "" {
		s.ProjectID = params[ParamProjectID]
	}
	if len(s.ApplicableKinds) == 0 {
		for _, k := range splitList(params[ParamKinds]) {
			kind, err := common.ParseTestKind(k)
			if err != nil {
				return s, invalid("param %s: %v", ParamKinds, err)
			}
			s.ApplicableKinds = append(s.ApplicableKinds, kind)
		}
	}
	return s, nil
}

func provesAny(proves []common.TestKind, kinds []common.TestKind) bool {
	for _, p := range proves {
		for _, k := range kinds {
			if p == k {
				return true
			}
		}
	}
	return false
}

// Execute implements the runtime half of ports.Skills: Run, reduced to the SuiteResult.
func (rt *Runtime) Execute(ctx context.Context, session ports.Session, skill common.SkillManifest, params map[string]string) (common.SuiteResult, error) {
	rep, err := rt.Run(ctx, session, skill, params)
	return rep.Suite, err
}

// Run executes the skill's command in the session and returns the Report.
//
// Q8 guard, before anything starts: the skill must be enabled for the run's
// project at its pinned version and must prove at least one of the run's
// applicable kinds; otherwise Run returns ErrNotApplicable, logs an integrity
// note and never starts a sandbox. The skill folder must still hash to its
// catalog digest (ErrDigestMismatch otherwise).
//
// The command runs through sh -c with {{targets}}, {{envUrl}} and {{outDir}}
// substituted, bounded by execution.timeoutMinutes, and at most
// execution.parallelism runs of one skill at a time. Evidence named in
// evidenceRules.required must exist after the command: a missing rule returns
// ErrEvidenceMissing naming it. A missing optional rule is a warning. A nil
// session starts one from the runtime's sandbox and closes it afterwards.
func (rt *Runtime) Run(ctx context.Context, session ports.Session, skill common.SkillManifest, params map[string]string) (Report, error) {
	scope, err := scopeWithParams(ctx, params)
	if err != nil {
		return Report{}, err
	}
	if scope.ProjectID == "" {
		return Report{}, rt.refuse(ctx, scope, skill.Key, "the run names no project")
	}
	sk, err := rt.reg.lookup(ctx, scope.ProjectID, skill.Key)
	if err != nil {
		var na *NotApplicableError
		if errors.As(err, &na) {
			return Report{}, rt.refuse(ctx, scope, skill.Key, na.Reason)
		}
		return Report{}, err
	}
	m := sk.Manifest
	if !provesAny(m.Proves, scope.ApplicableKinds) {
		return Report{}, rt.refuse(ctx, scope, m.Key, fmt.Sprintf("proves %v, the run needs %v", m.Proves, scope.ApplicableKinds))
	}
	if err := rt.reg.verify(ctx, sk); err != nil {
		return Report{}, err
	}
	if strings.TrimSpace(m.Execution.Command) == "" {
		return Report{}, invalid("skill %s has no execution.command", m.Key)
	}
	cmd, outDir, cwd, err := rt.buildCommand(m, params)
	if err != nil {
		return Report{}, err
	}
	release, err := rt.acquire(ctx, m.Key, m.Execution.Parallelism)
	if err != nil {
		return Report{}, err
	}
	defer release()

	if session == nil {
		session, err = rt.startSession(ctx, m, scope, common.SandboxSpec{WriteScope: common.WriteScope{Allow: []string{"**"}}})
		if err != nil {
			return Report{}, err
		}
		defer func() { _ = session.Close(context.WithoutCancel(ctx)) }()
	}
	return rt.runCommand(ctx, session, m, cmd, outDir, cwd, params)
}

func (rt *Runtime) buildCommand(m common.SkillManifest, params map[string]string) (cmd, outDir, cwd string, err error) {
	for _, k := range []string{ParamTargets, ParamEnvURL} {
		if err := checkValue(k, params[k]); err != nil {
			return "", "", "", err
		}
	}
	outDir = ".qa-out/" + m.Key
	if v := params[ParamOutDir]; v != "" {
		if outDir, err = checkRelPath(ParamOutDir, v); err != nil {
			return "", "", "", err
		}
	}
	if v := params[ParamCwd]; v != "" {
		if cwd, err = checkRelPath(ParamCwd, v); err != nil {
			return "", "", "", err
		}
	}
	cmd = substitute(m.Execution.Command, splitList(params[ParamTargets]), params[ParamEnvURL], outDir)
	return cmd, outDir, cwd, nil
}

func (rt *Runtime) runCommand(ctx context.Context, session ports.Session, m common.SkillManifest, cmd, outDir, cwd string, params map[string]string) (Report, error) {
	began := time.Now()
	opts := common.ExecOptions{Cwd: cwd, Env: map[string]string{
		"QA_OUT_DIR": outDir, "QA_ENV_URL": params[ParamEnvURL], "QA_TARGETS": strings.Join(splitList(params[ParamTargets]), " "),
	}}
	if t := m.Execution.TimeoutMinutes; t > 0 {
		opts.TimeoutSec = t * 60
	}
	out, err := session.Exec(ctx, []string{"sh", "-c", `mkdir -p "$QA_OUT_DIR"; ` + cmd}, opts)
	rep := Report{ExitCode: out.ExitCode, Stdout: tail(out.Stdout, outputTail), Stderr: tail(out.Stderr, outputTail)}
	rep.Suite = common.SuiteResult{SkillKey: m.Key, Status: common.TestStatusError, DurationMs: ms(time.Since(began))}
	if err != nil {
		return rep, fmt.Errorf("skills: run %s: %w", m.Key, err)
	}

	found, err := collectEvidence(ctx, session, append(append([]string(nil), m.EvidenceRules.Required...), m.EvidenceRules.Optional...))
	if err != nil {
		return rep, fmt.Errorf("skills: collect evidence of %s: %w", m.Key, err)
	}
	var missing []string
	for _, rule := range m.EvidenceRules.Required {
		if len(found[rule]) == 0 {
			missing = append(missing, rule)
		}
	}
	for _, rule := range m.EvidenceRules.Optional {
		if len(found[rule]) == 0 {
			w := fmt.Sprintf("optional evidence %q was not produced by %s", rule, m.Key)
			rep.Warnings = append(rep.Warnings, w)
			rt.opts.Logger.Warn().Str("skill_key", m.Key).Str("evidence", rule).Msg("skill_optional_evidence_missing")
		}
	}
	rep.Files, rep.Suite.Artifacts = flattenEvidence(found)
	if len(missing) > 0 {
		return rep, &EvidenceMissingError{Skill: m.Key, Missing: missing}
	}

	tests := junitTests(found["junit"])
	rep.Suite.Tests = tests
	rep.Suite.Status = common.TestStatusPass
	if out.ExitCode != 0 {
		rep.Suite.Status = common.TestStatusFail
	}
	for _, t := range tests {
		if t.Status == common.TestStatusFail || t.Status == common.TestStatusError {
			rep.Suite.Status = common.TestStatusFail
		}
	}
	rep.Suite.DurationMs = ms(time.Since(began))
	return rep, nil
}

func flattenEvidence(found map[string][]common.SandboxArtifact) ([]common.SandboxArtifact, []common.ArtifactRef) {
	kinds := make([]string, 0, len(found))
	for k := range found {
		kinds = append(kinds, k)
	}
	sort.Strings(kinds)
	var files []common.SandboxArtifact
	var refs []common.ArtifactRef
	seen := map[string]bool{}
	for _, k := range kinds {
		for _, a := range found[k] {
			if seen[k+"\x00"+a.Path] {
				continue
			}
			seen[k+"\x00"+a.Path] = true
			files = append(files, a)
			refs = append(refs, common.ArtifactRef{Kind: k, Key: a.Path, SHA256: a.SHA256, Bytes: a.Bytes})
		}
	}
	return files, refs
}
