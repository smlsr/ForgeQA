package sandbox

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/rs/zerolog"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
)

const (
	labelRun       = "qa-run"
	labelForgeRun  = "forge-qa.run"
	labelSession   = "forge-qa.session"
	labelRole      = "forge-qa.role"
	egressAlias    = "qa-egress"
	egressPort     = 3128
	defaultEgress  = "forge-qa/qa-egress:dev"
	defaultUID     = 10001
	defaultWSMiB   = 1024
	pidsLimit      = 512
	proxyReadyWait = 15 * time.Second
	maxDenialLines = 100
)

// dockerSandbox starts one container per session on its own internal network.
// The only thing on that network besides the sandbox is an egress proxy
// sidecar, which is also attached to the default bridge. The sandbox runs as a
// non-root user with a read-only root file system, tmpfs for /workspace, /tmp
// and /run/secrets, no capabilities, a pids limit, ulimits and memory and CPU
// limits from the Spec.
type dockerSandbox struct {
	opts Options
	c    *dockerClient
}

var _ ports.Sandbox = (*dockerSandbox)(nil)

// NewDocker returns the docker sandbox. It does not contact the engine until Start.
func NewDocker(opts Options) (ports.Sandbox, error) {
	c, err := newDockerClient(opts.Docker.Host)
	if err != nil {
		return nil, err
	}
	return &dockerSandbox{opts: opts, c: c}, nil
}

func (d *dockerSandbox) pullPolicy() string {
	p := d.opts.Docker.PullPolicy
	if p == "" {
		p = d.opts.getenv(EnvPullPolicy)
	}
	if p == "" {
		return PullIfNotPresent
	}
	return p
}

func (d *dockerSandbox) uid() int {
	if d.opts.Docker.UID > 0 {
		return d.opts.Docker.UID
	}
	return defaultUID
}

func (d *dockerSandbox) egressImage() string {
	if d.opts.Docker.EgressImage != "" {
		return d.opts.Docker.EgressImage
	}
	return defaultEgress
}

func (d *dockerSandbox) ensureImage(ctx context.Context, ref string) error {
	policy := d.pullPolicy()
	switch policy {
	case PullAlways:
		return d.c.pullImage(ctx, ref)
	case PullIfNotPresent, PullNever:
	default:
		return invalid("%s=%q: want if-not-present, always or never", EnvPullPolicy, policy)
	}
	ok, err := d.c.imageExists(ctx, ref)
	if err != nil {
		return err
	}
	if ok {
		return nil
	}
	if policy == PullNever {
		return fmt.Errorf("%w: image %s is not present and the pull policy is never", ports.ErrNotFound, ref)
	}
	return d.c.pullImage(ctx, ref)
}

// Start implements ports.Sandbox.
func (d *dockerSandbox) Start(ctx context.Context, spec common.SandboxSpec) (ports.Session, error) {
	spec, err := normalizeSpec(spec, d.opts, true)
	if err != nil {
		return nil, err
	}
	if spec.RepoURL, err = absoluteRepoURL(spec.RepoURL); err != nil {
		return nil, err
	}
	if err := d.c.ping(ctx); err != nil {
		return nil, err
	}
	if err := d.ensureImage(ctx, spec.Image); err != nil {
		return nil, err
	}
	if err := d.ensureImage(ctx, d.egressImage()); err != nil {
		return nil, fmt.Errorf("egress proxy image %s: %w (build it with docker build -f images/qa-egress/Dockerfile)", d.egressImage(), err)
	}

	sid := ids.New()
	run := RunFrom(ctx).RunID
	if run == "" {
		run = sid
	}
	b := &dockerBackend{
		c: d.c, sid: sid, runID: run, uid: d.uid(), max: d.opts.maxOutput(),
		wsMiB: d.opts.Docker.WorkspaceMiB,
	}
	if b.wsMiB <= 0 {
		b.wsMiB = defaultWSMiB
	}
	s := newSession(ctx, b, spec, d.opts, sid)
	b.log = s.log
	if err := b.start(ctx, spec, d.egressImage()); err != nil {
		_ = s.finish(ctx)
		return nil, err
	}
	repo := spec.RepoURL
	if _, ok := localRepoPath(repo); ok {
		repo = "file://" + repoMountDir
	}
	if err := s.prepare(ctx, repo); err != nil {
		_ = s.finish(ctx)
		return nil, err
	}
	s.log.Info().Str("kind", "docker").Str("image", spec.Image).Msg("sandbox_started")
	return s, nil
}

type dockerBackend struct {
	c     *dockerClient
	log   zerolog.Logger
	sid   string
	runID string
	uid   int
	max   int
	wsMiB int

	mu                    sync.Mutex
	netID, proxyID, boxID string
	netName               string
}

