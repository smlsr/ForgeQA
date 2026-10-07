// Package gitlab is the ports.Scm connector for gitlab.com and self-managed
// GitLab (REST API v4).
//
// One Adapter serves one project. It authenticates with a personal, project or
// group access token resolved from the connector's secret reference, reads the
// repository tree, files, blame and compare endpoints, upserts a merge request
// note by marker, publishes commit statuses named forge-qa, opens merge
// requests and decodes webhook deliveries after a constant-time check of
// X-Gitlab-Token. PollEvents is the fallback for instances whose webhooks cannot
// reach FORGE-QA. Every request goes through connectors.HTTPClient, so timeouts,
// retries, the per-host limit and the egress span come from the framework.
package gitlab

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
)

// Kind is the connector kind the adapter registers under.
const Kind = string(common.ConnectorGitlab)

// DefaultBaseURL is the instance used when the config has no baseUrl.
const DefaultBaseURL = "https://gitlab.com"

// StatusName is the commit status context FORGE-QA publishes.
const StatusName = "forge-qa"

const apiSuffix = "/api/v4"

// Config is the connector row config (see schema.json).
type Config struct {
	// BaseURL is the instance URL, with a path prefix for a self-managed
	// instance served under one. It defaults to DefaultBaseURL.
	BaseURL string `json:"baseUrl"`
	// ProjectPath is the namespace and project, for example group/app. A numeric
	// project id works too.
	ProjectPath string `json:"projectPath"`
	// AdvancedSearch routes Search to GitLab's blob search, which is the indexed
	// advanced search on instances that run it.
	AdvancedSearch bool `json:"advancedSearch"`
	// LocalClonePath is a checked-out clone Search walks when AdvancedSearch is
	// off.
	LocalClonePath string `json:"localClonePath"`
}

// ErrAuth means GitLab refused the token (HTTP 401 or 403).
var ErrAuth = errors.New("gitlab: authentication failed or access denied")

// Option tunes New.
type Option func(*Adapter)

// WithWebhookSecret sets where WebhookVerify reads the shared token. fn runs on
// every delivery, so a rotated secret takes effect without a restart. Without
// it every delivery is rejected.
func WithWebhookSecret(fn func(ctx context.Context) (string, error)) Option {
	return func(a *Adapter) { a.webhookSecret = fn }
}

// WithWebhookSecretRef reads the webhook token through resolver at call time,
// for example the value behind QA_WEBHOOK_SECRET_REF_GITLAB.
func WithWebhookSecretRef(resolver ports.SecretResolver, ref string) Option {
	return WithWebhookSecret(func(ctx context.Context) (string, error) {
		if resolver == nil || ref == "" {
			return "", nil
		}
		v, err := resolver.Resolve(ctx, ref)
		if err != nil {
			return "", err
		}
		redact.RegisterSecret(v)
		return v, nil
	})
}

// Adapter implements ports.Scm for one GitLab project.
type Adapter struct {
	http          *connectors.HTTPClient
	api           string
	project       string
	cfg           Config
	token         connectors.Secret
	webhookSecret func(ctx context.Context) (string, error)
}

var _ ports.Scm = (*Adapter)(nil)

// New builds an adapter. token is the access token; a connector without one is
// refused because every write needs it.
func New(cfg Config, token connectors.Secret, hc *connectors.HTTPClient, opts ...Option) (*Adapter, error) {
	api, err := apiBase(cfg.BaseURL)
	if err != nil {
		return nil, err
	}
	path := strings.Trim(cfg.ProjectPath, "/")
	if path == "" {
		return nil, fmt.Errorf("%w: gitlab projectPath is required", ports.ErrInvalid)
	}
	if token.Empty() {
		return nil, fmt.Errorf("%w: gitlab needs an access token in the connector secret", ports.ErrInvalid)
	}
	if hc == nil {
		hc = connectors.NewHTTPClient(connectors.HTTPOptions{})
	}
	a := &Adapter{http: hc, api: api, project: url.PathEscape(path), cfg: cfg, token: token}
	for _, o := range opts {
		o(a)
	}
	return a, nil
}

// apiBase returns <base>/api/v4 for an instance URL. A trailing slash and an
// already present /api/v4 are tolerated; credentials, a query or a fragment in
// the URL are refused.
func apiBase(raw string) (string, error) {
	if raw == "" {
		raw = DefaultBaseURL
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", fmt.Errorf("%w: gitlab baseUrl must be an http(s) URL", ports.ErrInvalid)
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("%w: gitlab baseUrl must not carry credentials, a query or a fragment", ports.ErrInvalid)
	}
	p := strings.TrimSuffix(strings.TrimRight(u.EscapedPath(), "/"), apiSuffix)
	return u.Scheme + "://" + u.Host + p + apiSuffix, nil
}

// Factory returns the connectors.ScmFactory for Kind.
func Factory(opts ...Option) connectors.ScmFactory {
	return func(_ context.Context, spec connectors.Spec) (connectors.ScmAdapter, error) {
		var cfg Config
		if len(spec.Config) > 0 {
			if err := json.Unmarshal(spec.Config, &cfg); err != nil {
				return nil, fmt.Errorf("%w: gitlab config: %v", ports.ErrInvalid, err)
			}
		}
		return New(cfg, spec.Secret, spec.HTTP, opts...)
	}
}

// Register adds the gitlab kind to r. Composition roots call it once at startup.
func Register(r *connectors.Registry, opts ...Option) {
	r.Register(connectors.Registration{Kind: Kind, Scm: Factory(opts...)})
}

// projectURL builds <api>/projects/<project><path>?<query>. path holds escaped
// segments and starts with a slash.
func (a *Adapter) projectURL(path string, q url.Values) string {
	u := a.api + "/projects/" + a.project + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	return u
}

// escapeFilePath encodes a repository path as the single URL segment the files
// API expects (slashes become %2F).
func escapeFilePath(p string) string { return url.PathEscape(strings.TrimPrefix(p, "/")) }
