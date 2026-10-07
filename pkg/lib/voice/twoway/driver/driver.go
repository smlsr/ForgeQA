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
	"sort"
	"strconv"
	"strings"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/voice/twoway/compile"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
)

// Classification hints of a Result.
const (
	HintEnvironment = "environment"
	HintProduct     = "product"
)

// HintScoring is the text reported for a missing source that a route flag
// controls: twoway only writes the QA and SCORE objects when the route has
// qa_scoring and translation_scoring on, and every full test loads them.
const HintScoring = "route must enable qa_scoring/translation_scoring"

// SourceRecording is the Artifacts key of the call recording twoway wrote, when there is one.
const SourceRecording = "RECORDING"

const requester = "twoway-driver"

// ErrApprovalRequired means a route of cost class high was asked for without
// QA_ALLOW_COSTLY_SKILLS and without a granted approval. The error is an
// *ApprovalRequiredError that names the approval to decide.
var ErrApprovalRequired = errors.New("driver: costly route needs an approval")

// ApprovalRequiredError carries the costly_skill approval behind
// ErrApprovalRequired. Run again with RunSpec.ApprovalID set once it is approved.
type ApprovalRequiredError struct {
	ApprovalID string
	Route      string
	// State is pending, rejected or empty when no approvals port is wired.
	State string
}

// Error implements error.
func (e *ApprovalRequiredError) Error() string {
	switch {
	case e.ApprovalID == "":
		return fmt.Sprintf("%s: route %s has cost class high", ErrApprovalRequired.Error(), e.Route)
	case e.State == "":
		return fmt.Sprintf("%s: route %s has cost class high; decide approval %s, then run again with it", ErrApprovalRequired.Error(), e.Route, e.ApprovalID)
	}
	return fmt.Sprintf("%s: approval %s for route %s is %s", ErrApprovalRequired.Error(), e.ApprovalID, e.Route, e.State)
}

// Unwrap makes errors.Is(err, ErrApprovalRequired) true.
func (e *ApprovalRequiredError) Unwrap() error { return ErrApprovalRequired }

// Deps are the collaborators of a Driver.
type Deps struct {
	// Catalog is the route catalog. Required.
	Catalog *Catalog
	// Registry lists the artifacts twoway writes. Default compile.DefaultRegistry().
	Registry compile.Registry
	// Objects holds the WAV and the template a RunSpec names by key. Required.
	Objects ports.ObjectStore
	// Evidence stores everything the call produced. Required.
	Evidence ports.Evidence
	// Approvals receives the costly_skill request. Without it a costly route is refused.
	Approvals ports.Approvals
	// Buckets opens a GCS bucket by name (ADC). Without it only -bucket disk runs.
	Buckets func(ctx context.Context, bucket string) (ports.ObjectStore, error)
	// Probe reports whether a -listen port is free on this host. Default: bind a UDP socket.
	Probe func(bind string, port int) bool
}

// Driver places twoway calls. It is safe for concurrent use.
type Driver struct {
	deps  Deps
	cfg   Config
	ports *portAllocator
}

// New returns a Driver.
func New(deps Deps, cfg Config) (*Driver, error) {
	switch {
	case deps.Catalog == nil:
		return nil, fmt.Errorf("%w: driver needs a route catalog", ports.ErrInvalid)
	case deps.Objects == nil:
		return nil, fmt.Errorf("%w: driver needs an object store for WAVs and templates", ports.ErrInvalid)
	case deps.Evidence == nil:
		return nil, fmt.Errorf("%w: driver needs an evidence store", ports.ErrInvalid)
	}
	if deps.Registry == nil {
		deps.Registry = compile.DefaultRegistry()
	}
	if deps.Probe == nil {
		deps.Probe = udpFree
	}
	return &Driver{deps: deps, cfg: cfg.withDefaults(), ports: newPortAllocator(deps.Probe)}, nil
}

// RunSpec tells the driver what to run. Zero fields fall back to the Config.
type RunSpec struct {
	// Run is the QA run the evidence belongs to.
	Run common.Run
	// Route is a route user or dest of the catalog.
	Route string
	// WavKey and TemplateKey are object-store keys of the authored WAV and the compiled template.
	WavKey      string
	TemplateKey string
	// Bucket overrides Config.Bucket: a GCS name or exactly "disk".
	Bucket string
	// ListenBind and PortRange override the Config; PortRange is {low, high}.
	ListenBind string
	PortRange  [2]int
	// OutPrefix is the base of the recording prefix. A short unique id is
	// always appended so concurrent calls never share a prefix.
	OutPrefix string
	// Timeout bounds the call. Default Config.Timeout (480 s).
	Timeout time.Duration
	// ApprovalID is a granted costly_skill approval for a route of cost class high.
	ApprovalID string
}

