package driver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"path"
	"regexp"
	"strings"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/voice/scenario"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/voice/twoway/compile"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
)

const (
	// ClassificationEnvironment is the hint of a run whose outputs never arrived.
	ClassificationEnvironment = "environment"
	// HintScoring explains a missing QA or SCORE artifact.
	HintScoring = "route must enable qa_scoring/translation_scoring"

	maxObjectBytes = 64 << 20
)

// ErrApprovalRequired means the route costs vendor money and no approved
// costly_skill approval exists for it.
var ErrApprovalRequired = errors.New("driver: approval required for a costly route")

// ApprovalRequiredError names the approval a person has to decide. Pass its ID
// back in RunSpec.ApprovalID after the decision.
type ApprovalRequiredError struct {
	Route      string
	ApprovalID string
	Reason     string
}

// Error implements error.
func (e *ApprovalRequiredError) Error() string {
	msg := fmt.Sprintf("%v: route %s", ErrApprovalRequired, e.Route)
	if e.ApprovalID != "" {
		msg += " approval " + e.ApprovalID
	}
	if e.Reason != "" {
		msg += " " + e.Reason
	}
	return msg
}

// Unwrap lets errors.Is match ErrApprovalRequired.
func (e *ApprovalRequiredError) Unwrap() error { return ErrApprovalRequired }

// Deps are the ports the driver consumes.
type Deps struct {
	// Store holds the WAV and the template and receives the evidence. Required.
	Store ports.ObjectStore
	// Bucket serves the artifacts of a GCS bucket. Needed only when the bucket is not `disk`.
	Bucket ports.ObjectStore
	// Approvals receives the costly_skill request. Without it a costly route cannot run.
	Approvals ports.Approvals
	// Registry lists the artifacts twoway writes. Default compile.DefaultRegistry.
	Registry compile.Registry
}

// Option customises New.
type Option func(*Driver)

// WithPortPool replaces the pool listen ports are taken from.
func WithPortPool(p *PortPool) Option { return func(d *Driver) { d.pool = p } }

// WithRunIDs replaces the generator of the unique run folder name.
func WithRunIDs(next func() string) Option { return func(d *Driver) { d.newID = next } }

// Driver runs twoway templates. It is safe for concurrent use; calls share the
// port pool and nothing else.
type Driver struct {
	deps  Deps
	cfg   Config
	pool  *PortPool
	newID func() string
}

// New returns a driver.
func New(deps Deps, cfg Config, opts ...Option) (*Driver, error) {
	if deps.Store == nil {
		return nil, fmt.Errorf("%w: driver needs an object store", ports.ErrInvalid)
	}
	if deps.Registry == nil {
		deps.Registry = compile.DefaultRegistry()
	}
	d := &Driver{deps: deps, cfg: cfg.withDefaults(), pool: NewPortPool(), newID: func() string { return strings.ToLower(ids.New()) }}
	for _, o := range opts {
		o(d)
	}
	return d, nil
}

// RunSpec tells the driver what to run. Zero values take the Config default.
type RunSpec struct {
	Route Route
	// WavKey and TemplateKey are object keys in Deps.Store.
	WavKey      string
	TemplateKey string
	Bucket      string
	ListenBind  string
	PortRange   [2]int
	// OutPrefix is the evidence key prefix. Default voice.
	OutPrefix string
	Timeout   time.Duration
	// RunID and ProjectID are recorded on the approval request.
	RunID     string
	ProjectID string
	// ApprovalID is the approval an earlier ErrApprovalRequired named.
	ApprovalID string
}

// RunResult is what one call produced. The embedded result is what the port
// returns; the other fields are for the voice stage and the evidence index.
type RunResult struct {
	common.TwowayRunResult
	// Hints explain a classification of environment.
	Hints []string `json:"hints,omitempty"`
	// Native holds the Have:/Expected: pair of every failing native test.
	Native []NativeDetail `json:"native,omitempty"`
	// Evidence maps an evidence name (in.wav, junit, stdout, an artifact object) to its key.
	Evidence map[string]string `json:"evidence,omitempty"`
	// Argv is the command that was run.
	Argv     []string `json:"argv,omitempty"`
	ExitCode int      `json:"exitCode"`
}

