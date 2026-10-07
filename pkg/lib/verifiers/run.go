package verifiers

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path"
	"path/filepath"
	"strings"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/sandbox"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/jsonschema"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
)

// SkillKey is the skill that owns verifier results in a SuiteResult.
const SkillKey = "custom-verifier"

// Outcome is what S10 reads. TestStatus has no risk value, so the outcome of a
// verifier run is its own type: pass and fail are the tool's verdict, error
// means the verifier could not give one (not a product fail), risk means the
// tool ran but its verdict may not be trusted yet.
type Outcome string

// Declared Outcome values.
const (
	OutcomePass  Outcome = "pass"
	OutcomeFail  Outcome = "fail"
	OutcomeError Outcome = "error"
	OutcomeRisk  Outcome = "risk"
)

// Reason says why an outcome is error or risk.
type Reason string

// Declared Reason values.
const (
	ReasonNone                Reason = ""
	ReasonNetworkDenied       Reason = "network_denied"
	ReasonUnapproved          Reason = "unapproved_verifier"
	ReasonTimeout             Reason = "timeout"
	ReasonToolFailed          Reason = "tool_failed"
	ReasonToolMissing         Reason = "tool_missing"
	ReasonInputMissing        Reason = "input_missing"
	ReasonOutputMissing       Reason = "output_missing"
	ReasonOutputInvalid       Reason = "output_invalid"
	ReasonFingerprintMismatch Reason = "fingerprint_mismatch"
	ReasonPolicyDenied        Reason = "policy_denied"
)

// egressDeniedMarker is what cmd/qa-egress answers to a host that is not on
// the allow-list; a tool that reaches the proxy prints it.
const egressDeniedMarker = "egress to this host is not allowed"

// Options configures a Runner.
type Options struct {
	// Registry stores registered verifiers and their approval. Nil means
	// nothing is ever approved.
	Registry Registry
	// ProjectID is the project the verifiers belong to; a sandbox.RunInfo in
	// the context overrides it.
	ProjectID string
	// Policy answers kind=network questions for needs.network and url inputs.
	// Nil means sandbox.ScopePolicy over EgressAllow.
	Policy ports.Policy
	// EgressAllow is the project egress allow-list (hosts and *.suffix) used
	// when Policy is nil. Empty means every host is denied.
	EgressAllow []string
	// AllowUnapproved is the inverse of config verifiers.requireApproval (default
	// true): when set, results of unapproved verifiers are not marked RISK.
	AllowUnapproved bool
	// Learner receives a Usage after each run. Optional.
	Learner Learner
	// Now returns the current time; default time.Now.
	Now func() time.Time
}

// Runner executes verifiers in a sandbox session.
type Runner struct{ opts Options }

// New returns a Runner.
func New(opts Options) *Runner { return &Runner{opts: opts} }

// Evidence is one file a verifier wrote, kept as proof.
type Evidence struct {
	Output string
	Kind   string
	Path   string
	SHA256 string
	Bytes  int64
	Data   []byte
}

// Result is the outcome of one verifier run.
type Result struct {
	Verifier    string
	Fingerprint string
	Outcome     Outcome
	Reason      Reason
	// Detail is a short human explanation of Reason, free of tool output
	// beyond a clipped, redacted tail of stderr.
	Detail   string
	Approved bool
	Suite    common.SuiteResult
	Evidence []Evidence
}

func (r *Runner) now() time.Time {
	if r.opts.Now != nil {
		return r.opts.Now()
	}
	return time.Now()
}

func (r *Runner) policy() ports.Policy {
	if r.opts.Policy != nil {
		return r.opts.Policy
	}
	return sandbox.ScopePolicy(common.WriteScope{}, r.opts.EgressAllow)
}

func (r *Runner) projectID(ctx context.Context) string {
	if p := sandbox.RunFrom(ctx).ProjectID; p != "" {
		return p
	}
	return r.opts.ProjectID
}

