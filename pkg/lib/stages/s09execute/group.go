package s09execute

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/runners"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
)

const (
	defaultTimeoutMin = 10
	secretsDir        = ".qa/secrets"
	maxReason         = 200
)

// suiteRun is one group being executed.
type suiteRun struct {
	ex   *execution
	g    *group
	spec runners.Spec
	res  *groupResult
	sess ports.Session

	secretEnv    map[string]string
	secretValues map[string]string
	timeoutSec   int
	execMs       int64
	probed       bool
}

// file is one piece of evidence found in the workspace or made from standard output.
type file struct {
	path string
	data []byte
	kind string
}

var nonName = regexp.MustCompile(`[^A-Za-z0-9_]+`)

func (ex *execution) runGroup(ctx context.Context, g *group) (groupResult, error) {
	start := ex.s.opts.Now()
	res := groupResult{suite: ex.base(g)}
	r := &suiteRun{ex: ex, g: g, res: &res}
	err := r.run(ctx)
	if r.sess != nil {
		if cerr := r.sess.Close(context.WithoutCancel(ctx)); cerr != nil {
			ex.rc.Logger.Warn().Str("skill", g.skillKey).Err(cerr).Msg("s09 sandbox close failed")
		}
	}
	if err != nil {
		return res, err
	}
	wall := ex.s.opts.Now().Sub(start).Milliseconds()
	res.suite.DurationMs = max(wall, r.execMs)
	res.cost = int64(math.Ceil(float64(res.suite.DurationMs) * float64(ex.s.opts.CostMicrosPerSecond) / 1000))
	if l := ex.rc.Ledger; l != nil {
		run := ex.rc.Run
		if err := l.Append(ctx, common.LedgerEntry{
			ProjectID: run.ProjectID, RunID: run.ID, Kind: "skill_run", Stage: common.StageS09,
			SkillKey: g.skillKey, TicketRef: run.TicketRef, CostUsdMicros: res.cost, WallMs: res.suite.DurationMs,
		}); err != nil {
			return res, fmt.Errorf("s09execute: ledger: %w", err)
		}
	}
	return res, nil
}

// stop marks the suite as one that could not run its tests.
func (r *suiteRun) stop(status common.TestStatus, reason, hint string) {
	su := &r.res.suite
	su.Status, su.Reason, su.ClassificationHint = status, truncateReason(reason), hint
}

func truncateReason(s string) string {
	s = redact.String(strings.TrimSpace(s))
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	if len(s) > maxReason {
		s = s[:maxReason]
	}
	return s
}

func (r *suiteRun) params(outDir string) runners.Params {
	var targets []string
	for _, c := range r.g.cases {
		if t := r.spec.Target(c); t != "" && !slices.Contains(targets, t) {
			targets = append(targets, t)
		}
	}
	return runners.Params{Command: r.g.skill.Execution.Command, Targets: targets, BaseURL: r.g.env.BaseURL, OutDir: outDir}
}

func (r *suiteRun) runEnv(p runners.Params) map[string]string {
	env := map[string]string{}
	for k, v := range r.ex.s.opts.SandboxEnv {
		env[k] = v
	}
	for k, v := range r.spec.Env(p) {
		env[k] = v
	}
	for k, v := range r.secretEnv {
		env[k] = v
	}
	env["QA_ENVIRONMENT"] = r.g.envName
	return env
}

func (r *suiteRun) exec(ctx context.Context, argv []string, env map[string]string) (common.ExecOutput, error) {
	out, err := r.sess.Exec(ctx, argv, common.ExecOptions{Env: env, TimeoutSec: r.timeoutSec})
	r.execMs += out.DurationMs
	return out, err
}

func (r *suiteRun) run(ctx context.Context) error {
	g, ex := r.g, r.ex
	spec, ok := runners.For(g.skill.Execution.Runner)
	if !ok {
		r.stop(common.TestStatusError, ReasonRunnerUnsupported+": "+string(g.skill.Execution.Runner), "")
		return nil
	}
	r.spec = spec
	minutes := g.skill.Execution.TimeoutMinutes
	if minutes <= 0 {
		minutes = defaultTimeoutMin
	}
	r.timeoutSec = minutes * 60

	if stop, err := r.resolveSecrets(ctx); stop || err != nil {
		return err
	}
	hc := strings.TrimSpace(g.env.Healthcheck)
	if hc != "" && isURL(hc) {
		if !r.probe(ctx, "before") {
			return nil
		}
	}
	sess, err := r.startSandbox(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		ex.rc.Logger.Warn().Str("skill", g.skillKey).Err(err).Msg("s09 sandbox start failed")
		r.stop(common.TestStatusError, ReasonSandboxFailed+": "+err.Error(), HintInfra)
		return nil
	}
	r.sess = sess
	if hc != "" && !isURL(hc) {
		if !r.probe(ctx, "before") {
			return nil
		}
	}
	if stop, err := r.writeSecrets(ctx); stop || err != nil {
		return err
	}
	if stop, err := r.seed(ctx); stop || err != nil {
		return err
	}
	return r.execute(ctx)
}