func (b *dockerBackend) box() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.boxID
}

func (b *dockerBackend) labels(role string) map[string]string {
	return map[string]string{labelRun: b.runID, labelForgeRun: b.runID, labelSession: b.sid, labelRole: role}
}

func (b *dockerBackend) proxyURL() string {
	return fmt.Sprintf("http://%s:%d", egressAlias, egressPort)
}

func (b *dockerBackend) env() map[string]string {
	p := b.proxyURL()
	return map[string]string{
		"HOME": "/tmp", "TMPDIR": "/tmp",
		"HTTP_PROXY": p, "HTTPS_PROXY": p, "http_proxy": p, "https_proxy": p,
		"NO_PROXY": "localhost,127.0.0.1", "no_proxy": "localhost,127.0.0.1",
		"GOPATH": "/tmp/go", "GOCACHE": "/tmp/.cache/go-build", "GOFLAGS": "-buildvcs=false", "GOTOOLCHAIN": "local",
	}
}

func (b *dockerBackend) scratchDir() string { return "/tmp" }
func (b *dockerBackend) secretDir() string  { return "/run/secrets" }

func (b *dockerBackend) start(ctx context.Context, spec common.SandboxSpec, egressImage string) error {
	var err error
	b.netName = "qa-sandbox-" + b.sid
	if b.netID, err = b.c.createNetwork(ctx, b.netName, b.labels("network")); err != nil {
		return fmt.Errorf("sandbox: create network: %w", err)
	}

	proxyCfg := map[string]any{
		"Image":  egressImage,
		"Env":    []string{"QA_SANDBOX_EGRESS_ALLOW=" + strings.Join(spec.EgressAllow, ","), "QA_RUN_ID=" + b.runID},
		"Labels": b.labels("egress"),
		"HostConfig": map[string]any{
			"ReadonlyRootfs": true, "CapDrop": []string{"ALL"}, "SecurityOpt": []string{"no-new-privileges"},
			"NetworkMode": b.netName, "Memory": 128 << 20, "PidsLimit": 128,
		},
		"NetworkingConfig": map[string]any{"EndpointsConfig": map[string]any{
			b.netName: map[string]any{"Aliases": []string{egressAlias}},
		}},
	}
	if b.proxyID, err = b.c.createContainer(ctx, "qa-egress-"+b.sid, proxyCfg); err != nil {
		return fmt.Errorf("sandbox: create egress proxy: %w", err)
	}
	if err := b.c.connectNetwork(ctx, "bridge", b.proxyID, nil); err != nil {
		return fmt.Errorf("sandbox: attach egress proxy to the bridge: %w", err)
	}
	if err := b.c.startContainer(ctx, b.proxyID); err != nil {
		return fmt.Errorf("sandbox: start egress proxy: %w", err)
	}
	if err := b.waitProxy(ctx); err != nil {
		return err
	}

	boxCfg := b.boxConfig(spec)
	if b.boxID, err = b.c.createContainer(ctx, "qa-sbx-"+b.sid, boxCfg); err != nil {
		return fmt.Errorf("sandbox: create container: %w", err)
	}
	if err := b.c.startContainer(ctx, b.boxID); err != nil {
		return fmt.Errorf("sandbox: start container: %w", err)
	}
	return nil
}

func (b *dockerBackend) boxConfig(spec common.SandboxSpec) map[string]any {
	owner := fmt.Sprintf("uid=%d,gid=%d", b.uid, b.uid)
	tmpfs := map[string]string{
		"/tmp":         "rw,exec,nosuid,size=1024m,mode=1777",
		"/run/secrets": "rw,noexec,nosuid,size=1m,mode=0700," + owner,
	}
	var binds []string
	hostWorkspace := false
	for _, m := range spec.Mounts {
		bind := m.Source + ":" + path.Clean(m.Target)
		if m.ReadOnly {
			bind += ":ro"
		}
		binds = append(binds, bind)
		if path.Clean(m.Target) == WorkspaceDir {
			hostWorkspace = true
		}
	}
	if !hostWorkspace {
		tmpfs[WorkspaceDir] = fmt.Sprintf("rw,exec,nosuid,size=%dm,mode=0755,%s", b.wsMiB, owner)
	}
	if p, ok := localRepoPath(spec.RepoURL); ok {
		binds = append(binds, p+":"+repoMountDir+":ro")
	}
	return map[string]any{
		"Image":      spec.Image,
		"Entrypoint": []string{"sleep", "2147483647"},
		"User":       fmt.Sprintf("%d:%d", b.uid, b.uid),
		"WorkingDir": WorkspaceDir,
		"Labels":     b.labels("sandbox"),
		"HostConfig": map[string]any{
			"ReadonlyRootfs": true,
			"NetworkMode":    b.netName,
			"CapDrop":        []string{"ALL"},
			"SecurityOpt":    []string{"no-new-privileges"},
			"Memory":         int64(spec.MemMiB) << 20,
			"MemorySwap":     int64(spec.MemMiB) << 20,
			"NanoCpus":       int64(spec.CPUMilli) * 1_000_000,
			"PidsLimit":      pidsLimit,
			"Ulimits":        []map[string]any{{"Name": "nofile", "Soft": 4096, "Hard": 4096}, {"Name": "core", "Soft": 0, "Hard": 0}},
			"Tmpfs":          tmpfs,
			"Binds":          binds,
			"Init":           true,
		},
		"NetworkingConfig": map[string]any{"EndpointsConfig": map[string]any{b.netName: map[string]any{}}},
	}
}

