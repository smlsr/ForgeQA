// Package github is the ScmAdapter for GitHub.com and GitHub Enterprise Server.
//
// It authenticates as a GitHub App (an installation token minted from the app's
// private key and cached until five minutes before it expires) or with a
// personal access token, reads the repository through the contents, compare,
// pulls and GraphQL APIs, upserts one marker comment per pull request, publishes
// the verdict as the check run "forge-qa" (falling back to a commit status when
// the credential lacks the checks permission), verifies webhook deliveries and
// parses "/forge-qa" comment commands. Every call goes through the shared
// connectors.HTTPClient, so tests replay a fake server and never reach GitHub.
package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
)

// Kind is the connector kind this package registers.
const Kind = string(common.ConnectorGithub)

// DefaultBaseURL is the REST API of GitHub.com.
const DefaultBaseURL = "https://api.github.com"

// CheckName is the name of the check run and of the commit-status context.
const CheckName = "forge-qa"

// Authentication modes of a connector.
const (
	AuthPAT = "pat"
	AuthApp = "app"
)

// Errors a caller can match with errors.Is.
var (
	// ErrBadSignature means a webhook delivery is unsigned or wrongly signed.
	ErrBadSignature = errors.New("github: webhook signature is invalid")
	// ErrNoWebhookSecret means the connector has no webhook secret to verify with.
	ErrNoWebhookSecret = errors.New("github: no webhook secret is configured")
	// ErrEventIgnored means a verified delivery is an event or action the connector
	// does not act on (ping, labeled, edited comment, comment on a plain issue).
	ErrEventIgnored = errors.New("github: event is not handled")
	// ErrRateLimited means GitHub's rate limit is spent for longer than the
	// connector is willing to wait.
	ErrRateLimited = errors.New("github: rate limit exceeded")
)

// Config is the connector row's config (see schema.json).
type Config struct {
	BaseURL string `json:"baseUrl"`
	Owner   string `json:"owner"`
	Repo    string `json:"repo"`
	// Auth is "pat" (default) or "app".
	Auth string `json:"auth"`
	// AppID and InstallationID identify the GitHub App installation in app mode.
	AppID          string `json:"appId"`
	InstallationID string `json:"installationId"`
	// WebhookSecretRef names the secret holding the webhook HMAC key.
	WebhookSecretRef string `json:"webhookSecretRef"`
	// TicketKeyProject restricts ticket-key extraction to one Jira project key.
	TicketKeyProject string `json:"ticketKeyProject"`
}

// ParseConfig decodes and defaults a connector config.
func ParseConfig(raw json.RawMessage) (Config, error) {
	var c Config
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &c); err != nil {
			return Config{}, fmt.Errorf("%w: github config: %v", ports.ErrInvalid, err)
		}
	}
	return c.normalized()
}

func (c Config) normalized() (Config, error) {
	c.BaseURL = strings.TrimRight(strings.TrimSpace(c.BaseURL), "/")
	if c.BaseURL == "" {
		c.BaseURL = DefaultBaseURL
	}
	if c.Auth == "" {
		c.Auth = AuthPAT
	}
	switch {
	case c.Owner == "" || c.Repo == "":
		return c, fmt.Errorf("%w: github config needs owner and repo", ports.ErrInvalid)
	case c.Auth != AuthPAT && c.Auth != AuthApp:
		return c, fmt.Errorf("%w: github auth must be pat or app, got %q", ports.ErrInvalid, c.Auth)
	case c.Auth == AuthApp && (c.AppID == "" || c.InstallationID == ""):
		return c, fmt.Errorf("%w: github app auth needs appId and installationId", ports.ErrInvalid)
	}
	return c, nil
}

// Shared is the state adapters built by one Register call have in common: the
// installation-token cache, the rate-limit windows and the "warned once" flags.
// The registry builds an adapter per request, so without it every request would
// mint a token.
type Shared struct {
	tokMu  sync.Mutex
	mu     sync.Mutex
	tokens map[string]cachedToken
	limits map[string]rateWindow
	warned map[string]bool
}

