package sandbox

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Environment variables the sandbox reads (FORGEQA/spec/CONFIG-KEYS.md).
const (
	EnvKind        = "QA_SANDBOX_KIND"
	EnvPullPolicy  = "QA_SANDBOX_IMAGE_PULL_POLICY"
	EnvEgressAllow = "QA_SANDBOX_EGRESS_ALLOW"
	EnvQAEnv       = "QA_ENV"
)

// Pull policies for QA_SANDBOX_IMAGE_PULL_POLICY.
const (
	PullIfNotPresent = "if-not-present"
	PullAlways       = "always"
	PullNever        = "never"
)

const (
	defaultTimeoutMin  = 10
	defaultCPUMilli    = 1000
	defaultMemMiB      = 2048
	defaultMaxOutput   = 4 << 20
	defaultMaxArtifact = 16 << 20
	// WorkspaceDir is the workspace path inside a docker sandbox.
	WorkspaceDir = "/workspace"
)

// Options configures a sandbox. The zero value is usable: docker sandbox, scope
// policy derived from each Spec, no ledger.
type Options struct {
	// Policy decides every exec, write and delete. Nil means ScopePolicy over
	// the Spec's WriteScope and EgressAllow.
	Policy ports.Policy
	// Ledger receives one kind=sandbox entry with wall_ms when a session ends.
	Ledger ports.LedgerSink
	// GitToken returns a short-lived read token for an http(s) RepoURL. It is
	// written to a 0600 file inside the sandbox for the clone and removed after.
	GitToken func(ctx context.Context, repoURL string) (string, error)
	// GitUsername is the user name git sends with the token. Default x-access-token.
	GitUsername string
	// Getenv reads configuration; default os.Getenv.
	Getenv func(string) string
	// Docker tunes the docker implementation.
	Docker DockerOptions
	// TimeoutUnit is what Spec.TimeoutMin counts in. Default one minute; tests shrink it.
	TimeoutUnit time.Duration
	// MaxOutputBytes caps stdout and stderr of one command. Default 4 MiB.
	MaxOutputBytes int
	// MaxArtifactBytes caps one collected file. Default 16 MiB.
	MaxArtifactBytes int
}

// DockerOptions tunes the docker implementation.
type DockerOptions struct {
	// Host is the engine address (unix:///path or tcp://host:port). Default
	// DOCKER_HOST, then unix:///var/run/docker.sock.
	Host string
	// EgressImage is the image of cmd/qa-egress. Default forge-qa/qa-egress:dev.
	EgressImage string
	// PullPolicy is if-not-present, always or never. Default QA_SANDBOX_IMAGE_PULL_POLICY, then if-not-present.
	PullPolicy string
	// UID is the non-root user the sandbox runs as. Default 10001.
	UID int
	// WorkspaceMiB caps the workspace tmpfs. Default 1024.
	WorkspaceMiB int
}

// RunInfo identifies the run a session belongs to, for logs and the ledger.
type RunInfo struct {
	ProjectID string
	RunID     string
	TicketRef string
	Stage     common.StageID
	SkillKey  string
}

type runKey struct{}

// WithRun returns a context that tells Start which run the session belongs to.
func WithRun(ctx context.Context, r RunInfo) context.Context {
	return context.WithValue(ctx, runKey{}, r)
}

// RunFrom returns the RunInfo stored by WithRun, or the zero value.
func RunFrom(ctx context.Context) RunInfo {
	r, _ := ctx.Value(runKey{}).(RunInfo)
	return r
}

func (o Options) getenv(k string) string {
	if o.Getenv != nil {
		return o.Getenv(k)
	}
	return os.Getenv(k)
}

func (o Options) timeoutUnit() time.Duration {
	if o.TimeoutUnit > 0 {
		return o.TimeoutUnit
	}
	return time.Minute
}

func (o Options) maxOutput() int {
	if o.MaxOutputBytes > 0 {
		return o.MaxOutputBytes
	}
	return defaultMaxOutput
}

func (o Options) maxArtifact() int {
	if o.MaxArtifactBytes > 0 {
		return o.MaxArtifactBytes
	}
	return defaultMaxArtifact
}

func (o Options) gitUsername() string {
	if o.GitUsername != "" {
		return o.GitUsername
	}
	return "x-access-token"
}

func (o Options) inProd() bool {
	switch strings.ToLower(strings.TrimSpace(o.getenv(EnvQAEnv))) {
	case "prod", "production":
		return true
	}
	return false
}

// New returns the sandbox QA_SANDBOX_KIND names: docker (default) or host.
// k8s-job and forge belong to other tickets and are refused here.
func New(opts Options) (ports.Sandbox, error) {
	kind := common.SandboxKind(strings.TrimSpace(opts.getenv(EnvKind)))
	if kind == "" {
		kind = common.SandboxDocker
	}
	if !kind.Valid() {
		return nil, fmt.Errorf("%w: %s=%q", ports.ErrInvalid, EnvKind, kind)
	}
	switch kind {
	case common.SandboxDocker:
		return NewDocker(opts)
	case common.SandboxHost:
		return NewHost(opts)
	}
	return nil, fmt.Errorf("%w: %s=%s has no implementation in pkg/lib/sandbox", ports.ErrInvalid, EnvKind, kind)
}

// NewPort adapts New to the registry constructor shape. It builds the sandbox
// from the environment alone; stage wiring that has a Policy or a LedgerSink
// calls New with them instead.
func NewPort(_ context.Context, getenv func(string) string) (any, error) {
	return New(Options{Getenv: getenv})
}