var (
	tidRe      = regexp.MustCompile(`TransactionID:\s*([A-Za-z0-9_.-]+)`)
	serverRe   = regexp.MustCompile(`ServerCID:\s*([A-Za-z0-9_.-]+)`)
	clientRe   = regexp.MustCompile(`ClientCID:\s*([A-Za-z0-9_.-]+)`)
	unsafeName = regexp.MustCompile(`[^A-Za-z0-9._-]+`)
)

// Run places the call for spec in session and collects what it produced. A
// missing required artifact, a call that never reported ids and a failing
// native test are results, not errors. An error means the call could not be
// attempted: invalid input, a missing WAV or template, a costly route without
// approval, no free port or a failing session.
func (d *Driver) Run(ctx context.Context, session ports.Session, spec RunSpec) (RunResult, error) {
	if session == nil {
		return RunResult{}, fmt.Errorf("%w: a session is required", ports.ErrInvalid)
	}
	if spec.Route.Dest == "" || spec.WavKey == "" || spec.TemplateKey == "" {
		return RunResult{}, fmt.Errorf("%w: route, wavKey and templateKey are required", ports.ErrInvalid)
	}
	s := d.resolve(spec)
	if s.bucket != defaultBucket && d.deps.Bucket == nil {
		return RunResult{}, fmt.Errorf("%w: bucket %q needs an object store for GCS", ports.ErrInvalid, s.bucket)
	}
	if !enabledIn(spec.Route, d.cfg.Env) {
		return RunResult{}, fmt.Errorf("%w: route %s is not enabled in %s", ports.ErrInvalid, spec.Route.Dest, d.cfg.Env)
	}
	if err := d.gate(ctx, spec); err != nil {
		return RunResult{}, err
	}
	tpl, err := d.stage(ctx, session, spec, &s)
	if err != nil {
		return RunResult{}, err
	}
	port, release, err := d.pool.Acquire(s.bind, s.portRange)
	if err != nil {
		return RunResult{}, err
	}
	defer release()
	s.argv = d.argv(spec.Route, s, port)

	out, err := session.Exec(ctx, s.argv, common.ExecOptions{Cwd: d.cfg.Cwd, TimeoutSec: int((s.timeout + time.Second - 1) / time.Second)})
	if err != nil {
		return RunResult{}, fmt.Errorf("driver: run twoway for route %s: %w", spec.Route.Dest, err)
	}
	return d.collect(ctx, session, s, tpl, out)
}

// plan is everything Run resolves before it starts the call.
type plan struct {
	bind      string
	portRange [2]int
	timeout   time.Duration
	bucket    string
	outPrefix string
	name      string
	runDir    string
	diskDir   string
	wav       string
	wavData   []byte
	template  string
	junit     string
	out       string
	argv      []string
}

func (d *Driver) resolve(spec RunSpec) plan {
	p := plan{bind: d.cfg.ListenBind, portRange: d.cfg.PortRange, timeout: d.cfg.Timeout, bucket: d.cfg.Bucket, outPrefix: spec.OutPrefix}
	if spec.ListenBind != "" {
		p.bind = spec.ListenBind
	}
	if spec.PortRange != [2]int{} {
		p.portRange = spec.PortRange
	}
	if spec.Timeout > 0 {
		p.timeout = spec.Timeout
	}
	if spec.Bucket != "" {
		p.bucket = spec.Bucket
	}
	if p.outPrefix == "" {
		p.outPrefix = "voice"
	}
	return p
}

func enabledIn(r Route, env string) bool {
	if len(r.EnabledIn) == 0 {
		return true
	}
	for _, e := range r.EnabledIn {
		if strings.EqualFold(e, env) {
			return true
		}
	}
	return false
}

