package vault

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// GCPSMClient reads one version of a Google Secret Manager secret.
type GCPSMClient interface {
	// Access returns the payload of resource, for example
	// projects/p/secrets/s/versions/latest. A missing secret is ErrNotFound.
	Access(ctx context.Context, resource string) (string, error)
}

// KVClient reads one key of a HashiCorp Vault KV v2 secret.
type KVClient interface {
	// Read returns key of the secret at path, for example "secret/forge-qa/jira"
	// and "token". A missing secret or key is ErrNotFound.
	Read(ctx context.Context, path, key string) (string, error)
}

var gcpsmResource = regexp.MustCompile(`^projects/[A-Za-z0-9_.:-]+/secrets/[A-Za-z0-9_-]+/versions/[A-Za-z0-9_-]+$`)

const (
	defaultGCPSMURL  = "https://secretmanager.googleapis.com"
	defaultMetadata  = "http://metadata.google.internal"
	backendBodyLimit = 1 << 20
	backendTimeout   = 10 * time.Second
)

// TokenSource returns a bearer token for an outgoing call.
type TokenSource func(ctx context.Context) (string, error)

// GCPSMHTTP calls the Secret Manager REST API with the standard library, so
// the vault adds no module to go.mod.
type GCPSMHTTP struct {
	// BaseURL defaults to https://secretmanager.googleapis.com.
	BaseURL string
	// Token returns the OAuth access token; required.
	Token TokenSource
	// HTTP defaults to a client with a 10 second timeout.
	HTTP *http.Client
}

var _ GCPSMClient = (*GCPSMHTTP)(nil)

// Access implements GCPSMClient.
func (g *GCPSMHTTP) Access(ctx context.Context, resource string) (string, error) {
	if !gcpsmResource.MatchString(resource) {
		return "", invalid("gcpsm reference must look like projects/<p>/secrets/<s>/versions/<v>")
	}
	if g.Token == nil {
		return "", errors.New("vault: gcpsm has no token source")
	}
	tok, err := g.Token(ctx)
	if err != nil {
		return "", fmt.Errorf("vault: gcpsm token: %w", err)
	}
	base := strings.TrimRight(g.BaseURL, "/")
	if base == "" {
		base = defaultGCPSMURL
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/v1/"+resource+":access", nil)
	if err != nil {
		return "", fmt.Errorf("vault: gcpsm request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	body, status, err := doBackend(g.HTTP, req)
	if err != nil {
		return "", err
	}
	switch {
	case status == http.StatusNotFound:
		return "", notFound("gcpsm secret")
	case status != http.StatusOK:
		return "", fmt.Errorf("vault: gcpsm answered %d", status)
	}
	var out struct {
		Payload struct {
			Data string `json:"data"`
		} `json:"payload"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return "", errors.New("vault: gcpsm answer is not JSON")
	}
	raw, err := base64.StdEncoding.DecodeString(out.Payload.Data)
	if err != nil {
		return "", errors.New("vault: gcpsm payload is not base64")
	}
	return string(raw), nil
}

// MetadataToken is the TokenSource of a workload on Google Cloud: it reads the
// default service account token from the metadata server. A empty baseURL is
// http://metadata.google.internal.
func MetadataToken(client *http.Client, baseURL string) TokenSource {
	base := strings.TrimRight(baseURL, "/")
	if base == "" {
		base = defaultMetadata
	}
	return func(ctx context.Context) (string, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/computeMetadata/v1/instance/service-accounts/default/token", nil)
		if err != nil {
			return "", err
		}
		req.Header.Set("Metadata-Flavor", "Google")
		body, status, err := doBackend(client, req)
		if err != nil {
			return "", err
		}
		if status != http.StatusOK {
			return "", fmt.Errorf("metadata server answered %d", status)
		}
		var out struct {
			AccessToken string `json:"access_token"`
		}
		if err := json.Unmarshal(body, &out); err != nil || out.AccessToken == "" {
			return "", errors.New("metadata server sent no token")
		}
		return out.AccessToken, nil
	}
}

// KVHTTP reads a KV v2 secret from HashiCorp Vault: the first segment of the
// path is the mount, so "secret/forge-qa/jira" is GET /v1/secret/data/forge-qa/jira.
type KVHTTP struct {
	// Addr is the Vault address, for example https://vault.example:8200; required.
	Addr string
	// Token returns the Vault token; required.
	Token TokenSource
	// HTTP defaults to a client with a 10 second timeout.
	HTTP *http.Client
}

var _ KVClient = (*KVHTTP)(nil)

// Read implements KVClient.
func (k *KVHTTP) Read(ctx context.Context, path, key string) (string, error) {
	path = strings.Trim(path, "/")
	mount, rest, ok := strings.Cut(path, "/")
	if !ok || mount == "" || rest == "" || key == "" || strings.Contains(path, "..") {
		return "", invalid("vault reference must look like <mount>/<path>#<key>")
	}
	if k.Addr == "" || k.Token == nil {
		return "", errors.New("vault: hashicorp vault is not configured")
	}
	tok, err := k.Token(ctx)
	if err != nil {
		return "", fmt.Errorf("vault: hashicorp token: %w", err)
	}
	u := strings.TrimRight(k.Addr, "/") + "/v1/" + url.PathEscape(mount) + "/data/" + escapePath(rest)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return "", fmt.Errorf("vault: hashicorp request: %w", err)
	}
	req.Header.Set("X-Vault-Token", tok)
	body, status, err := doBackend(k.HTTP, req)
	if err != nil {
		return "", err
	}
	switch {
	case status == http.StatusNotFound:
		return "", notFound("hashicorp vault secret")
	case status != http.StatusOK:
		return "", fmt.Errorf("vault: hashicorp vault answered %d", status)
	}
	var out struct {
		Data struct {
			Data map[string]any `json:"data"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return "", errors.New("vault: hashicorp vault answer is not JSON")
	}
	v, ok := out.Data.Data[key].(string)
	if !ok {
		return "", notFound("hashicorp vault key")
	}
	return v, nil
}

func escapePath(p string) string {
	segs := strings.Split(p, "/")
	for i, s := range segs {
		segs[i] = url.PathEscape(s)
	}
	return strings.Join(segs, "/")
}

// doBackend sends req and returns the bounded body. It never wraps the URL or
// the body into the error, because both can name a secret.
func doBackend(client *http.Client, req *http.Request) ([]byte, int, error) {
	if client == nil {
		client = &http.Client{Timeout: backendTimeout}
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, 0, errors.New("vault: backend is unreachable")
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, backendBodyLimit))
	if err != nil {
		return nil, 0, errors.New("vault: backend answer could not be read")
	}
	return body, resp.StatusCode, nil
}

// StaticToken is a TokenSource that returns tok.
func StaticToken(tok string) TokenSource {
	return func(context.Context) (string, error) { return tok, nil }
}