func (r *suiteRun) startSandbox(ctx context.Context) (ports.Session, error) {
	spec := common.SandboxSpec{
		Image:       r.g.skill.Execution.Image,
		RepoURL:     r.ex.ws.RepoURL,
		Ref:         r.ex.ws.Ref,
		TimeoutMin:  r.timeoutSec / 60,
		WriteScope:  common.WriteScope{Allow: append(r.spec.WriteGlobs(), secretsDir+"/**")},
		EgressAllow: egressHosts(r.g),
	}
	return r.ex.rc.Adapters.Sandbox.Start(ctx, spec)
}

func egressHosts(g *group) []string {
	var hosts []string
	add := func(h string) {
		if h != "" && !slices.Contains(hosts, h) {
			hosts = append(hosts, h)
		}
	}
	if u, err := url.Parse(g.env.BaseURL); err == nil {
		add(u.Hostname())
	}
	for _, n := range g.skill.Requires.Network {
		host, _, _ := strings.Cut(n, ":")
		add(strings.TrimSpace(host))
	}
	return hosts
}

func isURL(s string) bool {
	return strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://")
}

// resolveSecrets reads every secret the environment and the skill name. A
// missing one ends the suite as an environment error; a value never reaches a
// log, a reason or an artifact.
func (r *suiteRun) resolveSecrets(ctx context.Context) (bool, error) {
	var refs []string
	for _, ref := range append(append([]string(nil), r.g.env.SecretRefs...), r.g.skill.Requires.Secrets...) {
		if ref != "" && !slices.Contains(refs, ref) {
			refs = append(refs, ref)
		}
	}
	if len(refs) == 0 {
		return false, nil
	}
	if r.ex.rc.Adapters.Secrets == nil {
		r.stop(common.TestStatusError, ReasonSecretMissing+": no secret resolver configured", HintEnvironment)
		return true, nil
	}
	r.secretEnv = map[string]string{}
	values := map[string]string{}
	for _, ref := range refs {
		v, err := r.ex.rc.Adapters.Secrets.Resolve(ctx, ref)
		if err != nil {
			if ctx.Err() != nil {
				return true, ctx.Err()
			}
			r.stop(common.TestStatusError, ReasonSecretMissing+": "+ref, HintEnvironment)
			return true, nil
		}
		values[strings.ToLower(strings.Trim(nonName.ReplaceAllString(ref, "_"), "_"))] = v
	}
	r.secretEnv["QA_CRED_DIR"] = secretsDir
	r.secretValues = values
	return false, nil
}

func (r *suiteRun) writeSecrets(ctx context.Context) (bool, error) {
	names := make([]string, 0, len(r.secretValues))
	for n := range r.secretValues {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		if err := r.sess.WriteFile(ctx, path.Join(secretsDir, n), []byte(r.secretValues[n])); err != nil {
			if ctx.Err() != nil {
				return true, ctx.Err()
			}
			r.stop(common.TestStatusError, ReasonSandboxFailed+": cannot write secret file "+n, HintInfra)
			r.secretValues = nil
			return true, nil
		}
	}
	r.secretValues = nil
	return false, nil
}

func (r *suiteRun) addProbe(phase string, ok bool, detail string) {
	r.res.probes = append(r.res.probes, common.EnvProbe{Environment: r.g.envName, Phase: phase, OK: ok, Detail: truncateReason(detail)})
}

// probe checks the environment's health and records it. It reports whether the
// environment is healthy; an unhealthy one ends the suite as an environment
// error. An environment without a health check is not probed.
func (r *suiteRun) probe(ctx context.Context, phase string) bool {
	hc := strings.TrimSpace(r.g.env.Healthcheck)
	if hc == "" {
		return true
	}
	ok, detail := false, ""
	if isURL(hc) {
		ok, detail = r.probeURL(ctx, hc)
	} else {
		ok, detail = r.probeCommand(ctx, hc)
	}
	r.addProbe(phase, ok, detail)
	r.probed = true
	if !ok && phase == "before" {
		r.stop(common.TestStatusError, ReasonEnvironmentDown, HintEnvironment)
	}
	return ok
}