// Register stores m in the registry as unapproved, or refreshes it when its
// fingerprint changed, after checking its registered form against
// schemas/verifier-manifest.json. An unchanged, already approved verifier
// keeps its approval.
func (r *Runner) Register(ctx context.Context, m Manifest) (Record, error) {
	if r.opts.Registry == nil {
		return Record{}, fmt.Errorf("%w: verifiers: no registry configured", ports.ErrInvalidState)
	}
	if err := m.Validate(); err != nil {
		return Record{}, err
	}
	if m.Fingerprint == "" {
		return Record{}, fmt.Errorf("%w: verifier %q has no fingerprint; use Load", ports.ErrInvalid, m.Name)
	}
	cm := m.Common()
	body, err := json.Marshal(cm)
	if err != nil {
		return Record{}, err
	}
	if err := jsonschema.Validate("verifier-manifest", body); err != nil {
		return Record{}, fmt.Errorf("%w: registered manifest: %v", ports.ErrInvalid, err)
	}
	dir := m.Dir
	if dir == "" {
		dir = ToolsDir + "/" + m.Name
	}
	return r.opts.Registry.Register(ctx, Record{
		ProjectID:   r.projectID(ctx),
		Name:        m.Name,
		Path:        dir + "/" + ManifestFile,
		Manifest:    cm,
		Fingerprint: m.Fingerprint,
	})
}

// Run executes m in session with inputs and returns its Result. The error is
// only for a problem with the call itself (invalid manifest or inputs, closed
// session, cancelled context); everything the verifier or its environment can
// do wrong is a Result with Outcome error.
//
// The session's write scope must allow the verifier to write its outputs under
// tests/tools/<name>/. File and artifact inputs are workspace paths; the tool
// receives them relative to its own folder in VERIFIER_INPUT_<NAME>, and the
// declared output paths in VERIFIER_OUTPUT_<NAME>.
func (r *Runner) Run(ctx context.Context, session ports.Session, m Manifest, inputs map[string]string) (Result, error) {
	if err := m.Validate(); err != nil {
		return Result{}, err
	}
	if m.Dir == "" {
		m.Dir = ToolsDir + "/" + m.Name
	}
	env, hosts, err := r.prepareInputs(m, inputs)
	if err != nil {
		return Result{}, err
	}
	began := r.now()
	res := Result{Verifier: m.Name}

	finish := func(res Result) (Result, error) {
		res.Suite.SkillKey = SkillKey
		res.Suite.DurationMs = r.now().Sub(began).Milliseconds()
		r.emit(ctx, m, res)
		return res, nil
	}
	failed := func(reason Reason, detail string) (Result, error) {
		res.Outcome, res.Reason, res.Detail = OutcomeError, reason, detail
		res.Suite.Status = common.TestStatusError
		res.Suite.Tests = []common.TestResult{newResult(m.Name+"/"+string(reason), m.Name, common.TestStatusError, 0, string(reason)+": "+detail)}
		return finish(res)
	}

	if missing := r.missingInputs(ctx, session, m, inputs); len(missing) > 0 {
		if err := ctx.Err(); err != nil {
			return Result{}, err
		}
		return failed(ReasonInputMissing, strings.Join(missing, "; "))
	}

	fp, err := r.workspaceFingerprint(ctx, session, m)
	switch {
	case errors.Is(err, ports.ErrNotFound):
		return failed(ReasonToolMissing, "verifier folder "+m.Dir+" is not in the workspace")
	case err != nil:
		return Result{}, err
	case m.Fingerprint != "" && fp != m.Fingerprint:
		return failed(ReasonFingerprintMismatch, "the verifier folder in the workspace differs from the loaded manifest")
	}
	res.Fingerprint = fp
	m.Fingerprint = fp
	res.Approved = r.approved(ctx, m)

	if host, why, err := r.deniedHost(ctx, hosts); err != nil {
		return Result{}, err
	} else if host != "" {
		return failed(ReasonNetworkDenied, fmt.Sprintf("%s is not on the project egress allow-list (%s)", host, why))
	}

	out, execErr := session.Exec(ctx, m.Command(), common.ExecOptions{Cwd: m.Dir, Env: env, TimeoutSec: m.Timeout()})
	switch {
	case errors.Is(execErr, sandbox.ErrTimeout):
		return failed(ReasonTimeout, fmt.Sprintf("no result within %ds", m.Timeout()))
	case errors.Is(execErr, ports.ErrPolicyDenied):
		reason, detail := classifyDenied(execErr)
		return failed(reason, detail)
	case execErr != nil:
		if cerr := ctx.Err(); cerr != nil {
			return Result{}, cerr
		}
		return Result{}, execErr
	}
	if out.ExitCode != 0 && (strings.Contains(out.Stderr, egressDeniedMarker) || strings.Contains(out.Stdout, egressDeniedMarker)) {
		return failed(ReasonNetworkDenied, "the egress proxy refused a connection the verifier made")
	}

	evidence, missing, err := r.collect(ctx, session, m)
	if err != nil {
		return Result{}, err
	}
	if len(missing) > 0 {
		if out.ExitCode != 0 {
			return failed(ReasonToolFailed, fmt.Sprintf("exit code %d, no %s; %s", out.ExitCode, strings.Join(missing, ", "), tail(out.Stderr)))
		}
		return failed(ReasonOutputMissing, "the verifier did not write "+strings.Join(missing, ", "))
	}
	if out.ExitCode > 1 || out.ExitCode < 0 {
		return failed(ReasonToolFailed, fmt.Sprintf("exit code %d; %s", out.ExitCode, tail(out.Stderr)))
	}

	tests, bad := convert(m, evidence)
	if bad != "" {
		return failed(ReasonOutputInvalid, bad)
	}
	if len(tests) == 0 {
		status := common.TestStatusPass
		msg := ""
		if out.ExitCode != 0 {
			status, msg = common.TestStatusFail, fmt.Sprintf("exit code %d", out.ExitCode)
		}
		tests = []common.TestResult{newResult(m.Name+"/exit", m.Name, status, out.DurationMs, msg)}
	}
	res.Evidence = evidence
	res.Suite.Tests = tests
	res.Suite.Status = suiteStatus(tests)
	for _, e := range evidence {
		kind := e.Kind
		if kind == OutputText {
			kind = "log"
		}
		key := "verifiers/" + m.Name + "/" + e.Path
		res.Suite.Artifacts = append(res.Suite.Artifacts, common.ArtifactRef{Kind: kind, Key: key, SHA256: e.SHA256, Bytes: e.Bytes})
		for i := range res.Suite.Tests {
			if e.Kind == OutputJUnit || e.Kind == OutputJSON {
				res.Suite.Tests[i].Evidence = appendUnique(res.Suite.Tests[i].Evidence, key)
			}
		}
	}
	switch res.Suite.Status {
	case common.TestStatusPass, common.TestStatusSkipped:
		res.Outcome = OutcomePass
	case common.TestStatusFail:
		res.Outcome = OutcomeFail
	default:
		res.Outcome = OutcomeError
	}
	if !res.Approved && !r.opts.AllowUnapproved && (res.Outcome == OutcomePass || res.Outcome == OutcomeFail) {
		res.Outcome, res.Reason = OutcomeRisk, ReasonUnapproved
		res.Detail = "verifier " + m.Name + " is not approved; approve it to make its verdict count"
	}
	return finish(res)
}