// Result is what one call produced. The embedded TwowayRunResult is the port
// result; the rest explains it.
type Result struct {
	common.TwowayRunResult
	// Hints says why ClassificationHint is environment, one line per cause.
	Hints []string `json:"hints,omitempty"`
	// Evidence is every object the run stored.
	Evidence []common.ArtifactRef `json:"evidence,omitempty"`
	// Argv is the command line that ran, as the session received it.
	Argv []string `json:"argv,omitempty"`
	// Port is the -listen port, OutPrefix the -out prefix, ExitCode gotestsum's exit code.
	Port      int    `json:"port,omitempty"`
	OutPrefix string `json:"outPrefix,omitempty"`
	ExitCode  int    `json:"exitCode"`
}

// Run places one call in session and collects what it produced. A missing
// artifact, a call that never connected and a missing JUnit file are reported
// in the Result with ClassificationHint environment. Errors are for what
// stops the run from being judged at all: bad arguments, an unknown route, a
// costly route without approval, a denied write, a failing evidence store.
func (d *Driver) Run(ctx context.Context, session ports.Session, spec RunSpec) (Result, error) {
	if err := spec.validate(session); err != nil {
		return Result{}, err
	}
	cfg := d.cfg
	route, err := d.deps.Catalog.Lookup(spec.Route)
	if err != nil {
		return Result{}, err
	}
	if !route.EnabledFor(cfg.Env) {
		return Result{}, fmt.Errorf("%w: route %s is not enabled in %s", ports.ErrInvalid, route.Name(), cfg.Env)
	}
	bucket := firstNonEmpty(spec.Bucket, cfg.Bucket)
	bucketStore, err := d.bucketStore(ctx, bucket)
	if err != nil {
		return Result{}, err
	}
	wav, err := d.readObject(ctx, spec.WavKey)
	if err != nil {
		return Result{}, fmt.Errorf("driver: wav %s: %w", spec.WavKey, err)
	}
	tplRaw, err := d.readObject(ctx, spec.TemplateKey)
	if err != nil {
		return Result{}, fmt.Errorf("driver: template %s: %w", spec.TemplateKey, err)
	}
	tpl, err := compile.ParseTemplate(tplRaw)
	if err != nil {
		return Result{}, fmt.Errorf("%w: %v", ports.ErrInvalid, err)
	}
	if err := d.gate(ctx, route, spec); err != nil {
		return Result{}, err
	}

	bind := firstNonEmpty(spec.ListenBind, cfg.ListenBind)
	lo, hi := cfg.PortMin, cfg.PortMax
	if spec.PortRange != [2]int{} {
		lo, hi = spec.PortRange[0], spec.PortRange[1]
	}
	port, release, err := d.ports.lease(bind, lo, hi)
	if err != nil {
		return Result{}, err
	}
	defer release()

	name := safeName(tpl.Name, "template")
	rid := strings.ToLower(ids.New())
	outPrefix := safeName(firstNonEmpty(spec.OutPrefix, "output_"+name), "output") + "_" + rid[len(rid)-8:]
	dir := path.Join(cfg.WorkDir, rid)
	f := files{
		wav:   path.Join(dir, "in.wav"),
		tpl:   path.Join(dir, name+".json"),
		junit: path.Join(dir, "e2e-report-"+name+".xml"),
		out:   path.Join(dir, outPrefix),
	}
	for p, data := range map[string][]byte{f.wav: wav, f.tpl: tplRaw} {
		if err := session.WriteFile(ctx, p, data); err != nil {
			return Result{}, fmt.Errorf("driver: write %s: %w", p, err)
		}
	}

	argv := cfg.argv(f, route, bind, port, bucket)
	timeout := spec.Timeout
	if timeout <= 0 {
		timeout = cfg.Timeout
	}
	lg := log.FromCtx(ctx).With().Str("route", route.Name()).Int("port", port).Logger()
	lg.Info().Str("out_prefix", outPrefix).Msg("twoway_call_started")
	out, execErr := session.Exec(ctx, argv, common.ExecOptions{Cwd: cfg.Cwd, TimeoutSec: int((timeout + time.Second - 1) / time.Second)})
	if execErr != nil && (ctx.Err() != nil || errors.Is(execErr, ports.ErrPolicyDenied) || errors.Is(execErr, ports.ErrClosed) || errors.Is(execErr, ports.ErrInvalid)) {
		return Result{}, fmt.Errorf("driver: run twoway: %w", execErr)
	}

	res := Result{Argv: argv, Port: port, OutPrefix: outPrefix, ExitCode: out.ExitCode}
	res.TwowayRunResult.TransactionID, res.ServerCID, res.ClientCID = callIDs(out.Stdout + "\n" + out.Stderr)
	if execErr != nil {
		res.hint("twoway did not complete: " + redact.String(execErr.Error()))
	}
	evDir := path.Join("voice", outPrefix)
	save := func(kind, name string, data []byte) (common.ArtifactRef, error) {
		ref, err := d.deps.Evidence.Save(ctx, spec.Run, kind, path.Join(evDir, name), bytes.NewReader(data))
		if err != nil {
			return ref, fmt.Errorf("driver: store evidence %s: %w", name, err)
		}
		res.Evidence = append(res.Evidence, ref)
		return ref, nil
	}

	if _, err := save(KindAudio, "in.wav", wav); err != nil {
		return Result{}, err
	}
	for _, a := range d.collectRecordings(ctx, session, dir, outPrefix) {
		ref, err := save(KindAudio, path.Base(a.Path), a.Data)
		if err != nil {
			return Result{}, err
		}
		if res.Artifacts == nil {
			res.Artifacts = map[string]string{}
		}
		if _, ok := res.Artifacts[SourceRecording]; !ok {
			res.Artifacts[SourceRecording] = ref.Key
		}
	}
	if _, err := save(KindLog, "twoway.log", []byte(redact.String(out.Stdout+stderrSection(out.Stderr)))); err != nil {
		return Result{}, err
	}

	if raw, err := session.ReadFile(ctx, f.junit); err != nil {
		res.hint("no JUnit report: twoway or gotestsum did not run to the end")
	} else {
		if _, err := save(KindJUnit, path.Base(f.junit), raw); err != nil {
			return Result{}, err
		}
		if res.NativeResults, err = parseJUnit(raw); err != nil {
			res.hint(redact.String(err.Error()))
		}
	}

	if res.TransactionID == "" {
		res.hint("no TransactionID in the twoway output: the call did not connect; check the route, the server and SIP")
	}
	missing, err := d.ingest(ctx, session, bucketStore, firstNonEmpty(cfg.DiskDir, dir), bucket, save, &res)
	if err != nil {
		return Result{}, err
	}
	res.Missing = missing
	res.NativeResults = markUnprovable(res.NativeResults, tpl, missing)
	if len(res.NativeResults) == 0 && out.ExitCode != 0 && len(res.Hints) == 0 {
		res.hint("twoway exited " + strconv.Itoa(out.ExitCode) + " without native results")
	}
	res.classify()
	lg.Info().Int("exit_code", out.ExitCode).Int("missing", len(res.Missing)).Str("classification", res.ClassificationHint).Msg("twoway_call_finished")
	return res, nil
}