func (r *suiteRun) probeURL(ctx context.Context, target string) (bool, string) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return false, "bad health check url"
	}
	resp, err := r.ex.s.opts.HTTP.Do(req)
	if err != nil {
		return false, "GET " + hostOf(target) + ": " + err.Error()
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return false, fmt.Sprintf("GET %s returned %d", hostOf(target), resp.StatusCode)
	}
	return true, fmt.Sprintf("GET %s returned %d", hostOf(target), resp.StatusCode)
}

func hostOf(raw string) string {
	if u, err := url.Parse(raw); err == nil && u.Host != "" {
		return u.Host + u.Path
	}
	return "health check"
}

func (r *suiteRun) probeCommand(ctx context.Context, cmd string) (bool, string) {
	argv, err := runners.Split(cmd)
	if err != nil || len(argv) == 0 {
		return false, "bad health check command"
	}
	out, err := r.exec(ctx, argv, r.runEnv(r.params(runners.OutDir)))
	if err != nil {
		return false, "health check command: " + err.Error()
	}
	if out.ExitCode != 0 {
		return false, fmt.Sprintf("health check command exited %d", out.ExitCode)
	}
	return true, "health check command exited 0"
}

func (r *suiteRun) seed(ctx context.Context) (bool, error) {
	cmd := strings.TrimSpace(r.g.env.SeedCommand)
	if cmd == "" {
		return false, nil
	}
	argv, err := runners.Split(cmd)
	if err != nil || len(argv) == 0 {
		r.stop(common.TestStatusError, ReasonSeedFailed+": bad seed command", HintEnvironment)
		return true, nil
	}
	out, err := r.exec(ctx, argv, r.runEnv(r.params(runners.OutDir)))
	if err != nil {
		if ctx.Err() != nil {
			return true, ctx.Err()
		}
		r.stop(common.TestStatusError, ReasonSeedFailed+": "+err.Error(), HintEnvironment)
		return true, nil
	}
	if out.ExitCode != 0 {
		r.stop(common.TestStatusError, fmt.Sprintf("%s: exit %d", ReasonSeedFailed, out.ExitCode), HintEnvironment)
		return true, nil
	}
	return false, nil
}

// wanted returns the evidence kinds to keep, required first, and the kinds that must exist.
func (r *suiteRun) wanted() (all, required []string) {
	rules := r.g.skill.EvidenceRules
	required = slices.Clone(rules.Required)
	if r.spec.ProducesTests && !slices.Contains(required, KindJUnit) {
		required = append(required, KindJUnit)
	}
	for _, k := range slices.Concat(required, rules.Optional, []string{KindJUnit, KindCoverage}) {
		k = strings.ToLower(strings.TrimSpace(k))
		if k != "" && !slices.Contains(all, k) {
			all = append(all, k)
		}
	}
	return all, required
}

// execute runs the suite command and turns what it left behind into a suite result.
func (r *suiteRun) execute(ctx context.Context) error {
	g, ex, su := r.g, r.ex, &r.res.suite
	params := r.params(runners.OutDir)
	argv, err := r.spec.Argv(params)
	if err != nil {
		r.stop(common.TestStatusError, ReasonRunnerFailed+": "+err.Error(), HintInfra)
		return nil
	}
	if err := r.sess.WriteFile(ctx, path.Join(params.OutDir, ".keep"), nil); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		r.stop(common.TestStatusError, ReasonSandboxFailed+": cannot create the out directory: "+err.Error(), HintInfra)
		return nil
	}
	out, err := r.exec(ctx, argv, r.runEnv(params))
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		r.stop(common.TestStatusError, ReasonRunnerFailed+": "+err.Error(), HintInfra)
		return nil
	}
	arts, err := r.sess.Collect(ctx, r.spec.CollectGlobs())
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		r.stop(common.TestStatusError, ReasonRunnerFailed+": collect: "+err.Error(), HintInfra)
		return nil
	}
	files := make([]file, 0, len(arts)+2)
	for _, a := range arts {
		files = append(files, file{path: a.Path, data: a.Data})
	}
	kinds, required := r.wanted()
	files = r.fromStdout(files, out.Stdout, kinds)
	sort.SliceStable(files, func(i, j int) bool { return files[i].path < files[j].path })
	r.assign(files, kinds)

	missing := r.missing(files, required)
	keys, err := r.save(ctx, files)
	if err != nil {
		return err
	}
	evidenceKeys := r.evidenceKeys(files, keys, required)

	parsed, parseErr := r.parseJUnit(files)
	if parseErr != nil && !slices.Contains(missing, KindJUnit) {
		missing = append(missing, KindJUnit)
	}
	tests := r.buildTests(parsed, evidenceKeys)
	tests = append(tests, r.synth(tests, out, evidenceKeys)...)

	if len(missing) > 0 {
		su.Tests = demote(tests, "evidence_missing: "+strings.Join(missing, ","))
		r.stop(common.TestStatusError, ReasonEvidenceMissing+": "+strings.Join(missing, ","), "")
		ex.rc.Logger.Warn().Str("skill", g.skillKey).Strs("missing", missing).Msg("s09 required evidence missing")
		return r.finishProbe(ctx)
	}
	su.Tests = tests
	if err := r.retry(ctx, parsed); err != nil {
		return err
	}
	if reason, err := r.measure(ctx, files); err != nil {
		return err
	} else if reason != "" {
		r.stop(common.TestStatusError, reason, "")
		return r.finishProbe(ctx)
	}
	r.setStatus(out)
	return r.finishProbe(ctx)
}

