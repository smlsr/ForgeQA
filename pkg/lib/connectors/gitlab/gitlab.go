// Package gitlab is the GitLab source-control connector (kind "gitlab"). It
// implements ports.Scm over the REST API v4 for gitlab.com and self-managed
// instances: repository browse (tree, raw file, blame, compare), merge requests
// and their notes, commit statuses, branches, search, X-Gitlab-Token webhooks and
// a polling fallback for hosts that cannot reach the webhook endpoint.
//
// Every call goes through connectors.HTTPClient and authenticates with the
// PRIVATE-TOKEN header, which accepts a personal, project or group access token.
// The token is read from the connector's secret reference per call by the
// registry, held in connectors.Secret and never logged.
package gitlab

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
)

const (
	// DefaultBaseURL is the instance used when the config has no baseUrl.
	DefaultBaseURL = "https://gitlab.com"
	// APIPrefix is the REST API version this connector speaks.
	APIPrefix = "/api/v4"

	perPage       = 100
	maxPages      = 50
	maxErrorBytes = 4 << 10
	maxBodyBytes  = 32 << 20
)

// Errors returned by the adapter. Each wraps a ports sentinel where one fits.
var (
	// ErrUnauthorized means GitLab answered 401 or 403: the token is wrong,
	// expired or lacks the api scope.
	ErrUnauthorized = errors.New("gitlab: unauthorized")
	// ErrBadSignature means the X-Gitlab-Token header is missing or wrong.
	ErrBadSignature = fmt.Errorf("%w: gitlab webhook token mismatch", ports.ErrInvalid)
	// ErrUnsupportedEvent means a verified delivery is not one the pipeline acts on.
	ErrUnsupportedEvent = fmt.Errorf("%w: gitlab webhook event is not handled", ports.ErrInvalid)
)

// APIError is a GitLab answer the adapter does not map to a sentinel.
type APIError struct {
	Method  string
	Path    string
	Status  int
	Message string
}

func (e *APIError) Error() string {
	msg := fmt.Sprintf("gitlab: %s %s: http %d", e.Method, e.Path, e.Status)
	if e.Message != "" {
		msg += ": " + e.Message
	}
	return msg
}

// Config is the connector's qa_connectors.config (see schema.json).
type Config struct {
	// BaseURL is the instance URL, with a path prefix when GitLab is served
	// below one. Empty means gitlab.com.
	BaseURL string `json:"baseUrl"`
	// ProjectPath is the namespaced path (group/sub/app) or the numeric id.
	ProjectPath string `json:"projectPath"`
	// AdvancedSearch makes Search call GitLab's blob search instead of the clone.
	AdvancedSearch bool `json:"advancedSearch"`
	// CloneDir is a local clone of the default branch that Search greps when
	// AdvancedSearch is off.
	CloneDir string `json:"cloneDir"`
	// WebhookSecretRef names the secret holding the X-Gitlab-Token value.
	WebhookSecretRef string `json:"webhookSecretRef"`
}

// Option tunes New.
type Option func(*Adapter)

// WithWebhookToken sets the value WebhookVerify compares X-Gitlab-Token with.
// Without it every delivery is rejected.
func WithWebhookToken(s connectors.Secret) Option { return func(a *Adapter) { a.webhook = s } }

// WithRunner replaces the command runner behind the clone search; tests use it.
func WithRunner(r Runner) Option { return func(a *Adapter) { a.run = r } }

// Adapter is the GitLab ports.Scm. It is safe for concurrent use.
type Adapter struct {
	cfg     Config
	token   connectors.Secret
	webhook connectors.Secret
	http    *connectors.HTTPClient
	api     string
	project string
	run     Runner
}

var _ connectors.ScmAdapter = (*Adapter)(nil)

// New builds an adapter from cfg. token is the access token; hc is the shared
// client (nil builds a default one).
func New(cfg Config, token connectors.Secret, hc *connectors.HTTPClient, opts ...Option) (*Adapter, error) {
	if strings.TrimSpace(cfg.ProjectPath) == "" {
		return nil, fmt.Errorf("%w: gitlab projectPath is required", ports.ErrInvalid)
	}
	if token.Empty() {
		return nil, fmt.Errorf("%w: gitlab needs an access token (secretRef)", ports.ErrInvalid)
	}
	base := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if base == "" {
		base = DefaultBaseURL
	}
	u, err := url.Parse(base)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("%w: gitlab baseUrl must be an http(s) URL", ports.ErrInvalid)
	}
	if hc == nil {
		hc = connectors.NewHTTPClient(connectors.HTTPOptions{})
	}
	a := &Adapter{
		cfg:     cfg,
		token:   token,
		http:    hc,
		api:     base + APIPrefix,
		project: url.PathEscape(strings.Trim(cfg.ProjectPath, "/")),
		run:     execRunner,
	}
	for _, o := range opts {
		o(a)
	}
	return a, nil
}

// Registration binds kind "gitlab" to the adapter. secrets resolves the
// webhookSecretRef of a row; it may be nil when webhooks are not used.
func Registration(secrets ports.SecretResolver) connectors.Registration {
	return connectors.Registration{
		Kind: string(common.ConnectorGitlab),
		Scm: func(ctx context.Context, spec connectors.Spec) (connectors.ScmAdapter, error) {
			var cfg Config
			if len(spec.Config) > 0 {
				if err := json.Unmarshal(spec.Config, &cfg); err != nil {
					return nil, fmt.Errorf("%w: gitlab config: %v", ports.ErrInvalid, err)
				}
			}
			var opts []Option
			if cfg.WebhookSecretRef != "" {
				opts = append(opts, WithWebhookToken(resolveWebhook(ctx, secrets, cfg.WebhookSecretRef)))
			}
			return New(cfg, spec.Secret, spec.HTTP, opts...)
		},
	}
}