func appendUnique(s []string, v string) []string {
	for _, e := range s {
		if e == v {
			return s
		}
	}
	return append(s, v)
}

func suiteStatus(tests []common.TestResult) common.TestStatus {
	var pass, fail, errs int
	for _, t := range tests {
		switch t.Status {
		case common.TestStatusPass:
			pass++
		case common.TestStatusFail:
			fail++
		case common.TestStatusError:
			errs++
		}
	}
	switch {
	case errs > 0:
		return common.TestStatusError
	case fail > 0:
		return common.TestStatusFail
	case pass > 0:
		return common.TestStatusPass
	}
	return common.TestStatusSkipped
}

// prepareInputs checks the inputs against the declaration and builds the tool's
// environment and the hosts a url input reaches.
func (r *Runner) prepareInputs(m Manifest, inputs map[string]string) (map[string]string, []string, error) {
	declared := map[string]Input{}
	for _, in := range m.Inputs {
		declared[in.Name] = in
	}
	for name := range inputs {
		if _, ok := declared[name]; !ok {
			return nil, nil, fmt.Errorf("%w: verifier %q has no input %q", ports.ErrInvalid, m.Name, name)
		}
	}
	env := map[string]string{"VERIFIER_NAME": m.Name}
	hosts := append([]string(nil), m.Needs.Network...)
	for _, out := range m.Outputs {
		env["VERIFIER_OUTPUT_"+strings.ToUpper(out.Name)] = out.Path
	}
	dir := m.Dir
	if dir == "" {
		dir = ToolsDir + "/" + m.Name
	}
	for _, in := range m.Inputs {
		v, ok := inputs[in.Name]
		if !ok || v == "" {
			continue
		}
		switch in.Kind {
		case InputFile, InputArtifact:
			rel, err := relFromDir(dir, v)
			if err != nil {
				return nil, nil, fmt.Errorf("%w: input %q: %v", ports.ErrInvalid, in.Name, err)
			}
			v = rel
		case InputURL:
			u, err := url.Parse(v)
			if err != nil || u.Hostname() == "" {
				return nil, nil, fmt.Errorf("%w: input %q is not an absolute url", ports.ErrInvalid, in.Name)
			}
			hosts = append(hosts, u.Hostname())
		}
		env["VERIFIER_INPUT_"+strings.ToUpper(in.Name)] = v
	}
	return env, hosts, nil
}