// NewShared returns empty shared state.
func NewShared() *Shared {
	return &Shared{tokens: map[string]cachedToken{}, limits: map[string]rateWindow{}, warned: map[string]bool{}}
}

// Options tunes New. HTTP is required.
type Options struct {
	HTTP *connectors.HTTPClient
	// Clock stamps the App JWT, the token expiry check and rate-limit waits. Nil is the wall clock.
	Clock clock.Clock
	// Shared is the cache shared between adapters. Nil gives this adapter its own.
	Shared *Shared
	// Secret is the personal access token (pat) or the App private key in PEM (app).
	Secret connectors.Secret
	// WebhookSecret verifies webhook deliveries.
	WebhookSecret connectors.Secret
}

// Adapter implements ports.Scm for one GitHub repository.
type Adapter struct {
	cfg     Config
	http    *connectors.HTTPClient
	clock   clock.Clock
	shared  *Shared
	secret  connectors.Secret
	webhook connectors.Secret
	authKey string
}

var _ ports.Scm = (*Adapter)(nil)

// New returns an adapter for cfg.
func New(cfg Config, opts Options) (*Adapter, error) {
	cfg, err := cfg.normalized()
	if err != nil {
		return nil, err
	}
	if opts.HTTP == nil {
		return nil, fmt.Errorf("%w: github adapter needs an HTTP client", ports.ErrInvalid)
	}
	if opts.Secret.Empty() {
		return nil, fmt.Errorf("%w: github connector has no credential (secretRef)", ports.ErrInvalid)
	}
	if opts.Clock == nil {
		opts.Clock = clock.Real{}
	}
	if opts.Shared == nil {
		opts.Shared = NewShared()
	}
	a := &Adapter{
		cfg: cfg, http: opts.HTTP, clock: opts.Clock, shared: opts.Shared,
		secret: opts.Secret, webhook: opts.WebhookSecret,
	}
	a.authKey = authKey(cfg, opts.Secret)
	return a, nil
}

// RegisterOption tunes Register.
type RegisterOption func(*registerConfig)

type registerConfig struct{ clock clock.Clock }

// WithClock sets the clock adapters use for the App JWT, token expiry and
// rate-limit waits; tests pass a fake.
func WithClock(c clock.Clock) RegisterOption { return func(rc *registerConfig) { rc.clock = c } }

// Register adds the github kind to r. secrets resolves each connector's
// webhookSecretRef when its adapter is built.
func Register(r *connectors.Registry, secrets ports.SecretResolver, opts ...RegisterOption) {
	var rc registerConfig
	for _, o := range opts {
		o(&rc)
	}
	shared := NewShared()
	r.Register(connectors.Registration{
		Kind: Kind,
		Scm: func(ctx context.Context, spec connectors.Spec) (connectors.ScmAdapter, error) {
			cfg, err := ParseConfig(spec.Config)
			if err != nil {
				return nil, err
			}
			opts := Options{HTTP: spec.HTTP, Shared: shared, Secret: spec.Secret, Clock: rc.clock}
			if cfg.WebhookSecretRef != "" {
				v, err := secrets.Resolve(ctx, cfg.WebhookSecretRef)
				if err != nil {
					return nil, fmt.Errorf("resolve webhook secret: %w", err)
				}
				redact.RegisterSecret(v)
				opts.WebhookSecret = connectors.NewSecret(v)
			}
			return New(cfg, opts)
		},
	})
}

// Config returns the adapter's normalized config.
func (a *Adapter) Config() Config { return a.cfg }

func (a *Adapter) repoPath(rest string) string {
	return "/repos/" + escapeSegment(a.cfg.Owner) + "/" + escapeSegment(a.cfg.Repo) + rest
}

func (a *Adapter) fullName() string { return a.cfg.Owner + "/" + a.cfg.Repo }