// gate applies the cost rule: a route of class high runs when
// QA_ALLOW_COSTLY_SKILLS is on or an approved costly_skill approval for the
// route exists.
func (d *Driver) gate(ctx context.Context, spec RunSpec) error {
	route := spec.Route
	if route.CostClass != scenario.CostHigh || d.cfg.AllowCostly {
		return nil
	}
	if d.deps.Approvals == nil {
		return &ApprovalRequiredError{Route: route.Dest, Reason: "and no approval inbox is configured"}
	}
	if spec.ApprovalID == "" {
		payload, err := json.Marshal(map[string]string{"route": route.Dest, "costClass": route.CostClass, "templateKey": spec.TemplateKey})
		if err != nil {
			return fmt.Errorf("driver: costly approval payload: %w", err)
		}
		projectID := spec.ProjectID
		if projectID == "" {
			projectID = d.cfg.ProjectID
		}
		a, err := d.deps.Approvals.Request(ctx, common.ApprovalRequest{
			ProjectID: projectID, RunID: spec.RunID, Kind: common.ApprovalKindCostlySkill,
			Subject: route.Dest, Payload: payload, RequestedBy: "twoway-driver",
		})
		if err != nil {
			return fmt.Errorf("driver: request costly_skill approval for route %s: %w", route.Dest, err)
		}
		return &ApprovalRequiredError{Route: route.Dest, ApprovalID: a.ID}
	}
	a, err := d.deps.Approvals.Await(ctx, spec.ApprovalID)
	if errors.Is(err, ports.ErrAwaiting) {
		return &ApprovalRequiredError{Route: route.Dest, ApprovalID: spec.ApprovalID, Reason: "is still pending"}
	}
	if err != nil {
		return fmt.Errorf("driver: await approval %s: %w", spec.ApprovalID, err)
	}
	if a.Kind != common.ApprovalKindCostlySkill || a.Subject != route.Dest {
		return fmt.Errorf("%w: approval %s is for %s %q, not a costly_skill for route %s", ports.ErrInvalid, a.ID, a.Kind, a.Subject, route.Dest)
	}
	if a.State != common.ApprovalApproved {
		return &ApprovalRequiredError{Route: route.Dest, ApprovalID: a.ID, Reason: "is " + string(a.State)}
	}
	return nil
}

// stage reads the WAV and the template and writes both into the run folder of
// the session. It fills the paths of the plan.
func (d *Driver) stage(ctx context.Context, session ports.Session, spec RunSpec, p *plan) (compile.Template, error) {
	wav, err := d.read(ctx, spec.WavKey)
	if err != nil {
		return compile.Template{}, fmt.Errorf("driver: read wav %s: %w", spec.WavKey, err)
	}
	raw, err := d.read(ctx, spec.TemplateKey)
	if err != nil {
		return compile.Template{}, fmt.Errorf("driver: read template %s: %w", spec.TemplateKey, err)
	}
	tpl, err := compile.ParseTemplate(raw)
	if err != nil {
		return compile.Template{}, fmt.Errorf("%w: template %s: %v", ports.ErrInvalid, spec.TemplateKey, err)
	}
	p.name = strings.Trim(unsafeName.ReplaceAllString(tpl.Name, "_"), "._-")
	if p.name == "" {
		p.name = "template"
	}
	id := d.newID()
	p.runDir = path.Join(defaultRunFolder, id)
	p.diskDir = d.cfg.DiskBucketDir
	if p.diskDir == "" {
		p.diskDir = p.runDir
	}
	p.wav = path.Join(p.runDir, "in.wav")
	p.template = path.Join(p.runDir, p.name+".json")
	p.junit = path.Join(p.runDir, "e2e-report-"+p.name+".xml")
	p.out = path.Join(p.runDir, "output_"+p.name)
	p.outPrefix = path.Join(p.outPrefix, id)
	p.wavData = wav
	for file, data := range map[string][]byte{p.wav: wav, p.template: raw} {
		if err := session.WriteFile(ctx, file, data); err != nil {
			return compile.Template{}, fmt.Errorf("driver: copy %s into the sandbox: %w", file, err)
		}
	}
	return tpl, nil
}