func (b *dockerBackend) waitProxy(ctx context.Context) error {
	deadline := time.Now().Add(proxyReadyWait)
	for {
		logs, err := b.c.containerLogs(ctx, b.proxyID)
		if err == nil && strings.Contains(logs, "egress_listening") {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("sandbox: egress proxy did not start: %s", strings.TrimSpace(logs))
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(25 * time.Millisecond):
		}
	}
}

func (b *dockerBackend) run(ctx context.Context, e rawExec) (rawResult, error) {
	box := b.box()
	if box == "" {
		return rawResult{}, ports.ErrClosed
	}
	env := make([]string, 0, len(e.Env))
	for k, v := range e.Env {
		env = append(env, k+"="+v)
	}
	sort.Strings(env)
	dir := WorkspaceDir
	if e.Cwd != "" {
		dir = path.Join(WorkspaceDir, e.Cwd)
	}
	return b.c.exec(ctx, box, execConfig{Argv: e.Argv, Env: env, Dir: dir, Stdin: e.Stdin}, b.max)
}

// realpaths asks the container's own realpath(1), so the answer is what the
// kernel would resolve inside the container, links included.
func (b *dockerBackend) realpaths(ctx context.Context, paths []string) ([]string, error) {
	argv := append([]string{"realpath", "-m", "-z", "--relative-to=" + WorkspaceDir, "--"}, paths...)
	res, err := b.run(ctx, rawExec{Argv: argv})
	if err != nil {
		return nil, err
	}
	if res.ExitCode != 0 {
		return nil, fmt.Errorf("realpath exit %d: %s (the image needs GNU coreutils)", res.ExitCode, strings.TrimSpace(string(res.Stderr)))
	}
	parts := bytes.Split(bytes.TrimSuffix(res.Stdout, []byte{0}), []byte{0})
	if len(parts) != len(paths) {
		return nil, fmt.Errorf("realpath returned %d paths for %d", len(parts), len(paths))
	}
	out := make([]string, len(parts))
	for i, p := range parts {
		out[i] = string(p)
	}
	return out, nil
}

// egressLog returns what the proxy has logged so far.
func (b *dockerBackend) egressLog(ctx context.Context) (string, error) {
	b.mu.Lock()
	proxy := b.proxyID
	b.mu.Unlock()
	if proxy == "" {
		return "", nil
	}
	return b.c.containerLogs(ctx, proxy)
}

// close removes the sandbox container, the proxy and the network. Denied
// hosts the proxy logged are copied to the session log first, because the
// proxy's own log goes away with its container.
func (b *dockerBackend) close(ctx context.Context) error {
	b.relayDenials(ctx)
	b.mu.Lock()
	box, proxy, net := b.boxID, b.proxyID, b.netID
	b.boxID, b.proxyID, b.netID = "", "", ""
	b.mu.Unlock()
	var errs []error
	for _, id := range []string{box, proxy} {
		if id != "" {
			if err := b.c.removeContainer(ctx, id); err != nil {
				errs = append(errs, err)
			}
		}
	}
	if net != "" {
		if err := b.c.removeNetwork(ctx, net); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (b *dockerBackend) relayDenials(ctx context.Context) {
	logs, err := b.egressLog(ctx)
	if err != nil {
		return
	}
	n := 0
	for _, line := range strings.Split(logs, "\n") {
		var m struct {
			Message string `json:"message"`
			Host    string `json:"host"`
		}
		if json.Unmarshal([]byte(line), &m) != nil || m.Message != "egress_denied" {
			continue
		}
		if n++; n > maxDenialLines {
			b.log.Warn().Msg("sandbox_egress_denied_truncated")
			return
		}
		b.log.Warn().Str("host", m.Host).Msg("sandbox_egress_denied")
	}
}