// finishProbe runs the after-probe once the suite has run.
func (r *suiteRun) finishProbe(ctx context.Context) error {
	if r.probed && ctx.Err() == nil {
		r.probe(ctx, "after")
	}
	return ctx.Err()
}

func (r *suiteRun) fromStdout(files []file, stdout string, kinds []string) []file {
	switch r.spec.Stdout {
	case runners.StdoutGoJSON:
		if strings.Contains(stdout, `"Action"`) {
			if doc, err := runners.MarshalJUnit(runners.GoTestJSON([]byte(stdout))); err == nil {
				files = append(files, file{path: path.Join(runners.OutDir, "junit.xml"), data: doc})
			}
		}
	case runners.StdoutJUnit:
		if strings.TrimSpace(stdout) != "" {
			files = append(files, file{path: path.Join(runners.OutDir, "junit.xml"), data: []byte(stdout)})
		}
	}
	if slices.Contains(kinds, KindLogs) && strings.TrimSpace(stdout) != "" {
		files = append(files, file{path: path.Join(runners.OutDir, "stdout.log"), data: []byte(redact.String(stdout))})
	}
	return files
}

// assign gives every file the first wanted kind it is evidence of.
func (r *suiteRun) assign(files []file, kinds []string) {
	runner := string(r.g.skill.Execution.Runner)
	for i := range files {
		for _, k := range kinds {
			if runners.Match(runner, k, files[i].path) {
				files[i].kind = k
				break
			}
		}
	}
}

func (r *suiteRun) missing(files []file, required []string) []string {
	var out []string
	for _, k := range required {
		found := false
		for _, f := range files {
			if f.kind == k && len(bytes.TrimSpace(f.data)) > 0 {
				found = true
				break
			}
		}
		if !found {
			out = append(out, k)
		}
	}
	return out
}

func (r *suiteRun) artifactName(p string) string {
	rel := strings.TrimPrefix(p, runners.OutDir+"/")
	parts := []string{r.g.skillKey}
	if r.g.envName != "" {
		parts = append(parts, nonName.ReplaceAllString(r.g.envName, "-"))
	}
	return path.Join(append(parts, rel)...)
}

// save stores every classified file through ports.Evidence and returns the
// key of each, by path.
func (r *suiteRun) save(ctx context.Context, files []file) (map[string]string, error) {
	keys := map[string]string{}
	run := r.ex.rc.Run
	for _, f := range files {
		if f.kind == "" {
			continue
		}
		ref, err := r.ex.rc.Adapters.Evidence.Save(ctx, *run, f.kind, r.artifactName(f.path), bytes.NewReader(f.data))
		if err != nil {
			return nil, fmt.Errorf("s09execute: save %s: %w", f.path, err)
		}
		r.addArtifact(ref)
		keys[f.path] = ref.Key
	}
	return keys, nil
}

func (r *suiteRun) addArtifact(ref common.ArtifactRef) {
	r.res.suite.Artifacts = append(r.res.suite.Artifacts, ref)
	r.res.index = append(r.res.index, IndexEntry{
		SkillKey: r.g.skillKey, Environment: r.g.envName, Kind: ref.Kind, Key: ref.Key, SHA256: ref.SHA256, Bytes: ref.Bytes,
	})
}

// evidenceKeys are the keys a test cites: its junit and every required kind.
func (r *suiteRun) evidenceKeys(files []file, keys map[string]string, required []string) []string {
	var out []string
	for _, f := range files {
		if k, ok := keys[f.path]; ok && (f.kind == KindJUnit || slices.Contains(required, f.kind)) {
			out = append(out, k)
		}
	}
	return out
}