func (d *Driver) read(ctx context.Context, key string) ([]byte, error) {
	rc, _, err := d.deps.Store.Get(ctx, key)
	if err != nil {
		return nil, err
	}
	return readCapped(rc)
}

func readCapped(rc io.ReadCloser) ([]byte, error) {
	defer func() { _ = rc.Close() }()
	data, err := io.ReadAll(io.LimitReader(rc, maxObjectBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxObjectBytes {
		return nil, fmt.Errorf("%w: object is larger than %d bytes", ports.ErrInvalid, maxObjectBytes)
	}
	return data, nil
}

// argv builds the command line. Paths are relative to the working directory of
// the call. standard-verbose makes gotestsum print what twoway prints, which is
// where the call ids come from.
func (d *Driver) argv(route Route, p plan, port int) []string {
	return []string{
		"gotestsum", "--format", "standard-verbose", "--junitfile", d.rel(p.junit), "--raw-command", "--",
		d.cfg.Bin, "-gotest",
		"-listen", fmt.Sprintf("%s:%d", p.bind, port),
		"-out", d.rel(p.out),
		"-dest", d.dest(route),
		"-wav", d.rel(p.wav),
		"-bucket", p.bucket,
		"-template", d.rel(p.template),
	}
}

// dest returns the SIP destination of a route. A route that asks for the
// tenant header gets it as a SIP URI header.
func (d *Driver) dest(r Route) string {
	dest := r.Dest
	if !strings.HasPrefix(dest, "sip:") {
		dest = strings.ReplaceAll(d.cfg.DestTemplate, "{route}", r.Dest)
	}
	if r.TenantHeader != "" {
		dest += "?X-ADDI-Tenant=" + url.QueryEscape(r.TenantHeader)
	}
	return dest
}

// rel returns p relative to the working directory of the call.
func (d *Driver) rel(p string) string {
	cwd := path.Clean(d.cfg.Cwd)
	if cwd == "." || cwd == "" {
		return p
	}
	up := strings.Repeat("../", strings.Count(cwd, "/")+1)
	return up + p
}

func (d *Driver) collect(ctx context.Context, session ports.Session, p plan, tpl compile.Template, out common.ExecOutput) (RunResult, error) {
	res := RunResult{Argv: p.argv, ExitCode: out.ExitCode, Evidence: map[string]string{}}
	res.Artifacts = map[string]string{}
	say := out.Stdout + "\n" + out.Stderr
	res.TransactionID, res.ServerCID, res.ClientCID = first(tidRe, say), first(serverRe, say), first(clientRe, say)

	save := func(name, contentType string, data []byte) (string, error) {
		key := path.Join(p.outPrefix, name)
		if _, err := d.deps.Store.Put(ctx, key, bytes.NewReader(data), int64(len(data)), contentType); err != nil {
			return "", fmt.Errorf("driver: store evidence %s: %w", key, err)
		}
		res.Evidence[name] = key
		return key, nil
	}
	if _, err := save("in.wav", "audio/wav", p.wavData); err != nil {
		return RunResult{}, err
	}
	if _, err := save("stdout.txt", "text/plain", []byte(say)); err != nil {
		return RunResult{}, err
	}
	if err := d.recordings(ctx, session, p, save, &res); err != nil {
		return RunResult{}, err
	}

	if report, err := session.ReadFile(ctx, p.junit); err == nil {
		if _, err := save(path.Base(p.junit), "application/xml", report); err != nil {
			return RunResult{}, err
		}
		results, details, perr := ParseJUnit(report)
		if perr != nil {
			res.Hints = append(res.Hints, "junit report unreadable: "+perr.Error())
		}
		res.NativeResults, res.Native = results, details
	} else if errors.Is(err, ports.ErrNotFound) {
		res.Hints = append(res.Hints, fmt.Sprintf("no junit report: gotestsum exited %d before writing %s", out.ExitCode, path.Base(p.junit)))
	} else {
		return RunResult{}, fmt.Errorf("driver: read junit %s: %w", p.junit, err)
	}

	if err := d.artifacts(ctx, session, p, save, &res); err != nil {
		return RunResult{}, err
	}
	d.classify(&res, tpl)
	return res, nil
}

func first(re *regexp.Regexp, s string) string {
	if m := re.FindStringSubmatch(s); m != nil {
		return m[1]
	}
	return ""
}

type saveFunc func(name, contentType string, data []byte) (string, error)

// recordings stores what twoway wrote under the -out prefix, such as the call recording.
func (d *Driver) recordings(ctx context.Context, session ports.Session, p plan, save saveFunc, res *RunResult) error {
	files, err := session.Collect(ctx, []string{p.out + "*"})
	if err != nil {
		res.Hints = append(res.Hints, "recordings not collected: "+err.Error())
		return nil
	}
	for _, f := range files {
		if _, err := save(path.Base(f.Path), "application/octet-stream", f.Data); err != nil {
			return err
		}
	}
	return nil
}

// artifacts downloads the object of every registered source and lists the
// required ones that are absent.
func (d *Driver) artifacts(ctx context.Context, session ports.Session, p plan, save saveFunc, res *RunResult) error {
	for _, row := range d.deps.Registry {
		if row.Source == compile.SourceAPP || row.ObjectSuffix == "" {
			continue
		}
		if res.TransactionID == "" {
			if row.Required {
				res.Missing = append(res.Missing, row.Source)
			}
			continue
		}
		name := res.TransactionID + row.ObjectSuffix
		data, err := d.fetch(ctx, session, p, name)
		if errors.Is(err, ports.ErrNotFound) {
			if row.Required {
				res.Missing = append(res.Missing, row.Source)
			}
			continue
		}
		if err != nil {
			return fmt.Errorf("driver: download %s from bucket %s: %w", name, p.bucket, err)
		}
		key, err := save(name, "application/json", data)
		if err != nil {
			return err
		}
		res.Artifacts[row.Source] = key
	}
	return nil
}

func (d *Driver) fetch(ctx context.Context, session ports.Session, p plan, name string) ([]byte, error) {
	if p.bucket == defaultBucket {
		return session.ReadFile(ctx, path.Join(p.diskDir, name))
	}
	rc, _, err := d.deps.Bucket.Get(ctx, name)
	if err != nil {
		return nil, err
	}
	return readCapped(rc)
}

// classify turns missing outputs into an environment hint and makes sure no
// native test that reads a missing source is reported as passed.
func (d *Driver) classify(res *RunResult, tpl compile.Template) {
	if res.TransactionID == "" {
		res.Hints = append(res.Hints, fmt.Sprintf("no callback: twoway printed no TransactionID (exit %d), so no artifact could be named", res.ExitCode))
	}
	scoring := false
	for _, src := range res.Missing {
		if src == compile.SourceQA || src == compile.SourceScore {
			scoring = true
			continue
		}
		res.Hints = append(res.Hints, fmt.Sprintf("required artifact %s was not in the bucket", src))
	}
	if scoring {
		res.Hints = append(res.Hints, HintScoring)
	}
	if len(res.Missing) == 0 && res.TransactionID != "" {
		return
	}
	res.ClassificationHint = ClassificationEnvironment

	missing := map[string]bool{}
	for _, src := range res.Missing {
		missing[src] = true
	}
	byName := map[string]int{}
	for i, r := range res.NativeResults {
		byName[r.Name] = i
	}
	for _, t := range tpl.Tests {
		if !missing[t.Source] {
			continue
		}
		reason := "artifact " + t.Source + " is missing, the test could not be evaluated"
		i, ok := byName[t.Name]
		switch {
		case !ok:
			res.NativeResults = append(res.NativeResults, nativeResult(t.Name, common.TestStatusError, 0, reason))
		case res.NativeResults[i].Status == common.TestStatusPass || res.NativeResults[i].Status == common.TestStatusSkipped:
			res.NativeResults[i] = nativeResult(t.Name, common.TestStatusError, res.NativeResults[i].DurationMs, reason)
		}
	}
}
