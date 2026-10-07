package github

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
)

const (
	// TokenRefreshMargin is how long before expiry an installation token is replaced.
	TokenRefreshMargin = 5 * time.Minute
	// jwtLifetime is the App JWT lifetime; GitHub allows at most ten minutes.
	jwtLifetime = 9 * time.Minute
	// jwtBackdate absorbs clock drift between this host and GitHub.
	jwtBackdate = time.Minute
)

// tokenSource supplies the bearer token of an API call.
type tokenSource interface {
	Token(ctx context.Context) (string, error)
	// Invalidate drops a cached token the server refused.
	Invalidate()
}

type patSource struct{ token string }

func (p patSource) Token(context.Context) (string, error) { return p.token, nil }
func (patSource) Invalidate()                             {}

// appSource authenticates as a GitHub App installation. The installation token
// is minted on first use and reused until TokenRefreshMargin before it expires.
type appSource struct {
	appID, installationID string
	key                   *rsa.PrivateKey
	baseURL               string
	http                  *connectors.HTTPClient
	clock                 clock.Clock

	mu      sync.Mutex
	token   string
	expires time.Time
	mints   int
}

func newAppSource(cfg Config, privateKey string, hc *connectors.HTTPClient, clk clock.Clock) (*appSource, error) {
	key, err := parsePrivateKey(privateKey)
	if err != nil {
		return nil, err
	}
	return &appSource{appID: cfg.AppID, installationID: cfg.InstallationID, key: key, baseURL: cfg.BaseURL, http: hc, clock: clk}, nil
}

func parsePrivateKey(pemText string) (*rsa.PrivateKey, error) {
	pemText = strings.TrimSpace(strings.ReplaceAll(pemText, `\n`, "\n"))
	block, _ := pem.Decode([]byte(pemText))
	if block == nil {
		return nil, fmt.Errorf("%w: github App private key is not PEM", ports.ErrInvalid)
	}
	if k, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return k, nil
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("%w: github App private key cannot be parsed", ports.ErrInvalid)
	}
	k, ok := parsed.(*rsa.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("%w: github App private key is not RSA", ports.ErrInvalid)
	}
	return k, nil
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

// appJWT signs the short-lived JWT that proves the App's identity.
func (a *appSource) appJWT() (string, error) {
	now := a.clock.Now()
	claims, err := json.Marshal(map[string]any{
		"iat": now.Add(-jwtBackdate).Unix(),
		"exp": now.Add(jwtLifetime).Unix(),
		"iss": a.appID,
	})
	if err != nil {
		return "", err
	}
	signing := b64([]byte(`{"alg":"RS256","typ":"JWT"}`)) + "." + b64(claims)
	sum := sha256.Sum256([]byte(signing))
	sig, err := rsa.SignPKCS1v15(rand.Reader, a.key, crypto.SHA256, sum[:])
	if err != nil {
		return "", fmt.Errorf("github: sign App JWT: %w", err)
	}
	return signing + "." + b64(sig), nil
}

// Token returns the cached installation token or mints a new one.
func (a *appSource) Token(ctx context.Context) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.token != "" && a.clock.Now().Before(a.expires.Add(-TokenRefreshMargin)) {
		return a.token, nil
	}
	tok, exp, err := a.mint(ctx)
	if err != nil {
		return "", err
	}
	a.token, a.expires = tok, exp
	a.mints++
	redact.RegisterSecret(tok)
	lg := log.FromCtx(ctx)
	lg.Debug().Str("installation_id", a.installationID).Time("expires_at", exp).Msg("github_installation_token_minted")
	return tok, nil
}

// Invalidate forgets the cached token.
func (a *appSource) Invalidate() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.token, a.expires = "", time.Time{}
}

// Mints counts the installation tokens requested so far.
func (a *appSource) Mints() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.mints
}

func (a *appSource) mint(ctx context.Context) (string, time.Time, error) {
	jwt, err := a.appJWT()
	if err != nil {
		return "", time.Time{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.baseURL+"/app/installations/"+a.installationID+"/access_tokens", nil)
	if err != nil {
		return "", time.Time{}, err
	}
	req.Header.Set("Authorization", "Bearer "+jwt)
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := a.http.Do(req)
	if err != nil {
		return "", time.Time{}, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		return "", time.Time{}, statusErr(resp, body)
	}
	var out struct {
		Token     string    `json:"token"`
		ExpiresAt time.Time `json:"expires_at"`
	}
	if err := json.Unmarshal(body, &out); err != nil || out.Token == "" {
		return "", time.Time{}, errors.New("github: installation token response is malformed")
	}
	return out.Token, out.ExpiresAt, nil
}