// relFromDir turns a workspace path into one relative to the verifier folder.
func relFromDir(dir, p string) (string, error) {
	if err := checkRelPath(path.Clean(p)); err != nil {
		return "", err
	}
	rel, err := filepath.Rel("/"+dir, "/"+path.Clean(p))
	if err != nil {
		return "", err
	}
	return filepath.ToSlash(rel), nil
}

func (r *Runner) missingInputs(ctx context.Context, session ports.Session, m Manifest, inputs map[string]string) []string {
	var missing []string
	for _, in := range m.Inputs {
		v := inputs[in.Name]
		if v == "" {
			if in.Required {
				missing = append(missing, "required input "+in.Name+" was not given")
			}
			continue
		}
		if in.Kind != InputFile && in.Kind != InputArtifact {
			continue
		}
		if _, err := session.ReadFile(ctx, path.Clean(v)); err != nil {
			missing = append(missing, fmt.Sprintf("input %s: %s is not in the workspace", in.Name, path.Clean(v)))
		}
	}
	return missing
}

// deniedHost asks the policy about every host and returns the first denied one.
func (r *Runner) deniedHost(ctx context.Context, hosts []string) (host, why string, err error) {
	seen := map[string]bool{}
	pol := r.policy()
	run := sandbox.RunFrom(ctx)
	for _, h := range hosts {
		if seen[h] {
			continue
		}
		seen[h] = true
		d, perr := pol.Evaluate(ctx, common.PolicyInput{
			Kind: "network",
			Host: h,
			Run:  common.PolicyRun{ProjectID: r.projectID(ctx), TicketRef: run.TicketRef, Stage: run.Stage},
		})
		if perr != nil {
			if cerr := ctx.Err(); cerr != nil {
				return "", "", cerr
			}
			return h, "policy error", nil
		}
		if !d.Allow {
			return h, strings.Join(d.Reasons, "; "), nil
		}
	}
	return "", "", nil
}

func classifyDenied(err error) (Reason, string) {
	var de *sandbox.DeniedError
	if errors.As(err, &de) {
		for _, why := range de.Reasons {
			if strings.HasPrefix(why, "host_not_allowed") {
				return ReasonNetworkDenied, why
			}
		}
		return ReasonPolicyDenied, clip(strings.Join(de.Reasons, "; "), maxMessageBytes)
	}
	return ReasonPolicyDenied, clip(err.Error(), maxMessageBytes)
}

// workspaceFingerprint hashes the verifier folder as it is in the sandbox.
func (r *Runner) workspaceFingerprint(ctx context.Context, session ports.Session, m Manifest) (string, error) {
	arts, err := session.Collect(ctx, []string{m.Dir + "/**"})
	if err != nil {
		return "", err
	}
	files := map[string][]byte{}
	for _, a := range arts {
		rel := strings.TrimPrefix(a.Path, m.Dir+"/")
		if rel != a.Path {
			files[rel] = a.Data
		}
	}
	if _, ok := files[ManifestFile]; !ok {
		return "", fmt.Errorf("%w: %s/%s", ports.ErrNotFound, m.Dir, ManifestFile)
	}
	return Fingerprint(m.sourceFiles(files))
}