func (s RunSpec) validate(session ports.Session) error {
	switch {
	case strings.TrimSpace(s.Route) == "":
		return fmt.Errorf("%w: route is required", ports.ErrInvalid)
	case session == nil:
		return fmt.Errorf("%w: a sandbox session is required", ports.ErrInvalid)
	case s.WavKey == "" || s.TemplateKey == "":
		return fmt.Errorf("%w: wavKey and templateKey are required", ports.ErrInvalid)
	}
	return nil
}

// Evidence kinds the driver stores.
const (
	KindAudio = "audio"
	KindJUnit = "junit"
	KindLog   = "log"
	// KindVoiceArtifact is a bucket object such as the TRANSCRIPT or SCORE JSON.
	KindVoiceArtifact = "voice_artifact"
)

type files struct{ wav, tpl, junit, out string }

// argv is the command line of one call. Paths in it are relative to Cwd, which
// is where twoway resolves its template and WAV.
func (c Config) argv(f files, route Route, bind string, port int, bucket string) []string {
	return []string{
		"gotestsum", "--junitfile", relTo(c.Cwd, f.junit), "--ignore-non-json-output-lines", "--raw-command", "--",
		c.Bin, "-gotest",
		"-listen", bind + ":" + strconv.Itoa(port),
		"-out", relTo(c.Cwd, f.out),
		"-dest", c.dest(route),
		"-wav", relTo(c.Cwd, f.wav),
		"-bucket", bucket,
		"-template", relTo(c.Cwd, f.tpl),
	}
}