func resolveWebhook(ctx context.Context, secrets ports.SecretResolver, ref string) connectors.Secret {
	lg := log.FromCtx(ctx)
	if secrets == nil {
		lg.Warn().Msg("gitlab_webhook_secret_unresolved")
		return connectors.Secret{}
	}
	v, err := secrets.Resolve(ctx, ref)
	if err != nil {
		lg.Warn().Err(err).Msg("gitlab_webhook_secret_unresolved")
		return connectors.Secret{}
	}
	redact.RegisterSecret(v)
	return connectors.NewSecret(v)
}

// endpoint is one API call: the path below the API prefix (already escaped), the
// query and an optional JSON body.
type endpoint struct {
	method string
	path   string
	query  url.Values
	body   any
}

// projectPath returns the path of a resource below the configured project.
func (a *Adapter) projectPath(parts ...string) string {
	return "/projects/" + a.project + strings.Join(parts, "")
}

func (a *Adapter) url(e endpoint) string {
	u := a.api + e.path
	if len(e.query) > 0 {
		u += "?" + e.query.Encode()
	}
	return u
}

// response is a successful call: the decoded status line, body and headers.
type response struct {
	status int
	body   []byte
	header http.Header
}

func (a *Adapter) do(ctx context.Context, e endpoint) (response, error) {
	var rdr io.Reader
	if e.body != nil {
		b, err := json.Marshal(e.body)
		if err != nil {
			return response{}, fmt.Errorf("gitlab: encode request: %w", err)
		}
		rdr = strings.NewReader(string(b))
	}
	req, err := http.NewRequestWithContext(ctx, e.method, a.url(e), rdr)
	if err != nil {
		return response{}, fmt.Errorf("gitlab: build request: %w", err)
	}
	req.Header.Set("PRIVATE-TOKEN", a.token.Reveal())
	req.Header.Set("Accept", "application/json")
	if e.body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := a.http.Do(req)
	if err != nil {
		return response{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBytes))
		return response{}, mapError(e, resp.StatusCode, raw)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
	if err != nil {
		return response{}, fmt.Errorf("gitlab: read %s: %w", e.path, err)
	}
	return response{status: resp.StatusCode, body: body, header: resp.Header}, nil
}

func mapError(e endpoint, status int, raw []byte) error {
	msg := errorMessage(raw)
	switch status {
	case http.StatusNotFound:
		return fmt.Errorf("%w: gitlab %s %s", ports.ErrNotFound, e.method, displayPath(e.path))
	case http.StatusUnauthorized, http.StatusForbidden:
		return fmt.Errorf("%w: http %d on %s %s", ErrUnauthorized, status, e.method, displayPath(e.path))
	}
	return &APIError{Method: e.method, Path: displayPath(e.path), Status: status, Message: msg}
}

// displayPath unescapes the project segment so errors read group/app.
func displayPath(p string) string {
	if u, err := url.PathUnescape(p); err == nil {
		return u
	}
	return p
}

// errorMessage extracts GitLab's message or error field, redacted and bounded.
func errorMessage(raw []byte) string {
	var v struct {
		Message json.RawMessage `json:"message"`
		Error   string          `json:"error"`
	}
	if json.Unmarshal(raw, &v) != nil {
		return ""
	}
	msg := v.Error
	if len(v.Message) > 0 {
		var s string
		if json.Unmarshal(v.Message, &s) == nil {
			msg = s
		} else {
			msg = string(v.Message)
		}
	}
	msg = redact.String(msg)
	if len(msg) > 300 {
		msg = msg[:300]
	}
	return msg
}

func (a *Adapter) getJSON(ctx context.Context, e endpoint, out any) (http.Header, error) {
	e.method = http.MethodGet
	r, err := a.do(ctx, e)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(r.body, out); err != nil {
		return nil, fmt.Errorf("gitlab: decode %s: %w", displayPath(e.path), err)
	}
	return r.header, nil
}

// getAll follows X-Next-Page and decodes every page into one slice.
func getAll[T any](ctx context.Context, a *Adapter, e endpoint) ([]T, error) {
	q := url.Values{}
	for k, v := range e.query {
		q[k] = v
	}
	var all []T
	for page := 1; page <= maxPages; {
		q.Set("per_page", strconv.Itoa(perPage))
		q.Set("page", strconv.Itoa(page))
		e.query = q
		var items []T
		h, err := a.getJSON(ctx, e, &items)
		if err != nil {
			return nil, err
		}
		all = append(all, items...)
		next, err := strconv.Atoi(h.Get("X-Next-Page"))
		if err != nil || next <= page {
			break
		}
		page = next
	}
	return all, nil
}

// Probe implements ports.Scm: it reads the project, which proves the token, the
// api scope and the project path in one call.
func (a *Adapter) Probe(ctx context.Context) (common.ConnectorProbe, error) {
	var p struct {
		PathWithNamespace string `json:"path_with_namespace"`
	}
	_, err := a.getJSON(ctx, endpoint{path: a.projectPath()}, &p)
	switch {
	case err == nil:
		return common.ConnectorProbe{OK: true, Detail: "project " + p.PathWithNamespace}, nil
	case errors.Is(err, ports.ErrNotFound):
		return common.ConnectorProbe{OK: false, Detail: "project not found or not visible to the token"}, nil
	case errors.Is(err, ErrUnauthorized):
		return common.ConnectorProbe{OK: false, Detail: "token rejected: check its scope (api) and expiry"}, nil
	}
	return common.ConnectorProbe{OK: false, Detail: err.Error()}, nil
}