// sourceFiles drops what a run produces from a folder listing: out/, declared
// outputs and interpreter caches.
func (m Manifest) sourceFiles(files map[string][]byte) map[string][]byte {
	skip := map[string]bool{}
	for _, o := range m.Outputs {
		skip[o.Path] = true
	}
	out := make(map[string][]byte, len(files))
	for p, b := range files {
		switch {
		case skip[p], strings.HasPrefix(p, outDir+"/"), strings.HasSuffix(p, ".pyc"),
			strings.HasPrefix(p, "__pycache__/"), strings.Contains(p, "/__pycache__/"),
			p == ".git" || strings.HasPrefix(p, ".git/"):
		default:
			out[p] = b
		}
	}
	return out
}

func (r *Runner) approved(ctx context.Context, m Manifest) bool {
	if r.opts.Registry == nil {
		return false
	}
	rec, err := r.opts.Registry.Get(ctx, r.projectID(ctx), m.Name)
	if err == nil && rec.Fingerprint == m.Fingerprint {
		return rec.Approved
	}
	if err != nil && !errors.Is(err, ports.ErrNotFound) {
		l := log.FromCtx(ctx)
		l.Warn().Str("verifier", m.Name).Err(err).Msg("verifier_registry_get_failed")
		return false
	}
	rec, err = r.Register(ctx, m)
	if err != nil {
		l := log.FromCtx(ctx)
		l.Warn().Str("verifier", m.Name).Err(err).Msg("verifier_register_failed")
		return false
	}
	return rec.Approved
}

// collect reads every declared output. missing lists the declared outputs that
// do not exist.
func (r *Runner) collect(ctx context.Context, session ports.Session, m Manifest) (evidence []Evidence, missing []string, err error) {
	for _, o := range m.Outputs {
		p := path.Join(m.Dir, o.Path)
		data, rerr := session.ReadFile(ctx, p)
		if errors.Is(rerr, ports.ErrNotFound) {
			missing = append(missing, o.Path)
			continue
		}
		if rerr != nil {
			return nil, nil, rerr
		}
		sum := sha256.Sum256(data)
		evidence = append(evidence, Evidence{Output: o.Name, Kind: o.Kind, Path: o.Path, SHA256: hex.EncodeToString(sum[:]), Bytes: int64(len(data)), Data: data})
	}
	return evidence, missing, nil
}

// convert turns collected outputs into TestResults. bad is non-empty when an
// output is not what its declared kind says.
func convert(m Manifest, evidence []Evidence) (tests []common.TestResult, bad string) {
	byName := map[string]Output{}
	for _, o := range m.Outputs {
		byName[o.Name] = o
	}
	for _, e := range evidence {
		o := byName[e.Output]
		switch o.Kind {
		case OutputJUnit:
			rs, err := ParseJUnit(m.Name, e.Data)
			if err != nil {
				return nil, fmt.Sprintf("output %s: %v", o.Name, err)
			}
			tests = append(tests, rs...)
		case OutputJSON:
			if !json.Valid(e.Data) {
				return nil, fmt.Sprintf("output %s is not valid json", o.Name)
			}
			tests = append(tests, EvalAsserts(m.Name, o.Name, e.Data, o.Assert)...)
		}
	}
	return tests, ""
}

func tail(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > maxMessageBytes {
		s = s[len(s)-maxMessageBytes:]
	}
	return redact.String(s)
}

func (r *Runner) emit(ctx context.Context, m Manifest, res Result) {
	run := sandbox.RunFrom(ctx)
	l := log.FromCtx(ctx)
	ev := l.Info().Str("verifier", m.Name).Str("outcome", string(res.Outcome)).Bool("approved", res.Approved).Int64("duration_ms", res.Suite.DurationMs)
	if res.Reason != "" {
		ev = ev.Str("reason", string(res.Reason))
	}
	ev.Msg("verifier_run")
	if r.opts.Learner == nil {
		return
	}
	r.opts.Learner.VerifierUsed(ctx, Usage{
		Manifest:    m,
		Run:         run,
		Outcome:     res.Outcome,
		Reason:      res.Reason,
		Approved:    res.Approved,
		DurationMs:  res.Suite.DurationMs,
		CompletedAt: r.now(),
	})
}