func (r *suiteRun) parseJUnit(files []file) ([]runners.TestCase, error) {
	var out []runners.TestCase
	var firstErr error
	for _, f := range files {
		if f.kind != KindJUnit || path.Ext(f.path) != ".xml" {
			continue
		}
		cases, err := runners.ParseJUnit(f.data)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		out = append(out, cases...)
	}
	return out, firstErr
}

func (r *suiteRun) buildTests(parsed []runners.TestCase, evidence []string) []Test {
	m := newMapper(r.g.cases)
	tests := make([]Test, 0, len(parsed))
	for _, tc := range parsed {
		t := Test{TestResult: common.TestResult{
			ID: tc.ID(), CaseID: m.caseFor(tc), Name: tc.Name, Status: tc.Status, DurationMs: tc.DurationMs,
			Evidence: slices.Clone(evidence),
			Attempts: []common.Attempt{{N: 1, Status: tc.Status, DurationMs: tc.DurationMs, Error: errorOf(tc.Status, tc.Message)}},
		}}
		tests = append(tests, t)
	}
	return tests
}

func errorOf(status common.TestStatus, msg string) string {
	if status == common.TestStatusPass {
		return ""
	}
	return redact.String(msg)
}

// synth makes one result per case of a runner that does not report tests (a
// scanner, a load run, an observation) from how the command ended.
func (r *suiteRun) synth(tests []Test, out common.ExecOutput, evidence []string) []Test {
	if r.spec.ProducesTests {
		return nil
	}
	covered := map[string]bool{}
	for _, t := range tests {
		covered[t.CaseID] = true
	}
	status := common.TestStatusPass
	msg := ""
	if out.ExitCode != 0 {
		status = common.TestStatusFail
		msg = fmt.Sprintf("%s exited %d: %s", r.g.skillKey, out.ExitCode, lastLines(out.Stderr, out.Stdout))
	}
	var res []Test
	for _, c := range r.g.cases {
		if covered[c.ID] {
			continue
		}
		name := c.Target
		if name == "" {
			name = c.ID
		}
		res = append(res, Test{TestResult: common.TestResult{
			ID: r.g.skillKey + "." + c.ID, CaseID: c.ID, Name: name, Status: status, DurationMs: out.DurationMs,
			Evidence: slices.Clone(evidence),
			Attempts: []common.Attempt{{N: 1, Status: status, DurationMs: out.DurationMs, Error: errorOf(status, msg)}},
		}})
	}
	return res
}

func lastLines(parts ...string) string {
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		lines := strings.Split(p, "\n")
		if len(lines) > 5 {
			lines = lines[len(lines)-5:]
		}
		s := strings.Join(lines, "\n")
		if len(s) > 800 {
			s = s[len(s)-800:]
		}
		return s
	}
	return "no output"
}

// demote makes sure no test of a suite without its evidence counts as passed.
func demote(tests []Test, why string) []Test {
	for i := range tests {
		if tests[i].Status != common.TestStatusPass {
			continue
		}
		tests[i].Status = common.TestStatusError
		for j := range tests[i].Attempts {
			if tests[i].Attempts[j].Status == common.TestStatusPass {
				tests[i].Attempts[j].Status = common.TestStatusError
				tests[i].Attempts[j].Error = why
			}
		}
	}
	return tests
}

// setStatus decides the suite outcome from its tests and how the command ended.
func (r *suiteRun) setStatus(out common.ExecOutput) {
	su := &r.res.suite
	var fail, errs, pass, skipped int
	explained := false
	for _, t := range su.Tests {
		if len(t.Attempts) > 0 && (t.Attempts[0].Status == common.TestStatusFail || t.Attempts[0].Status == common.TestStatusError) {
			explained = true
		}
		switch t.Status {
		case common.TestStatusFail:
			fail++
		case common.TestStatusError:
			errs++
		case common.TestStatusPass:
			pass++
		case common.TestStatusSkipped:
			skipped++
		}
	}
	switch {
	case fail > 0:
		su.Status = common.TestStatusFail
	case errs > 0:
		su.Status = common.TestStatusError
	case r.spec.ProducesTests && out.ExitCode != 0 && !explained:
		su.Status, su.Reason = common.TestStatusError, ReasonRunnerExit
		su.ClassificationHint = HintInfra
	case pass == 0 && skipped > 0, r.spec.ProducesTests && len(su.Tests) == 0:
		su.Status, su.Reason = common.TestStatusSkipped, ReasonNoTestsRan
	default:
		su.Status = common.TestStatusPass
	}
}
