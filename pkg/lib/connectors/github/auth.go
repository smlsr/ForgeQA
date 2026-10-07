package github

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
)

const (
	// tokenRefreshMargin is how long before expiry an installation token is replaced.
	tokenRefreshMargin = 5 * time.Minute
	// jwtLifetime is below GitHub's 10 minute ceiling.
	jwtLifetime = 9 * time.Minute
	// jwtBackdate absorbs clock drift between us and GitHub.
	jwtBackdate = time.Minute
)

type cachedToken struct {
	token   connectors.Secret
	expires time.Time
}

func authKey(cfg Config, secret connectors.Secret) string {
	h := sha256.Sum256([]byte(strings.Join([]string{cfg.BaseURL, cfg.Auth, cfg.AppID, cfg.InstallationID, secret.Reveal()}, "\x00")))
	return hex.EncodeToString(h[:8])
}

// bearer returns the credential for the next API call: the PAT, or an
// installation token minted at most once until it is within five minutes of
// expiring.
func (a *Adapter) bearer(ctx context.Context) (string, error) {
	if a.cfg.Auth == AuthPAT {
		return a.secret.Reveal(), nil
	}
	a.shared.tokMu.Lock()
	defer a.shared.tokMu.Unlock()
	now := a.clock.Now()
	if t, ok := a.shared.tokens[a.authKey]; ok && now.Before(t.expires.Add(-tokenRefreshMargin)) {
		return t.token.Reveal(), nil
	}
	t, err := a.mintInstallationToken(ctx)
	if err != nil {
		return "", err
	}
	a.shared.tokens[a.authKey] = t
	return t.token.Reveal(), nil
}

// dropToken forgets the cached installation token, for example after a 401.
func (a *Adapter) dropToken() {
	a.shared.tokMu.Lock()
	delete(a.shared.tokens, a.authKey)
	a.shared.tokMu.Unlock()
}

func (a *Adapter) mintInstallationToken(ctx context.Context) (cachedToken, error) {
	jwt, err := a.appJWT()
	if err != nil {
		return cachedToken{}, err
	}
	path := "/app/installations/" + escapeSegment(a.cfg.InstallationID) + "/access_tokens"
	resp, err := a.send(ctx, request{method: http.MethodPost, path: path, bearer: jwt})
	if err != nil {
		return cachedToken{}, err
	}
	if err := statusError("mint installation token", resp); err != nil {
		return cachedToken{}, err
	}
	var out struct {
		Token     string    `json:"token"`
		ExpiresAt time.Time `json:"expires_at"`
	}
	if err := json.Unmarshal(resp.body, &out); err != nil || out.Token == "" {
		return cachedToken{}, errors.New("github: installation token response has no token")
	}
	redact.RegisterSecret(out.Token)
	lg := log.FromCtx(ctx)
	lg.Debug().Str("app_id", a.cfg.AppID).Time("expires_at", out.ExpiresAt).Msg("github_installation_token_minted")
	return cachedToken{token: connectors.NewSecret(out.Token), expires: out.ExpiresAt}, nil
}

// appJWT signs the short-lived RS256 token that identifies the App itself.
func (a *Adapter) appJWT() (string, error) {
	key, err := parsePrivateKey(a.secret.Reveal())
	if err != nil {
		return "", err
	}
	now := a.clock.Now()
	enc := base64.RawURLEncoding
	header, _ := json.Marshal(map[string]string{"alg": "RS256", "typ": "JWT"})
	claims, _ := json.Marshal(map[string]any{
		"iat": now.Add(-jwtBackdate).Unix(),
		"exp": now.Add(jwtLifetime).Unix(),
		"iss": a.cfg.AppID,
	})
	signing := enc.EncodeToString(header) + "." + enc.EncodeToString(claims)
	sum := sha256.Sum256([]byte(signing))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
	if err != nil {
		return "", fmt.Errorf("github: sign app jwt: %w", err)
	}
	return signing + "." + enc.EncodeToString(sig), nil
}

// parsePrivateKey reads a PKCS#1 or PKCS#8 RSA key in PEM. A key stored in an
// environment variable often has its newlines written as the two characters \n.
func parsePrivateKey(pemText string) (*rsa.PrivateKey, error) {
	if !strings.Contains(pemText, "\n") {
		pemText = strings.ReplaceAll(pemText, `\n`, "\n")
	}
	block, _ := pem.Decode([]byte(pemText))
	if block == nil {
		return nil, fmt.Errorf("%w: github app secret is not a PEM private key", ports.ErrInvalid)
	}
	if k, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return k, nil
	}
	k, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("%w: github app secret is not an RSA private key", ports.ErrInvalid)
	}
	rk, ok := k.(*rsa.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("%w: github app secret is not an RSA private key", ports.ErrInvalid)
	}
	return rk, nil
}

func retryAfterSeconds(h http.Header) (time.Duration, bool) {
	v := h.Get("Retry-After")
	if v == "" {
		return 0, false
	}
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil || n < 0 {
		return 0, false
	}
	return time.Duration(n) * time.Second, true
}