// dest is the -dest value: a SIP URI, completed from SIPHost for a bare user,
// with the route's headers as URI header parameters because twoway has no
// header flag (X-ADDI-Tenant reaches the server this way).
func (c Config) dest(r Route) string {
	d := r.Dest
	if !strings.HasPrefix(d, "sip:") && !strings.HasPrefix(d, "sips:") {
		d = "sip:" + d + "@" + c.SIPHost
	}
	if len(r.Headers) == 0 {
		return d
	}
	keys := make([]string, 0, len(r.Headers))
	for k := range r.Headers {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	params := make([]string, len(keys))
	for i, k := range keys {
		params[i] = url.PathEscape(k) + "=" + url.PathEscape(r.Headers[k])
	}
	sep := "?"
	if strings.Contains(d, "?") {
		sep = "&"
	}
	return d + sep + strings.Join(params, "&")
}

func relTo(cwd, p string) string {
	cwd = path.Clean(cwd)
	if cwd == "." || cwd == "" {
		return p
	}
	if rest, ok := strings.CutPrefix(p, cwd+"/"); ok {
		return rest
	}
	return strings.Repeat("../", strings.Count(cwd, "/")+1) + p
}

func (d *Driver) bucketStore(ctx context.Context, bucket string) (ports.ObjectStore, error) {
	if bucket == BucketDisk {
		return nil, nil
	}
	if d.deps.Buckets == nil {
		return nil, fmt.Errorf("%w: bucket %q needs a bucket opener; only %q runs without one", ports.ErrInvalid, bucket, BucketDisk)
	}
	store, err := d.deps.Buckets(ctx, bucket)
	if err != nil {
		return nil, fmt.Errorf("driver: open bucket %s: %w", bucket, err)
	}
	return store, nil
}

func (d *Driver) readObject(ctx context.Context, key string) ([]byte, error) {
	r, _, err := d.deps.Objects.Get(ctx, key)
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	return io.ReadAll(r)
}

// gate refuses a route of cost class high unless QA_ALLOW_COSTLY_SKILLS is on
// or a costly_skill approval for the route was granted (W-023).
func (d *Driver) gate(ctx context.Context, route Route, spec RunSpec) error {
	if route.CostClass != CostHigh || d.cfg.AllowCostly {
		return nil
	}
	denied := &ApprovalRequiredError{Route: route.Name()}
	ap := d.deps.Approvals
	if ap == nil {
		return denied
	}
	if spec.ApprovalID != "" {
		got, err := ap.Await(ctx, spec.ApprovalID)
		denied.ApprovalID = spec.ApprovalID
		if err != nil && !errors.Is(err, ports.ErrAwaiting) {
			return fmt.Errorf("driver: read approval %s: %w", spec.ApprovalID, err)
		}
		switch {
		case got.Kind != common.ApprovalKindCostlySkill || got.Subject != route.Name():
			return fmt.Errorf("%w: approval %s is for %s %q, not costly_skill %q", ports.ErrInvalid, got.ID, got.Kind, got.Subject, route.Name())
		case got.State == common.ApprovalApproved:
			return nil
		}
		denied.State = string(got.State)
		return denied
	}
	payload, err := json.Marshal(map[string]string{"route": route.Name(), "costClass": route.CostClass, "dest": route.Dest})
	if err != nil {
		return fmt.Errorf("driver: encode approval payload: %w", err)
	}
	got, err := ap.Request(ctx, common.ApprovalRequest{
		ProjectID: spec.Run.ProjectID, RunID: spec.Run.ID, Kind: common.ApprovalKindCostlySkill,
		Subject: route.Name(), Payload: payload, RequestedBy: requester,
	})
	if err != nil {
		return fmt.Errorf("driver: request costly_skill approval for %s: %w", route.Name(), err)
	}
	denied.ApprovalID = got.ID
	return denied
}

func (d *Driver) collectRecordings(ctx context.Context, session ports.Session, dir, outPrefix string) []common.SandboxArtifact {
	arts, err := session.Collect(ctx, []string{path.Join(dir, outPrefix) + "*"})
	if err != nil {
		lg := log.FromCtx(ctx)
		lg.Warn().Err(err).Msg("twoway_recording_not_collected")
		return nil
	}
	return arts
}

func (r *Result) hint(h string) {
	for _, have := range r.Hints {
		if have == h {
			return
		}
	}
	r.Hints = append(r.Hints, h)
}

// classify sets ClassificationHint: environment when the call, the JUnit file or
// a required artifact is missing; product when the call ran to the end and a
// native test failed.
func (r *Result) classify() {
	switch {
	case len(r.Hints) > 0 || len(r.Missing) > 0:
		r.ClassificationHint = HintEnvironment
	default:
		for _, t := range r.NativeResults {
			if t.Status == common.TestStatusFail || t.Status == common.TestStatusError {
				r.ClassificationHint = HintProduct
				return
			}
		}
	}
}

func stderrSection(stderr string) string {
	if strings.TrimSpace(stderr) == "" {
		return ""
	}
	return "\n--- stderr ---\n" + stderr
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

// safeName keeps a file name to letters, digits, dot, dash and underscore.
func safeName(s, fallback string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	out := strings.Trim(b.String(), ".")
	if out == "" {
		return fallback
	}
	return out
}
